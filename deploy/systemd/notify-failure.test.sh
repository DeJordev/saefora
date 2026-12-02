#!/bin/sh
# Behavioural test for the systemd OnFailure Telegram notifier. Deterministic
# doubles replace systemctl and curl, so no network or systemd is needed.
set -eu

script_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
notifier="$script_dir/notify-failure.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

bin="$work/bin"
mkdir -p "$bin"
cat >"$bin/systemctl" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >>"$WORK/systemctl.args"
printf '%s\n' 'Result=exit-code' 'ExecMainStatus=1' 'ActiveState=failed'
EOF
cat >"$bin/curl" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >>"$WORK/curl.args"
cat >"$WORK/curl.config"
printf 'curl: (22) https://api.telegram.org/bot%s/sendMessage failed\n' "$TELEGRAM_BOT_TOKEN" >&2
exit "${CURL_EXIT:-0}"
EOF
chmod +x "$bin/systemctl" "$bin/curl"

token='123456:sentinel-bot-token'
secrets="$token postgres://sentinel-database-url replace-with-your-own-meteosix-key sentinel-publication-key"
failures=0

fail() {
	printf 'FAIL: %s\n' "$1" >&2
	failures=$((failures + 1))
}

# run <expected-exit> <args...>: runs the notifier with sentinel secrets in the
# environment; extra variables come from the caller's `env` prefix.
run() {
	expected="$1"
	shift
	rm -f "$work"/curl.* "$work"/systemctl.args "$work"/out "$work"/err
	status=0
	env PATH="$bin:/usr/bin:/bin" WORK="$work" \
		DATABASE_URL=postgres://sentinel-database-url \
		METEOSIX_API_KEY='replace-with-your-own-meteosix-key' \
		ROUTE_PUBLICATION_TOKEN_KEY=sentinel-publication-key \
		"$@" >"$work/out" 2>"$work/err" || status=$?
	[ "$status" -eq "$expected" ] || fail "exit $status, want $expected for: $*"
}

assert_no_secrets() {
	for secret in $secrets; do
		for file in "$work/out" "$work/err" "$work/curl.args"; do
			[ -f "$file" ] || continue
			if grep -F -q -- "$secret" "$file"; then
				fail "$(basename "$file") exposes a secret: $1"
			fi
		done
	done
	if [ -f "$work/curl.config" ] && grep -F -e sentinel-database-url -e replace-with-your-own-meteosix-key \
		-e sentinel-publication-key -q "$work/curl.config"; then
		fail "alert payload carries an application secret: $1"
	fi
}

assert_not_sent() {
	[ ! -f "$work/curl.args" ] || fail "curl ran: $1"
}

# Missing bot credentials fail with the configuration status before any call.
run 2 TELEGRAM_CHAT_ID=42 "$notifier" saefora-forecast-sync.service
assert_not_sent 'missing token'
grep -q 'TELEGRAM_BOT_TOKEN' "$work/err" || fail 'missing token is not named'
assert_no_secrets 'missing token'

run 2 TELEGRAM_BOT_TOKEN="$token" "$notifier" saefora-forecast-sync.service
assert_not_sent 'missing chat id'
grep -q 'TELEGRAM_CHAT_ID' "$work/err" || fail 'missing chat id is not named'
assert_no_secrets 'missing chat id'

# Malformed credentials are rejected before they can shape the request.
run 2 TELEGRAM_BOT_TOKEN="$token" TELEGRAM_CHAT_ID=not-a-number "$notifier" saefora-api.service
assert_not_sent 'non-numeric chat id'
run 2 TELEGRAM_BOT_TOKEN='bad"token' TELEGRAM_CHAT_ID=42 "$notifier" saefora-api.service
assert_not_sent 'unsafe token'

# A missing, extra or unsafe unit argument is rejected before any call.
for args in '' 'a.service b.service' 'bad;unit' 'bad"unit' '-p'; do
	# shellcheck disable=SC2086 # Word splitting builds the argument list.
	run 2 TELEGRAM_BOT_TOKEN="$token" TELEGRAM_CHAT_ID=42 "$notifier" $args
	assert_not_sent "unit argument '$args'"
	[ ! -f "$work/systemctl.args" ] || fail "systemctl ran for '$args'"
done

# A valid failure sends one alert naming unit, host and safe state only.
run 0 TELEGRAM_BOT_TOKEN="$token" TELEGRAM_CHAT_ID=42 SAEFORA_ALERT_HOST=vps-main \
	"$notifier" saefora-forecast-sync.service
[ "$(wc -l <"$work/curl.args")" -eq 1 ] || fail 'curl did not run exactly once'
grep -q -- '--config -' "$work/curl.args" || fail 'curl does not read its request from stdin'
grep -F -q "url = \"https://api.telegram.org/bot$token/sendMessage\"" "$work/curl.config" ||
	fail 'request does not target the bot sendMessage endpoint'
grep -F -q 'chat_id=42' "$work/curl.config" || fail 'request lacks the chat id'
for expected in saefora-forecast-sync.service vps-main exit-code 'ExecMainStatus: 1'; do
	grep -F -q -- "$expected" "$work/curl.config" || fail "alert lacks '$expected'"
done
grep -q 'saefora-forecast-sync.service' "$work/systemctl.args" || fail 'systemctl was not asked about the unit'
assert_no_secrets 'successful alert'

# Template instances pass the escaped unit name; it stays a safe argument.
run 0 TELEGRAM_BOT_TOKEN="$token" TELEGRAM_CHAT_ID=-1001 SAEFORA_ALERT_HOST=vps-main \
	"$notifier" 'saefora-notify-failure@x.service'
grep -F -q 'saefora-notify-failure@x.service' "$work/curl.config" || fail 'template instance name lost'

# A delivery failure is reported without curl's diagnostics, which carry the token.
run 1 TELEGRAM_BOT_TOKEN="$token" TELEGRAM_CHAT_ID=42 SAEFORA_ALERT_HOST=vps-main CURL_EXIT=22 \
	"$notifier" saefora-api.service
grep -q 'curl exit 22' "$work/err" || fail 'delivery failure does not report the curl status'
assert_no_secrets 'delivery failure'

# An unsafe host label is replaced instead of reaching the request.
run 0 TELEGRAM_BOT_TOKEN="$token" TELEGRAM_CHAT_ID=42 SAEFORA_ALERT_HOST='bad"host' \
	"$notifier" saefora-api.service
if grep -F -q 'bad"host' "$work/curl.config"; then
	fail 'unsafe host label reached the request'
fi

if [ "$failures" -ne 0 ]; then
	printf '%s notifier check(s) failed\n' "$failures" >&2
	exit 1
fi
printf 'notify-failure: all checks passed\n'
