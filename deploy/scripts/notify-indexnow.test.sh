#!/bin/sh
# Behavioural test for the IndexNow host wrapper, notify-indexnow.sh. A node
# double records its arguments instead of contacting any remote endpoint.
set -eu

scripts="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

root="$work/opt"
key_dir="$work/indexnow"
state_dir="$work/state"
failures=0

fail() {
	printf 'FAIL: %s\n' "$1" >&2
	failures=$((failures + 1))
}

cat >"$work/node" <<'DOUBLE'
#!/bin/sh
printf '%s\n' "$*" >>"$WORK/calls"
DOUBLE
chmod +x "$work/node"

reset() {
	rm -rf "$root" "$key_dir" "$state_dir" "$work/calls" "$work/out" "$work/err"
	mkdir -p "$root/releases/code/generator/scripts" "$root/releases/code/live-web" "$key_dir" "$state_dir"
	: >"$root/releases/code/generator/scripts/indexnow.mjs"
	ln -s releases/code "$root/current"
	: >"$work/calls"
}

run() {
	expected="$1"
	shift
	status=0
	env WORK="$work" SAEFORA_ROOT="$root" SAEFORA_INDEXNOW_DIR="$key_dir" STATE_DIRECTORY="$state_dir" \
		SAEFORA_NODE="$work/node" "$@" sh "$scripts/notify-indexnow.sh" >"$work/out" 2>"$work/err" || status=$?
	[ "$status" -eq "$expected" ] || fail "exit $status, want $expected for: $* ($(cat "$work/err"))"
}

# Successful invocation forwards release, state and key file.
reset
printf 'a1b2c3d4e5f6g7h8\n' >"$key_dir/a1b2c3d4e5f6g7h8.txt"
run 0
expected_call="$root/releases/code/generator/scripts/indexnow.mjs --release $root/releases/code/live-web --state $state_dir/state.json --key-file $key_dir/a1b2c3d4e5f6g7h8.txt"
grep -F -x -q -- "$expected_call" "$work/calls" || fail "unexpected node call: $(cat "$work/calls")"

# A deployment in progress skips without invoking node.
reset
printf 'a1b2c3d4e5f6g7h8\n' >"$key_dir/a1b2c3d4e5f6g7h8.txt"
mkdir "$root/.deploy.lock"
run 0
[ ! -s "$work/calls" ] || fail 'invoked node during a deployment'

# Missing key directory or key file skips cleanly.
reset
rmdir "$key_dir"
run 0
[ ! -s "$work/calls" ] || fail 'invoked node without key directory'

reset
run 0
[ ! -s "$work/calls" ] || fail 'invoked node without key file'

# Multiple key files fail closed.
reset
printf 'keyone123456\n' >"$key_dir/keyone123456.txt"
printf 'keytwo123456\n' >"$key_dir/keytwo123456.txt"
run 1
[ ! -s "$work/calls" ] || fail 'invoked node with multiple key files'

# Missing live release or script fails closed.
reset
printf 'a1b2c3d4e5f6g7h8\n' >"$key_dir/a1b2c3d4e5f6g7h8.txt"
rm "$root/current"
run 1
[ ! -s "$work/calls" ] || fail 'invoked node without live release'

reset
printf 'a1b2c3d4e5f6g7h8\n' >"$key_dir/a1b2c3d4e5f6g7h8.txt"
rm "$root/releases/code/generator/scripts/indexnow.mjs"
run 1
[ ! -s "$work/calls" ] || fail 'invoked node without indexnow.mjs'

if [ "$failures" -ne 0 ]; then
	printf 'notify-indexnow: %d check(s) failed\n' "$failures" >&2
	exit 1
fi
echo 'notify-indexnow: all checks passed'
