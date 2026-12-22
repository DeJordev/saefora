#!/bin/sh
# Regression test for the schema entity-relationship diagram coverage check.
set -eu

repository_root="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
checker="$repository_root/scripts/check-schema-diagrams.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

repo="$work/repo"
mkdir -p "$repo/db/migrations" "$repo/docs/reference"
git -C "$repo" init -q

cat >"$repo/db/migrations/00001_first.sql" <<'EOF'
-- +goose Up
CREATE EXTENSION IF NOT EXISTS postgis;
CREATE TABLE alpha (
	id BIGINT PRIMARY KEY
);
create table if not exists public.beta (id BIGINT);
CREATE TABLE temporary_copy (id BIGINT);

-- +goose Down
DROP TABLE beta;
DROP TABLE alpha;
EOF
cat >"$repo/db/migrations/00002_second.sql" <<'EOF'
-- +goose Up
-- +goose StatementBegin
ALTER TABLE beta RENAME TO gamma;
-- +goose StatementEnd
DROP TABLE IF EXISTS temporary_copy;

-- +goose Down
CREATE TABLE temporary_copy (id BIGINT);
ALTER TABLE gamma RENAME TO beta;
EOF
cat >"$repo/docs/reference/schema.md" <<'EOF'
# Esquema

```mermaid
erDiagram
    alpha ||--o{ gamma : contains
    alpha {
        bigint id PK
        text not_an_entity
    }
```

```mermaid
flowchart LR
    ignored_node --> other_node
```

```sql
CREATE TABLE ignored_sql (id BIGINT);
```

```text
erDiagram
    shown_as_source {
        bigint id PK
    }
```
EOF
git -C "$repo" add db docs

run_check() {
	if (cd "$repo" && "$checker") >"$work/stdout" 2>"$work/stderr"; then
		check_status=0
	else
		check_status=$?
	fi
}

run_check
[ "$check_status" -eq 0 ] || {
	printf 'expected clean check, got %s:\n' "$check_status" >&2
	cat "$work/stderr" >&2
	exit 1
}
[ ! -s "$work/stdout" ] && [ ! -s "$work/stderr" ] || {
	printf 'clean check was not silent\n' >&2
	exit 1
}

mkdir -p "$repo/docs/en/reference"
cat >"$repo/docs/en/reference/schema.md" <<'EOF'
# Schema

```mermaid
erDiagram
    alpha ||--o{ gamma : contains
    alpha {
        bigint id PK
    }
```
EOF
git -C "$repo" add docs/en/reference/schema.md
run_check
[ "$check_status" -eq 0 ] || {
	printf 'expected clean dual-language check, got %s:\n' "$check_status" >&2
	cat "$work/stderr" >&2
	exit 1
}
[ ! -s "$work/stdout" ] && [ ! -s "$work/stderr" ] || {
	printf 'clean dual-language check was not silent\n' >&2
	exit 1
}

cat >"$repo/docs/en/reference/schema.md" <<'EOF'
# Schema

```mermaid
erDiagram
    alpha {
        bigint id PK
    }
    stale_en_table {
        bigint id PK
    }
```
EOF
git -C "$repo" add docs/en/reference/schema.md
run_check
[ "$check_status" -eq 1 ] || { printf 'expected English findings, got %s\n' "$check_status" >&2; exit 1; }
[ ! -s "$work/stdout" ] || { printf 'English findings appeared on stdout\n' >&2; exit 1; }
cat >"$work/expected" <<'EOF'
docs/en/reference/schema.md: table missing from the entity-relationship diagrams: gamma
docs/en/reference/schema.md: diagram entity not created by the migrations: stale_en_table
EOF
cmp -s "$work/stderr" "$work/expected" || {
	printf 'unexpected English diagnostics:\n' >&2
	diff "$work/expected" "$work/stderr" >&2 || true
	exit 1
}
git -C "$repo" rm -q -f docs/en/reference/schema.md

cat >"$repo/db/migrations/00003_third.sql" <<'EOF'
-- +goose Up
CREATE TABLE delta (id BIGINT);

-- +goose Down
DROP TABLE delta;
EOF
cat >>"$repo/docs/reference/schema.md" <<'EOF'

```mermaid
erDiagram
    stale_table {
        bigint id PK
    }
```
EOF
git -C "$repo" add db docs
run_check
[ "$check_status" -eq 1 ] || { printf 'expected findings, got %s\n' "$check_status" >&2; exit 1; }
[ ! -s "$work/stdout" ] || { printf 'findings appeared on stdout\n' >&2; exit 1; }
cat >"$work/expected" <<'EOF'
docs/reference/schema.md: table missing from the entity-relationship diagrams: delta
docs/reference/schema.md: diagram entity not created by the migrations: stale_table
EOF
cmp -s "$work/stderr" "$work/expected" || {
	printf 'unexpected diagnostics:\n' >&2
	diff "$work/expected" "$work/stderr" >&2 || true
	exit 1
}

git -C "$repo" rm -q -f docs/reference/schema.md
run_check
[ "$check_status" -eq 1 ] || { printf 'expected a missing-document finding, got %s\n' "$check_status" >&2; exit 1; }
printf 'docs/reference/schema.md: not tracked\n' >"$work/expected"
cmp -s "$work/stderr" "$work/expected" || {
	printf 'unexpected diagnostics for a missing document:\n' >&2
	diff "$work/expected" "$work/stderr" >&2 || true
	exit 1
}
