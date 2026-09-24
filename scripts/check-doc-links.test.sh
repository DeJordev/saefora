#!/bin/sh
# Regression test for the Markdown link checker.
set -eu

repository_root="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
checker="$repository_root/scripts/check-doc-links.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

repo="$work/repo"
mkdir -p "$repo/docs/guides"
git -C "$repo" init -q

cat >"$repo/README.md" <<'EOF'
# Proxecto

[Guía](docs/guide.md#área-de-traballo) and [copy](docs/guide.md#área-de-traballo-1).
[Punctuation](docs/guide.md#que-é-o-oco-dun-arquivo) [code](docs/guide.md#o-comando-sync-e-a-súa-saída)
[Own](#proxecto) [licence](LICENSE) [folder](docs/guides/) ![image](docs/guide.md)
[Web](https://example.org/missing.md) [mail](mailto:someone@example.org) [titled](docs/guide.md "Title")
[Angle](<docs/guide.md#área-de-traballo>) [html anchor](docs/guide.md#custom-id)
Inline `[ignored](missing.md)` code.

```sh
[ignored](missing.md)
```
EOF
cat >"$repo/docs/guide.md" <<'EOF'
# Área de traballo

## Área de traballo

## ¿Que é o «oco» dun arquivo?

## O comando `sync` e a [súa](../README.md) saída

<a id="custom-id"></a>
EOF
printf 'Licence.\n' >"$repo/LICENSE"
printf 'Nested.\n' >"$repo/docs/guides/index.md"
git -C "$repo" add README.md docs LICENSE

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

printf 'Untracked.\n' >"$repo/docs/untracked.md"
cat >>"$repo/docs/guide.md" <<'EOF'
[Missing file](missing.md)
[Missing anchor](../README.md#nowhere)
[Missing own anchor](#nowhere)
[Outside](../../LICENSE)
[Untracked](untracked.md)
[Anchor in a non-Markdown file](../LICENSE#top)
EOF
git -C "$repo" add docs/guide.md
run_check
[ "$check_status" -eq 1 ] || { printf 'expected findings, got %s\n' "$check_status" >&2; exit 1; }
[ ! -s "$work/stdout" ] || { printf 'findings appeared on stdout\n' >&2; exit 1; }
cat >"$work/expected" <<'EOF'
docs/guide.md:10: missing link target: missing.md
docs/guide.md:11: missing anchor: ../README.md#nowhere
docs/guide.md:12: missing anchor: #nowhere
docs/guide.md:13: missing link target: ../../LICENSE
docs/guide.md:14: missing link target: untracked.md
docs/guide.md:15: missing anchor: ../LICENSE#top
EOF
cmp -s "$work/stderr" "$work/expected" || {
	printf 'unexpected diagnostics:\n' >&2
	diff "$work/expected" "$work/stderr" >&2 || true
	exit 1
}
