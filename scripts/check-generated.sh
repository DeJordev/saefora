#!/bin/sh
# Fails when the generated output in the working tree is not what the
# generator produces from the current contract. One comparison detects both
# causes: a generated file was edited by hand, or the contract changed without
# regenerating. Either way regeneration moves a tracked file.
#
# The comparison needs the before and after states around a single generation,
# so this script owns the moment generation runs and `make check` calls it
# instead of depending on `generate`. It re-enters that target rather than
# repeating the generator invocations, keeping one definition of how
# generation happens.
#
# It reads only the generated directories, never `git status` or the index, so
# unrelated uncommitted work elsewhere in the tree cannot fail the gate. The
# whole-tree cleanliness proof belongs to the clean-machine rehearsal.
set -eu

generated_dirs='internal/generated web/generated internal/forecast/postgres/generated'

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# Emits "<hash> <path>" for each existing path on standard input, hashing the
# working tree rather than the index so a hand-edit that was never staged still
# shows up. The path sets are recorded independently below so an absent tracked
# file is reported as disappeared instead of being lost with its hash.
hash_paths() {
	while IFS= read -r path; do
		[ -e "$path" ] || continue
		printf '%s %s\n' "$(git hash-object -- "$path")" "$path"
	done
}

sorted_paths() {
	cut -d' ' -f2- | LC_ALL=C sort
}

git ls-files -- $generated_dirs | LC_ALL=C sort >"$work/before-paths"
hash_paths <"$work/before-paths" | LC_ALL=C sort >"$work/before"

"${MAKE:-make}" generate

find $generated_dirs -type f | hash_paths | LC_ALL=C sort >"$work/after"

sorted_paths <"$work/after" >"$work/after-paths"

# Hash differences identify changed files, while the independently recorded path
# sets identify files that vanished even if they were already missing before the
# check began.
LC_ALL=C comm -23 "$work/before" "$work/after" | sorted_paths >"$work/moved"
LC_ALL=C comm -12 "$work/moved" "$work/after-paths" >"$work/changed"
LC_ALL=C comm -23 "$work/before-paths" "$work/after-paths" >"$work/disappeared"
LC_ALL=C comm -13 "$work/before-paths" "$work/after-paths" >"$work/appeared"

if [ ! -s "$work/changed" ] && [ ! -s "$work/disappeared" ] && [ ! -s "$work/appeared" ]; then
	exit 0
fi

report() {
	[ -s "$2" ] || return 0
	printf '%s\n' "$1" >&2
	sed 's/^/  /' "$2" >&2
}

printf 'Regenerating moved the tracked generated output:\n' >&2
report 'Changed:' "$work/changed"
report 'Disappeared:' "$work/disappeared"
report 'Appeared:' "$work/appeared"
printf '%s\n' \
	'Either a generated file was edited by hand, or the contract changed' \
	'without regenerating. Edit the generator source or `api/openapi.yaml`' \
	'instead of its output, run `make generate`, and commit the result.' >&2
exit 1
