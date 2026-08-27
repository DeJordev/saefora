#!/bin/sh
# Regression test for the tracked-content credential scanner.
#
# Every non-allowlisted candidate is assembled from harmless fragments at
# runtime, so no complete sample credential exists in this tracked file. The
# assertions never print a captured stream: a failing scanner is exactly the
# case where that stream may hold the credential it should have withheld.
set -eu

repository_root="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
scanner="$repository_root/scripts/check-public-content.sh"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

name='METEOSIX_API_KEY'
placeholder='replace-with-your-own-meteosix-key'
candidate="$(printf '%s-%s-%s' unit test value)"
sq="'"
failures=0

fail() {
	printf 'FAIL: %s\n' "$1" >&2
	failures=$((failures + 1))
}

# Creates an isolated repository and prints its path. Nothing is committed:
# `git add` is enough to make a path tracked, and `-f` keeps a developer's
# global excludes file from silently dropping a fixture.
new_repo() {
	repo="$work/repo-$1"
	mkdir -p "$repo"
	git -C "$repo" init -q >/dev/null 2>&1
	printf '%s' "$repo"
}

track() {
	git -C "$1" add -f -- "$2"
}

write_line() {
	repo="$1"
	path="$2"
	shift 2
	mkdir -p "$(dirname -- "$repo/$path")"
	# The caller owns the format string so a fixture can place the variable
	# name, quoting and candidate exactly where a real file would.
	printf "$@" >"$repo/$path"
	track "$repo" "$path"
}

run_scanner() {
	(cd "$1" && "$scanner") >"$work/stdout" 2>"$work/stderr" &&
		scan_status=0 || scan_status=$?
}

# Predicate, not an assertion: the mutation check below proves it discriminates
# by requiring it to reject a deliberately leaky scanner.
output_is_redacted() {
	! LC_ALL=C grep -F -q -e "$candidate" "$work/stdout" "$work/stderr"
}

expect_clean() {
	[ "$scan_status" -eq 0 ] || fail "$1: expected exit 0, got $scan_status"
	[ ! -s "$work/stdout" ] || fail "$1: expected empty stdout"
	[ ! -s "$work/stderr" ] || fail "$1: expected empty stderr"
}

# Compares stderr against the exact expected records. Equality is the strongest
# available redaction proof: nothing beyond the safe records can be present.
expect_records() {
	description="$1"
	shift
	: >"$work/expected"
	for location in "$@"; do
		printf '%s: possible MeteoSIX credential\n' "$location" >>"$work/expected"
	done
	[ "$scan_status" -ne 0 ] || fail "$description: expected a non-zero exit"
	[ ! -s "$work/stdout" ] || fail "$description: expected empty stdout"
	cmp -s "$work/stderr" "$work/expected" ||
		fail "$description: diagnostics did not match the expected records"
	output_is_redacted || fail "$description: output disclosed the candidate"
}

# 1. A clean repository is silent.
repo="$(new_repo clean)"
write_line "$repo" README.md 'Sae Fora forecast capability.\n'
run_scanner "$repo"
expect_clean 'clean repository'

# 2-4. Names, lookups, allowlisted values and the generated identifier pass.
repo="$(new_repo allowed)"
write_line "$repo" .env.example '%s=\n%s=""\n%s=%s%s\n%s=%s\nexport %s="$%s"\nexport %s=${%s}\n%s =   "%s"   \n' \
	"$name" "$name" "$name" "$sq" "$sq" "$name" "$placeholder" \
	"$name" "$name" "$name" "$name" "$name" "$placeholder"
write_line "$repo" docs/config.md 'Set %s before running the worker.\nA missing %s is a configuration error.\n' "$name" "$name"
write_line "$repo" loader.go 'value, ok := lookup("%s")\nvalues["%s"] = runtimeValue\nif os.Getenv("%s") == "" {\n' "$name" "$name" "$name"
write_line "$repo" settings.json '{\n  "%s": "",\n  "%s": "${%s}"\n}\n' "$name" "$name" "$name"
write_line "$repo" lowercase.env 'meteosix_api_key=%s\nMeteosix_Api_Key=%s\n' "$candidate" "$candidate"
write_line "$repo" neighbours.env 'MY_%s=%s\n%s_BACKUP=%s\n' "$name" "$candidate" "$name" "$candidate"
write_line "$repo" errors.go 'return fmt.Errorf("%s is required: %%w", err)\n' "$name"
write_line "$repo" web/generated/protocol.ts "type: 'apiKey' | 'http'\n"
run_scanner "$repo"
expect_clean 'allowlisted values, names and the generated identifier'

