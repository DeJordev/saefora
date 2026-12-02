#!/bin/sh
# Sends a Telegram alert for a failed systemd unit. It runs as
# saefora-notify-failure@<unit>.service, the OnFailure= target of every Sae Fora
# unit, and receives the failed unit name as its only argument.
#
# Environment (read from its own file, never the application environment):
#   TELEGRAM_BOT_TOKEN   Bot token; required. Never printed or put on a command line.
#   TELEGRAM_CHAT_ID     Destination chat id; required.
#   SAEFORA_ALERT_HOST   Logical host label in the alert; defaults to `uname -n`.
#
# The alert carries only the unit name, the host label and the unit's systemd
# Result, ExecMainStatus and ActiveState. It never reads journal output or other
# environment variables, so application secrets cannot reach the message. The
# token travels to curl on stdin and curl's own diagnostics are discarded,
# because they may echo the request URL that contains it.
#
# Exit status: 0 sent, 1 delivery failed, 2 invalid argument or configuration.
set -eu

die_config() {
	printf 'notify-failure: %s\n' "$1" >&2
	exit 2
}

# safe_token prints $1 when it uses only characters valid in a systemd unit
# name or host label, otherwise $2.
safe_token() {
	case "$1" in
	'' | -* | *[!A-Za-z0-9@._:-]*) printf '%s' "$2" ;;
	*) printf '%s' "$1" ;;
	esac
}

[ "$#" -eq 1 ] || die_config 'expected exactly one failed unit name'
unit="$(safe_token "$1" '')"
[ -n "$unit" ] || die_config 'failed unit name contains unsupported characters'
[ "${#unit}" -le 256 ] || die_config 'failed unit name is too long'
[ -n "${TELEGRAM_BOT_TOKEN:-}" ] || die_config 'TELEGRAM_BOT_TOKEN is not set'
[ -n "${TELEGRAM_CHAT_ID:-}" ] || die_config 'TELEGRAM_CHAT_ID is not set'
case "${TELEGRAM_CHAT_ID#-}" in
'' | *[!0-9]*) die_config 'TELEGRAM_CHAT_ID must be a numeric chat id' ;;
esac
case "$TELEGRAM_BOT_TOKEN" in
*[!A-Za-z0-9:_-]*) die_config 'TELEGRAM_BOT_TOKEN contains unsupported characters' ;;
esac

host="$(safe_token "${SAEFORA_ALERT_HOST:-$(uname -n)}" 'unknown-host')"

# Unknown units or an unreachable manager still produce an alert.
state="$(systemctl show --property=Result --property=ExecMainStatus --property=ActiveState -- "$unit" 2>/dev/null || true)"
property() {
	value="$(printf '%s\n' "$state" | sed -n "s/^$1=//p" | head -n 1)"
	safe_token "$value" 'unknown'
}

text="Sae Fora unit failed
Host: $host
Unit: $unit
Result: $(property Result)
ExecMainStatus: $(property ExecMainStatus)
ActiveState: $(property ActiveState)"

# Every interpolated value is restricted to quote- and backslash-free
# characters above, so the curl config strings need no escaping.
status=0
curl --config - >/dev/null 2>&1 <<EOF || status=$?
url = "https://api.telegram.org/bot$TELEGRAM_BOT_TOKEN/sendMessage"
fail
silent
max-time = 20
retry = 2
output = "/dev/null"
data-urlencode = "chat_id=$TELEGRAM_CHAT_ID"
data-urlencode = "text=$(printf '%s' "$text" | sed 's/$/\\n/' | tr -d '\n')"
EOF

if [ "$status" -ne 0 ]; then
	printf 'notify-failure: Telegram delivery for %s failed (curl exit %s)\n' "$unit" "$status" >&2
	exit 1
fi
