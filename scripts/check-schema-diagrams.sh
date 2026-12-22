#!/bin/sh
# Prove that the entity-relationship diagrams in docs/reference/schema.md (and,
# when tracked, docs/en/reference/schema.md) name exactly the tables the
# migrations leave in the schema.
#
# Tracked migrations are replayed in file-name order, reading only their
# `-- +goose Up` sections: `CREATE TABLE` adds a table, `ALTER TABLE … RENAME
# TO` renames it and `DROP TABLE` removes it. Diagram entities are the names
# declared or related inside Mermaid `erDiagram` blocks. Columns are not
# compared: the migrations remain their source of truth.
set -eu

document=docs/reference/schema.md
en_document=docs/en/reference/schema.md
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

unusable() {
	printf 'Unable to check the schema diagrams.\n' >&2
	exit 2
}

top="$(git rev-parse --show-toplevel 2>/dev/null)" || unusable
CDPATH= cd -- "$top" || unusable

git ls-files -- "$document" >"$work/document" || unusable
if [ ! -s "$work/document" ]; then
	printf '%s: not tracked\n' "$document" >&2
	exit 1
fi
git ls-files -- "$en_document" >"$work/en_document" || unusable
git ls-files -- 'db/migrations/*.sql' >"$work/migrations" || unusable

set --
while IFS= read -r file; do
	set -- "$@" "$file"
done <"$work/migrations"

replay='
function name(token) {
	gsub(/[";(]/, "", token)
	sub(/^[a-z_][a-z0-9_]*\./, "", token)
	return token
}

/^--[ \t]*\+goose[ \t]+up/ { up = 1; next }
/^--[ \t]*\+goose[ \t]+down/ { up = 0; next }
!up { next }

{
	n = split($0, word, /[ \t,]+/)
	if (word[1] == "") { for (i = 1; i < n; i++) word[i] = word[i + 1]; n-- }
	if (word[1] == "create" && word[2] == "table") {
		i = 3
		if (word[i] == "if") i += 3
		tables[name(word[i])] = 1
	} else if (word[1] == "drop" && word[2] == "table") {
		i = 3
		if (word[i] == "if") i += 2
		for (; i <= n; i++) {
			if (word[i] == "cascade" || word[i] == "restrict") break
			delete tables[name(word[i])]
		}
	} else if (word[1] == "alter" && word[2] == "table") {
		i = 3
		if (word[i] == "if") i += 2
		if (word[i] == "only") i++
		if (word[i + 1] == "rename" && word[i + 2] == "to") {
			delete tables[name(word[i])]
			tables[name(word[i + 3])] = 1
		}
	}
}

END { for (t in tables) print t }
'

entities='
/^ ? ? ?(```|~~~)/ {
	if (fence) { fence = 0; diagram = 0 } else { fence = 1; mermaid = ($0 ~ /mermaid/); first = 1 }
	next
}
!fence || !mermaid { next }
first && /[^ \t]/ { first = 0; diagram = ($1 == "erDiagram"); next }
!diagram { next }
$2 == "{" || $1 ~ /\{$/ {
	entity = $1
	sub(/\{$/, "", entity)
	print entity
	next
}
$2 ~ /(--|\.\.)/ { print $1; print $3 }
'

# Migrations are replayed as one lowercased stream. A Down marker closes each
# file so an Up section never runs into the next file's preamble.
status=0
if [ "$#" -gt 0 ]; then
	for migration in "$@"; do
		tr 'A-Z' 'a-z' <"$migration"
		printf '\n-- +goose down\n'
	done | LC_ALL=C awk "$replay" | LC_ALL=C sort -u >"$work/tables" || status=$?
else
	: >"$work/tables"
fi
[ "$status" -eq 0 ] || unusable

found=0
check_document() {
	doc="$1"
	LC_ALL=C awk "$entities" "$doc" | LC_ALL=C sort -u >"$work/entities" || unusable
	LC_ALL=C comm -23 "$work/tables" "$work/entities" >"$work/missing" || unusable
	LC_ALL=C comm -13 "$work/tables" "$work/entities" >"$work/extra" || unusable
	if [ -s "$work/missing" ] || [ -s "$work/extra" ]; then
		found=1
	fi
	while IFS= read -r table; do
		printf '%s: table missing from the entity-relationship diagrams: %s\n' "$doc" "$table" >&2
	done <"$work/missing"
	while IFS= read -r entity; do
		printf '%s: diagram entity not created by the migrations: %s\n' "$doc" "$entity" >&2
	done <"$work/extra"
}

check_document "$document"
if [ -s "$work/en_document" ]; then
	check_document "$en_document"
fi
exit "$found"
