#!/bin/sh
# Regression test for a generated path deleted before the determinism check.
set -eu

repository_root="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/internal/generated" "$work/web/generated"
cp "$repository_root/scripts/check-generated.sh" "$work/check-generated.sh"
printf '%s\n' 'generated output' >"$work/internal/generated/removed.gen"

git -C "$work" init -q
git -C "$work" add internal/generated/removed.gen
rm "$work/internal/generated/removed.gen"

printf '%s\n' '#!/bin/sh' 'exit 0' >"$work/generate-nothing"
chmod +x "$work/generate-nothing"

if output="$(cd "$work" && MAKE="$work/generate-nothing" ./check-generated.sh 2>&1)"; then
	printf '%s\n' 'Expected a missing tracked generated file to fail the drift check.' >&2
	exit 1
fi

printf '%s\n' "$output" | grep -F 'Disappeared:' >/dev/null
printf '%s\n' "$output" | grep -F 'internal/generated/removed.gen' >/dev/null
