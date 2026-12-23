#!/bin/sh
# Behavioural test for the nightly regeneration, regenerate.sh. A node double
# stands for build-routes.mjs: it writes a release under --output and switches
# `current` to it, or fails as configured, leaving its staging behind.
set -eu

scripts="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

root="$work/opt"
state="$work/state"
cache="$work/cache"
failures=0

fail() {
	printf 'FAIL: %s\n' "$1" >&2
	failures=$((failures + 1))
}

cat >"$work/node" <<'DOUBLE'
#!/bin/sh
printf 'node %s @%s\n' "$*" "$(pwd -P)" >>"$WORK/calls"
[ -f scripts/build-routes.mjs ] && [ -f node_modules/pkg/index.js ] || exit 9
: >node_modules/.written
while [ "$1" != --output ]; do shift; done
mkdir -p "$2/staging-x"
[ "${NODE_EXIT:-0}" -eq 0 ] || exit "$NODE_EXIT"
mkdir -p "$2/releases/$NEXT/public"
rm -f "$2/current"
ln -s "releases/$NEXT" "$2/current"
rm -rf "$2/staging-x"
DOUBLE
chmod +x "$work/node"

# reset: release `code` is live and still serves the web it shipped with.
reset() {
	rm -rf "$root" "$state" "$cache" "$work/calls"
	mkdir -p "$root/releases/code/generator/scripts" "$root/releases/code/generator/node_modules/pkg" \
		"$root/releases/code/web" "$state/code" "$cache"
	: >"$root/releases/code/generator/scripts/build-routes.mjs"
	: >"$root/releases/code/generator/node_modules/pkg/index.js"
	ln -s releases/code "$root/current"
	ln -s "$root/releases/code/web" "$state/code/current"
	: >"$work/calls"
}

# run <expected-exit> [VAR=value...]
run() {
	expected="$1"
	shift
	status=0
	env WORK="$work" SAEFORA_ROOT="$root" SAEFORA_WEB_STATE_DIR="$state" CACHE_DIRECTORY="$cache" \
		SAEFORA_NODE="$work/node" NEXT=g1 "$@" sh "$scripts/regenerate.sh" >"$work/out" 2>"$work/err" || status=$?
	[ "$status" -eq "$expected" ] || fail "exit $status, want $expected for: $* ($(cat "$work/err"))"
	[ -z "$(ls -A "$cache")" ] || fail "work directory left behind: $*"
}

serves() {
	[ "$(readlink "$state/code/current")" = "$1" ] || fail "serves $(readlink "$state/code/current"), want $1: $2"
}

generations() {
	actual="$(ls "$state/code/releases" 2>/dev/null | tr '\n' ' ')"
	[ "$actual" = "$1" ] || fail "generations '$actual', want '$1': $2"
}

reset
run 0
serves releases/g1 'first generation'
grep -q -- "scripts/build-routes.mjs --api-base http://127.0.0.1:8080 --output $state/code @" "$work/calls" ||
	fail 'generator not run against the loopback API'
grep -q "@$(cd "$cache" && pwd -P)/" "$work/calls" || fail 'generator did not run from a writable copy'
[ ! -e "$root/releases/code/generator/node_modules/.written" ] || fail 'generator wrote into the release'

# Only the active generation and the previous one are kept.
run 0 NEXT=g2
generations 'g1 g2 ' 'two generations'
run 0 NEXT=g3
generations 'g2 g3 ' 'retention'

# An API or generation failure keeps what is served and drops partial work.
run 1 NODE_EXIT=1 NEXT=g4
serves releases/g3 'failed generation'
generations 'g2 g3 ' 'failed generation'
[ ! -e "$state/code/staging-x" ] || fail 'partial generation kept'

# A deployment in progress is never overlapped.
reset
mkdir "$root/.deploy.lock"
run 0
serves "$root/releases/code/web" 'deployment in progress'
[ ! -s "$work/calls" ] || fail 'generated during a deployment'

# Without a prepared state directory nothing is generated.
reset
rm -rf "$state/code"
run 1
[ ! -s "$work/calls" ] || fail 'generated without a state directory'

if [ "$failures" -ne 0 ]; then
	printf 'regenerate: %d check(s) failed\n' "$failures" >&2
	exit 1
fi
echo 'regenerate: all checks passed'
