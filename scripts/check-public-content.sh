#!/bin/sh
# Fails when tracked working-tree text assigns a literal MeteoSIX credential to
# the configured provider variable, or carries a provider URL whose API_KEY
# query parameter holds one.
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
# Both hostnames the provider manual documents, as one extended regular
# expression shared by the enumeration and the detector so the scan set and the
# classification can never disagree on what a provider host is. Dots are bracket
# expressions rather than escapes because `awk -v` reprocesses backslashes.
hosts='servizos[.]meteogalicia[.](gal|es)'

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
# Case folding here only widens the scan set: a lowercase spelling of the name
# reaches the detector and is then rejected by case-sensitive classification.
git grep -I -l -z --full-name -i -E -e "$name" -e "$hosts" -- :/ >"$work/candidates" 2>/dev/null ||
	status=$?
[ "$status" -le 1 ] || unusable
[ -s "$work/candidates" ] || exit 0

# Enumeration is NUL-delimited, but every diagnostic identifies one line, so a
# tracked path that itself contains a line terminator has no representation in
# that shape: it would split one violation into several records and could drive
# arbitrary text into the gate's output. Such a path is an operational failure,
# which stays non-zero and discloses nothing, rather than a record that cannot
# be trusted. Comparing the NUL-delimited enumeration with its terminator-free
# copy tests every path at once without naming any of them; the NUL delimiters
# occur in both copies and so cannot affect the comparison.
LC_ALL=C tr -d '\n\r' <"$work/candidates" >"$work/renderable" || unusable
cmp -s "$work/candidates" "$work/renderable" || unusable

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
#
# Either shape may bind more than once on one line, so classification walks
# every match: an allowlisted or non-literal binding earlier on a line says
# nothing about a later one.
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

# A value that opens with a quote is a literal string. The subscript form binds
# an expression rather than a literal when it does not.
function quoted_value(value,   first) {
	first = substr(value, 1, 1)
	return first == "\"" || first == "\047"
}

# Extracts the literal an assignment binds, ending a quoted value at the quote
# that closes it and an unquoted one where the value really ends: a comment
# marker preceded by whitespace, or a statement separator followed by it.
#
# Both terminators are deliberately narrow. A dotenv parser reads an unquoted
# value to the end of the line, so bounding on bare whitespace alone would let
# an allowlisted spelling stand in front of a live credential and clear the
# allowlist on its own. Requiring the surrounding whitespace keeps the two
# documented shapes -- a commented default and a second assignment -- readable
# while leaving anything glued to the value inside it.
function literal(rest,   quote, closing) {
	sub(/^[ \t]+/, "", rest)
	if (quoted_value(rest)) {
		quote = substr(rest, 1, 1)
		closing = index(substr(rest, 2), quote)
		if (closing > 0)
			return substr(rest, 1, closing + 1)
		return rest
	}
	# A sentinel space lets one rule bound a terminator that ends the line.
	# Trimming on the way out keeps it from reaching the caller.
	rest = rest " "
	sub(/([ \t]+#|;[ \t]).*$/, "", rest)
	return trim(rest)
}

function assigns_credential(   pos, rest) {
	pos = 1
	while (match(substr($0, pos), bare)) {
		pos += RSTART - 1 + RLENGTH
		rest = substr($0, pos)
		if (!allowed(normalize(literal(rest))))
			return 1
	}
	pos = 1
	while (match(substr($0, pos), quoted)) {
		pos += RSTART - 1 + RLENGTH
		rest = substr($0, pos)
		if (!quoted_value(rest))
			continue
		if (!allowed(normalize(literal(rest))))
			return 1
	}
	return 0
}

# The URL literal ends at whitespace or at the quote that closes it, and only
# parameters before a fragment marker belong to the query. The parameter name is
# case-insensitive but keeps its underscore, so the generated `apiKey` protocol
# identifier is not this parameter.
function query_credential(tail,   mark, count, parts, param, i) {
	if (match(tail, terminator))
		tail = substr(tail, 1, RSTART - 1)
	if ((mark = index(tail, "#")) > 0)
		tail = substr(tail, 1, mark - 1)
	if ((mark = index(tail, "?")) == 0)
		return 0
	count = split(substr(tail, mark + 1), parts, "&")
	for (i = 1; i <= count; i++) {
		param = parts[i]
		if (tolower(substr(param, 1, 8)) == "api_key=" &&
		    !allowed(normalize(substr(param, 9))))
			return 1
	}
	return 0
}

# Host and scheme are matched case-folded while the value is read from the
# original line, so an allowlisted reference keeps the exact spelling the
# allowlist compares. Byte-for-byte case folding is what makes the two offsets
# interchangeable, which is why the caller runs under LC_ALL=C.
function url_credential(   lower, pos, after) {
	lower = tolower($0)
	pos = 1
	while (match(substr(lower, pos), provider)) {
		after = pos + RSTART - 1 + RLENGTH
		pos = after
		# A longer hostname that merely begins with a documented host is a
		# different host, not the provider.
		if (substr(lower, after, 1) ~ /^[a-z0-9.-]$/)
			continue
		if (query_credential(substr($0, after)))
			return 1
	}
	return 0
}

BEGIN {
	bare = "(^|[^A-Za-z0-9_])" name "[ \t]*[:=]"
	quoted = "[\"\047]" name "[\"\047][ \t]*\\]?[ \t]*[:=][ \t]*"
	provider = "https?://(" hosts ")"
	terminator = "[ \t\"\047]"
}

(index($0, name) > 0 && assigns_credential()) ||
(index($0, "://") > 0 && url_credential()) {
	path = FILENAME
	sub(/^\.\//, "", path)
	printf "%s:%d\n", path, FNR
}
'

# The `./` prefix keeps a path containing `=` from being read as an awk variable
# assignment and a leading `-` from being read as an option.
LC_ALL=C xargs -0 -I{} awk -v name="$name" -v placeholder="$placeholder" \
	-v hosts="$hosts" "$detect" ./{} \
	<"$work/candidates" >"$work/records" 2>/dev/null || unusable

LC_ALL=C sort -t: -k1,1 -k2,2n -u -o "$work/sorted" "$work/records" || unusable
[ -s "$work/sorted" ] || exit 0

while IFS= read -r location; do
	printf '%s: possible MeteoSIX credential\n' "$location" >&2
done <"$work/sorted"
exit 1
