#!/bin/sh
# Regression test for the private-marker content scanner.
set -eu

repository_root="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
scanner="$repository_root/scripts/check-private-planning-content.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

capability_path="$(printf '%s%s' capabilities /)"
decision_marker="$(printf '%s%s%s' A D R)"
task_prefix="$(printf '%s-' FC)"
task_marker="${task_prefix}14"
spec_marker="$(printf '%s.%s' SPEC md)"
task_list_marker="$(printf '%s.%s' todo md)"
host_marker="$(printf '%s%s' home server)"
host_marker_capitalized="$(printf '%s%s' Home Server)"

repo="$work/repo"
mkdir -p "$repo"
git -C "$repo" init -q
printf 'Sae Fora forecast source.\n' >"$repo/source.go"
printf '%s\n' "$capability_path" >"$repo/.gitignore"
printf '%s\n' "$decision_marker" >"$repo/go.sum"
mkdir -p "$repo/internal/generated/spec"
printf '%s\n' "$decision_marker" >"$repo/internal/generated/spec/spec.gen.go"
git -C "$repo" add source.go .gitignore internal/generated/spec/spec.gen.go
git -C "$repo" add -f go.sum

run_scan() {
	if (cd "$repo" && "$scanner") >"$work/stdout" 2>"$work/stderr"; then
		scan_status=0
	else
		scan_status=$?
	fi
}

run_scan
[ "$scan_status" -eq 0 ] || { printf 'expected clean scan with approved exclusions, got %s\n' "$scan_status" >&2; exit 1; }
[ ! -s "$work/stdout" ] && [ ! -s "$work/stderr" ] || {
	printf 'clean scan was not silent\n' >&2
	exit 1
}

printf '%s\n%s\n%s\n%s\n%s\n%s\n%s\n' \
	"$capability_path" "$decision_marker" "$task_marker" "$spec_marker" "$task_list_marker" \
	"$host_marker" "$host_marker_capitalized" >>"$repo/source.go"
run_scan
[ "$scan_status" -eq 1 ] || { printf 'expected marker findings, got %s\n' "$scan_status" >&2; exit 1; }
[ ! -s "$work/stdout" ] || { printf 'findings appeared on stdout\n' >&2; exit 1; }
cat >"$work/expected" <<'EOF'
source.go:2: private planning marker
source.go:3: private planning marker
source.go:4: private planning marker
source.go:5: private planning marker
source.go:6: private planning marker
source.go:7: private planning marker
source.go:8: private planning marker
EOF
cmp -s "$work/stderr" "$work/expected" || {
	printf 'marker diagnostics did not match safe locations\n' >&2
	exit 1
}
if LC_ALL=C grep -F -q -e "$capability_path" -e "$decision_marker" -e "$task_marker" \
	-e "$spec_marker" -e "$task_list_marker" -e "$host_marker" -e "$host_marker_capitalized" \
	"$work/stdout" "$work/stderr"; then
	printf 'diagnostics disclosed a matched marker\n' >&2
	exit 1
fi

# The exclusion names one compressed blob, not its generated neighbours.
printf '%s\n' "$decision_marker" >"$repo/internal/generated/spec/other.gen.go"
git -C "$repo" add internal/generated/spec/other.gen.go
run_scan
[ "$scan_status" -eq 1 ] && LC_ALL=C grep -F -q 'internal/generated/spec/other.gen.go:1:' "$work/stderr" || {
	printf 'expected the exclusion to spare other generated files from the scan\n' >&2
	exit 1
}
