#!/bin/sh
# Reject relative links in tracked Markdown whose target file, or whose
# `#anchor`, would not resolve on GitHub.
#
# A target must be a tracked file or a directory holding one, inside the
# repository. An anchor must name an ATX heading, slugged as GitHub does, or an
# explicit HTML `id`/`name` in a tracked Markdown target. Links with a scheme
# (`https:`, `mailto:`…) are not checked: the gate runs offline. Fenced code
# blocks and inline code spans are skipped. Setext headings are not recognised.
#
# The slug is computed byte-wise in the C locale, so it lowercases only ASCII
# and the Galician/Spanish accented capitals listed below, and removes ASCII
# punctuation plus the listed typographic marks. A heading that relies on any
# other non-ASCII case or punctuation needs an explicit HTML anchor.
set -eu

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

unusable() {
	printf 'Unable to check Markdown links.\n' >&2
	exit 2
}

top="$(git rev-parse --show-toplevel 2>/dev/null)" || unusable
CDPATH= cd -- "$top" || unusable

git ls-files >"$work/tracked" || unusable
git ls-files -- '*.md' >"$work/markdown" || unusable
[ -s "$work/markdown" ] || exit 0

program='
function slug(text,    s, inner) {
	while (match(text, /\[[^]]*\]\([^)]*\)/)) {
		inner = substr(text, RSTART + 1)
		inner = substr(inner, 1, index(inner, "](") - 1)
		text = substr(text, 1, RSTART - 1) inner substr(text, RSTART + RLENGTH)
	}
	s = tolower(text)
	gsub(/Á/, "á", s); gsub(/É/, "é", s); gsub(/Í/, "í", s); gsub(/Ó/, "ó", s)
	gsub(/Ú/, "ú", s); gsub(/À/, "à", s); gsub(/È/, "è", s); gsub(/Ì/, "ì", s)
	gsub(/Ò/, "ò", s); gsub(/Ù/, "ù", s); gsub(/Ü/, "ü", s); gsub(/Ï/, "ï", s)
	gsub(/Ñ/, "ñ", s); gsub(/Ç/, "ç", s)
	gsub(/[]!"#$%&'"'"'()*+,.\/:;<=>?@[\\^`{|}~]/, "", s)
	gsub(/«|»|¿|¡|—|–|‘|’|“|”|…|·/, "", s)
	gsub(/ /, "-", s)
	return s
}

function add_anchor(file, name,    base) {
	base = name
	if ((file, base) in used) name = base "-" used[file, base]
	used[file, base]++
	anchors[file, name] = 1
}

function resolve(file, path,    dir, parts, n, i, stack, depth, out) {
	if (substr(path, 1, 1) == "/") {
		dir = ""
		path = substr(path, 2)
	} else {
		dir = file
		if (!sub(/\/[^\/]*$/, "", dir)) dir = ""
	}
	n = split((dir == "" ? "" : dir "/") path, parts, "/")
	depth = 0
	for (i = 1; i <= n; i++) {
		if (parts[i] == "" || parts[i] == ".") continue
		if (parts[i] == "..") {
			if (depth == 0) return ""
			depth--
			continue
		}
		stack[++depth] = parts[i]
	}
	out = ""
	for (i = 1; i <= depth; i++) out = out (i > 1 ? "/" : "") stack[i]
	return out
}

BEGIN {
	while ((getline path < tracked) > 0) {
		exists[path] = 1
		while (sub(/\/[^\/]*$/, "", path)) exists[path] = 1
	}
	close(tracked)
}

FNR == 1 { fence = 0 }

/^ ? ? ?(```|~~~)/ { fence = !fence; next }
fence { next }

/^ ? ? ?##?#?#?#?#?([ \t]|$)/ {
	heading = $0
	sub(/^ *#+[ \t]*/, "", heading)
	sub(/[ \t]+#+[ \t]*$/, "", heading)
	sub(/[ \t]+$/, "", heading)
	add_anchor(FILENAME, slug(heading))
}

{
	line = $0
	rest = line
	while (match(rest, /(id|name)="[^"]+"/)) {
		value = substr(rest, RSTART, RLENGTH)
		sub(/^[a-z]+="/, "", value)
		sub(/"$/, "", value)
		anchors[FILENAME, value] = 1
		rest = substr(rest, RSTART + RLENGTH)
	}

	gsub(/`[^`]*`/, "", line)
	while (match(line, /\]\([^)]*\)/)) {
		target = substr(line, RSTART + 2, RLENGTH - 3)
		line = substr(line, RSTART + RLENGTH)
		sub(/^[ \t]+/, "", target)
		if (substr(target, 1, 1) == "<") {
			target = substr(target, 2)
			sub(/>.*$/, "", target)
		} else {
			sub(/[ \t].*$/, "", target)
		}
		if (target == "" || target ~ /^[A-Za-z][A-Za-z0-9+.-]*:/) continue
		links++
		link_file[links] = FILENAME
		link_line[links] = FNR
		link_target[links] = target
	}
}

END {
	for (i = 1; i <= links; i++) {
		target = link_target[i]
		path = target
		anchor = ""
		if (index(path, "#")) {
			anchor = substr(path, index(path, "#") + 1)
			path = substr(path, 1, index(path, "#") - 1)
		}
		gsub(/%20/, " ", path)
		resolved = link_file[i]
		if (path != "") {
			resolved = resolve(link_file[i], path)
			if (resolved == "" || !(resolved in exists)) {
				printf "%s:%d: missing link target: %s\n", link_file[i], link_line[i], target
				found = 1
				continue
			}
		}
		if (anchor != "" && !((resolved, anchor) in anchors)) {
			printf "%s:%d: missing anchor: %s\n", link_file[i], link_line[i], target
			found = 1
		}
	}
	exit found ? 1 : 0
}
'

# One awk process must read every file: anchors are resolved across files.
set --
while IFS= read -r file; do
	set -- "$@" "$file"
done <"$work/markdown"

status=0
LC_ALL=C awk -v tracked="$work/tracked" "$program" "$@" >"$work/findings" 2>"$work/errors" ||
	status=$?
[ -s "$work/errors" ] && unusable
case "$status" in
0) exit 0 ;;
1) ;;
*) unusable ;;
esac
cat "$work/findings" >&2
exit 1
