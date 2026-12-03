#!/bin/sh
# Reject references to private planning artifacts in tracked public content.
# go.sum and the embedded specification are excluded because a checksum or
# compressed base64 can coincidentally contain a marker; that specification's
# source, api/openapi.yaml, stays scanned. The private name of the external
# backup machine is matched in any letter case so public operations material
# keeps describing it only by its role.
set -eu

capability_marker="$(printf '%s%s' capabilities /)"
decision_prefix="$(printf '%s%s%s' A D R)"
task_prefix="$(printf '%s-' FC)"
spec_marker="$(printf '%s\\.%s' SPEC md)"
task_list_marker="$(printf '%s\\.%s' todo md)"
host_marker='[Hh][Oo][Mm][Ee][Ss][Ee][Rr][Vv][Ee][Rr]'
pattern="$capability_marker|$decision_prefix|${task_prefix}[0-9]|$spec_marker|$task_list_marker|$host_marker"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

unusable() {
	printf 'Unable to scan tracked content for private planning references.\n' >&2
	exit 2
}

top="$(git rev-parse --show-toplevel 2>/dev/null)" || unusable
CDPATH= cd -- "$top" || unusable

status=0
git grep -I -l -z -E -e "$pattern" -- :/ ':(exclude).gitignore' ':(exclude)go.sum' \
	':(exclude)internal/generated/spec/spec.gen.go' >"$work/candidates" 2>/dev/null ||
	status=$?
[ "$status" -le 1 ] || unusable
[ -s "$work/candidates" ] || exit 0

# Emit locations only. Matched text can include unrelated internal detail and
# is not needed to identify a line that requires rewriting.
detect='
{
	path = FILENAME
	sub(/^\.\//, "", path)
	if ($0 ~ pattern)
		printf "%s:%d\n", path, FNR
}
'
LC_ALL=C xargs -0 -I{} awk -v pattern="$pattern" "$detect" ./{} \
	<"$work/candidates" >"$work/records" 2>/dev/null || unusable
LC_ALL=C sort -t: -k1,1 -k2,2n -u -o "$work/sorted" "$work/records" || unusable
[ -s "$work/sorted" ] || exit 0

while IFS= read -r location; do
	printf '%s: private planning marker\n' "$location" >&2
done <"$work/sorted"
exit 1
