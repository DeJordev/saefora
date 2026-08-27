#!/bin/sh
# Fails when tracked working-tree text assigns a literal MeteoSIX credential to
# the configured provider variable.
#
# The gate exists because the provider transports a private per-user key, so a
# key that reaches this public repository is disclosed the moment it is pushed.
# Classification is exact rather than heuristic: every non-empty value that is
# not one of the three declared placeholder or reference spellings is rejected,
# with no entropy, length or resemblance exception.
#
# Detection and reporting are deliberately separate. The detector emits only
# `path:line` locations and this script adds the fixed category, so no default
# output mode can echo the credential it exists to withhold. A diagnostic
# therefore never carries a matching line, candidate value or column.
#
# Git owns the scan set. `git grep` reads the working tree of tracked paths and
# `-I` applies Git's own binary classification, so untracked, ignored, binary,
# submodule and symlinked content stay out without this script inventing a
# competing extension list.
set -eu

name='METEOSIX_API_KEY'
placeholder='replace-with-your-own-meteosix-key'

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# An operational failure must never be reported as a clean tree. It reports no
# content for the same reason a violation does not.
unusable() {
	printf 'Unable to scan tracked content for provider credentials.\n' >&2
	exit 2
}

# Locations are emitted relative to the repository root, so the scan set does
# not depend on the directory the gate happens to run from.
top="$(git rev-parse --show-toplevel 2>/dev/null)" || unusable
CDPATH= cd -- "$top" || unusable

# `git grep` exits 1 when nothing matches, which is the clean tree, and above 1
# when it could not read the repository at all.
status=0
git grep -I -l -z --full-name -F -e "$name" -- :/ >"$work/candidates" 2>/dev/null ||
	status=$?
[ "$status" -le 1 ] || unusable
[ -s "$work/candidates" ] || exit 0

# Two assignment shapes carry a literal value.
#
# `bare` covers the dotenv, shell and YAML forms, which bind the unquoted name.
# It is bounded by an identifier character rather than anchored to the start of
# a line, so a neighbouring variable such as MY_METEOSIX_API_KEY stays out while
# a key pasted mid-line, inside a documented command, is still caught. A mention
# of the name that is not immediately followed by an assignment operator is
# prose and is left alone.
#
# `quoted` covers JSON, YAML and source key/value syntax, where the name is a
# quoted key. There an unquoted right-hand side is an expression rather than a
# literal, so only a quoted value is classified.
detect='
function trim(value) {
	sub(/^[ \t]+/, "", value)
	sub(/[ \t]+$/, "", value)
	return value
}

function normalize(value,   first) {
	value = trim(value)
	first = substr(value, 1, 1)
	if (length(value) >= 2 && (first == "\"" || first == "\047") &&
	    substr(value, length(value), 1) == first) {
		value = trim(substr(value, 2, length(value) - 2))
	}
	return value
}

function allowed(value) {
	return value == "" || value == placeholder ||
	    value == "$" name || value == "${" name "}"
}

function assigns_credential(   rest, quote, closing) {
	if (match($0, bare) && !allowed(normalize(substr($0, RSTART + RLENGTH))))
		return 1
	if (match($0, quoted)) {
		rest = substr($0, RSTART + RLENGTH)
		quote = substr(rest, 1, 1)
		if (quote != "\"" && quote != "\047")
			return 0
		closing = index(substr(rest, 2), quote)
		if (closing > 0)
			rest = substr(rest, 1, closing + 1)
		return !allowed(normalize(rest))
	}
	return 0
}

BEGIN {
	bare = "(^|[^A-Za-z0-9_])" name "[ \t]*[:=]"
	quoted = "[\"\047]" name "[\"\047][ \t]*\\]?[ \t]*[:=][ \t]*"
}

index($0, name) > 0 && assigns_credential() {
	path = FILENAME
	sub(/^\.\//, "", path)
	printf "%s:%d\n", path, FNR
}
'

# The `./` prefix keeps a path containing `=` from being read as an awk variable
# assignment and a leading `-` from being read as an option.
xargs -0 -I{} awk -v name="$name" -v placeholder="$placeholder" "$detect" ./{} \
	<"$work/candidates" >"$work/records" 2>/dev/null || unusable

LC_ALL=C sort -t: -k1,1 -k2,2n -u -o "$work/sorted" "$work/records" || unusable
[ -s "$work/sorted" ] || exit 0

while IFS= read -r location; do
	printf '%s: possible MeteoSIX credential\n' "$location" >&2
done <"$work/sorted"
exit 1