# 8. Every supported assignment syntax rejects a literal candidate.
repo="$(new_repo syntax)"
write_line "$repo" syntax-dotenv.env '%s=%s\n' "$name" "$candidate"
write_line "$repo" syntax-export.sh '#!/bin/sh\nexport %s="%s"\n' "$name" "$candidate"
write_line "$repo" syntax-index.go 'values["%s"] = "%s"\n' "$name" "$candidate"
write_line "$repo" syntax-inline.md 'Run `%s=%s` before make check.\n' "$name" "$candidate"
write_line "$repo" syntax.json '{\n  "%s": "%s"\n}\n' "$name" "$candidate"
write_line "$repo" syntax.yaml 'env:\n  %s: %s%s%s\n' "$name" "$sq" "$candidate" "$sq"
run_scanner "$repo"
expect_records 'every supported assignment syntax' \
	syntax-dotenv.env:1 syntax-export.sh:2 syntax-index.go:1 syntax-inline.md:1 \
	syntax.json:2 syntax.yaml:2

# 5. Generated code, fixtures, documentation and lockfiles receive no exemption.
repo="$(new_repo scope)"
write_line "$repo" internal/generated/api.gen.go '%s=%s\n' "$name" "$candidate"
write_line "$repo" testdata/fixture.json '{"%s": "%s"}\n' "$name" "$candidate"
write_line "$repo" docs/guide.md '%s=%s\n' "$name" "$candidate"
write_line "$repo" package-lock.json '{"%s": "%s"}\n' "$name" "$candidate"
run_scanner "$repo"
expect_records 'generated, fixture, documentation and lockfile scope' \
	docs/guide.md:1 internal/generated/api.gen.go:1 package-lock.json:1 testdata/fixture.json:1

# 12-15. Binary, untracked and symlinked content stay out; a modified tracked
# working tree is scanned in its modified form.
repo="$(new_repo boundaries)"
mkdir -p "$work/outside"
printf '%s=%s\n' "$name" "$candidate" >"$work/outside/leak.env"
printf 'x' | tr 'x' '\0' >"$repo/binary.dat"
printf '\n%s=%s\n' "$name" "$candidate" >>"$repo/binary.dat"
track "$repo" binary.dat
printf '%s=%s\n' "$name" "$candidate" >"$repo/untracked.env"
ln -s ../outside/leak.env "$repo/link.env"
track "$repo" link.env
write_line "$repo" modified.env 'clean\n'
printf '%s=%s\n' "$name" "$candidate" >"$repo/modified.env"
run_scanner "$repo"
expect_records 'binary, untracked, symlink and modified working-tree scope' modified.env:1

# 16. Records are complete, deduplicated and deterministically sorted.
repo="$(new_repo ordering)"
write_line "$repo" a.env 'first\n%s=%s\n' "$name" "$candidate"
for filler in 3 4 5 6 7 8 9; do
	printf 'filler %s\n' "$filler" >>"$repo/a.env"
done
printf '%s=%s\n' "$name" "$candidate" >>"$repo/a.env"
printf '%s=%s\n' "$name" "$placeholder" >>"$repo/a.env"
track "$repo" a.env
write_line "$repo" b.env '%s=%s and "%s": "%s"\n' "$name" "$candidate" "$name" "$candidate"
run_scanner "$repo"
expect_records 'deduplicated, numerically sorted records' a.env:2 a.env:10 b.env:1

# 18. An enumeration failure cannot be converted into a clean result.
mkdir -p "$work/not-a-repository"
run_scanner "$work/not-a-repository"
[ "$scan_status" -ne 0 ] || fail 'scan failure: expected a non-zero exit'
[ ! -s "$work/stdout" ] || fail 'scan failure: expected empty stdout'

# 17. The redaction assertion discriminates. Pointing the runner at a scanner
# whose record appends the offending value must make it report a disclosure;
# otherwise every expect_records call above proves nothing.
leaky="$work/leaky-scanner.sh"
{
	printf '#!/bin/sh\n'
	printf 'printf %s%s\\n%s >&2\n' \
		"$sq" "leak.env:1: possible MeteoSIX credential $candidate" "$sq"
	printf 'exit 1\n'
} >"$leaky"
chmod +x "$leaky"
scanner="$leaky"
run_scanner "$work"
if output_is_redacted; then
	fail 'mutation check: the redaction assertion accepted a leaking scanner'
fi

[ "$failures" -eq 0 ] || exit 1
