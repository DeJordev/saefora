#!/bin/sh
# Contract test for the host configuration under deploy/: the VPS systemd
# units and timers, the nftables edge policy, the environment templates and the
# backup account and homeserver backup pull.
#
# The structural checks are portable and run in `make test`. Linux validators
# need the release installed and root, so they run only when asked:
#   SAEFORA_HOST_VERIFY=1 deploy/host-config.test.sh
# runs `systemd-analyze verify` on the units and `nft -c -f` on the ruleset.
set -eu

deploy="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
units="$deploy/systemd"
failures=0

fail() {
	printf 'FAIL: %s\n' "$1" >&2
	failures=$((failures + 1))
}

# has <file> <exact line>
has() {
	grep -F -x -q -- "$2" "$1" || fail "$(basename "$1") lacks '$2'"
}

# lacks <file> <basic regex> <reason>
lacks() {
	if grep -v '^[[:space:]]*#' "$1" | grep -q -- "$2"; then
		fail "$(basename "$1"): $3"
	fi
}

# periodic <name> <command> <OnCalendar> <randomized>
periodic() {
	service="$units/saefora-$1.service"
	timer="$units/saefora-$1.timer"
	for file in "$service" "$timer"; do
		[ -f "$file" ] || { fail "missing $(basename "$file")"; return; }
	done
	has "$service" 'Type=oneshot'
	has "$service" 'User=saefora'
	has "$service" 'EnvironmentFile=/etc/saefora/saefora.env'
	has "$service" "ExecStart=/opt/saefora/current/bin/$2"
	lacks "$service" '^\[Install\]' 'a periodic service must start only from its timer'
	has "$timer" "OnCalendar=$3"
	has "$timer" 'Persistent=true'
	has "$timer" 'WantedBy=timers.target'
	if [ "$4" = randomized ]; then
		grep -q '^RandomizedDelaySec=' "$timer" || fail "$(basename "$timer") lacks a randomized delay"
	fi
}

periodic forecast-sync 'worker forecast sync' hourly randomized
periodic route-reconcile 'admin route reconcile' hourly randomized
periodic observations-sync 'worker observations sync' '*-*-* 02:30:00 UTC' fixed
periodic forecast-prune 'worker forecast prune' '*-*-* 03:30:00 UTC' fixed

has "$units/saefora-api.service" 'EnvironmentFile=/etc/saefora/saefora.env'
has "$units/saefora-api.service" 'RestartPreventExitStatus=2'
for service in "$units"/saefora-*.service; do
	name="$(basename "$service")"
	case "$name" in
	saefora-notify-failure@.service) continue ;;
	esac
	has "$service" 'OnFailure=saefora-notify-failure@%n.service'
	has "$service" 'NoNewPrivileges=yes'
	has "$service" 'ProtectSystem=strict'
	has "$service" 'ProtectHome=yes'
	has "$service" 'PrivateTmp=yes'
	lacks "$service" '^User=root' 'services must not run as root'
done

# The edge and the alert never hold application secrets.
lacks "$units/saefora-caddy.service" 'saefora\.env' 'Caddy must not load the application environment'
notifier="$units/saefora-notify-failure@.service"
has "$notifier" 'EnvironmentFile=/etc/saefora/telegram.env'
has "$notifier" 'ExecStart=/opt/saefora/current/deploy/systemd/notify-failure.sh %i'
lacks "$notifier" 'saefora\.env' 'the notifier must not load the application environment'
lacks "$notifier" '^OnFailure=' 'an alert failure must not trigger another alert'

# Templates name every secret but carry no value for it.
env_dir="$deploy/env"
for pair in production:ROUTE_PUBLICATION_TOKEN_KEY production:METEOSIX_API_KEY \
	telegram:TELEGRAM_BOT_TOKEN telegram:TELEGRAM_CHAT_ID; do
	has "$env_dir/${pair%%:*}.env.example" "${pair#*:}="
done
has "$env_dir/production.env.example" 'HTTP_ADDR=127.0.0.1:8080'
grep -q '^DATABASE_URL=postgres://saefora:replace-with-the-database-password@' \
	"$env_dir/production.env.example" || fail 'DATABASE_URL must keep its password placeholder'
lacks "$env_dir/telegram.env.example" '^DATABASE_URL\|^METEOSIX_API_KEY\|^ROUTE_PUBLICATION_TOKEN_KEY' \
	'the alert environment must not name application secrets'

# The VPS backup account forces the export command the release ships, with every SSH restriction.
backup="$deploy/backup"
keys="$backup/authorized_keys.example"
grep -q '^command="/opt/saefora/current/deploy/backup/vps-export-backup.sh",' "$keys" ||
	fail 'authorized_keys does not force the release export command'
for option in no-port-forwarding no-agent-forwarding no-X11-forwarding no-pty no-user-rc; do
	grep -v '^#' "$keys" | grep -q ",$option[, ]" || fail "authorized_keys lacks $option"
done

# The homeserver pull runs only from its timer, as the backup account, without
# application secrets.
unit="$backup/saefora-backup-pull.service"
timer="$backup/saefora-backup-pull.timer"
for line in 'Type=oneshot' 'User=saefora_backup' 'EnvironmentFile=/etc/saefora/backup.env' \
	'EnvironmentFile=/etc/saefora/telegram.env' 'ExecStart=/usr/local/lib/saefora/homeserver-pull-backup.sh' \
	'NoNewPrivileges=yes'; do
	grep -F -x -q -- "$line" "$unit" || fail "backup unit lacks '$line'"
done
if grep -q '^\[Install\]\|saefora\.env' "$unit"; then fail 'backup unit is enabled directly or loads saefora.env'; fi
for line in 'OnCalendar=*-*-* 04:30:00 UTC' 'Persistent=true' 'WantedBy=timers.target'; do
	grep -F -x -q -- "$line" "$timer" || fail "backup timer lacks '$line'"
done
template="$env_dir/backup.env.example"
for key in RESTIC_REPOSITORY RESTIC_PASSWORD_FILE SAEFORA_BACKUP_SSH_TARGET SAEFORA_BACKUP_SSH_KEY; do
	grep -q "^$key=" "$template" || fail "backup.env.example lacks $key"
done
if grep -q '^RESTIC_PASSWORD=\|^TELEGRAM_\|^DATABASE_URL' "$template"; then
	fail 'backup.env.example must name paths, not secrets'
fi

# The edge drops unsolicited traffic, limits HTTP(S) per address and logs nothing.
ruleset="$deploy/nftables/saefora.nft"
has "$ruleset" '		type filter hook input priority filter; policy drop;'
grep -q 'ip saddr limit rate over' "$ruleset" || fail 'no per-address IPv4 rate limit'
grep -q 'ip6 saddr limit rate over' "$ruleset" || fail 'no per-address IPv6 rate limit'
grep -q 'ct count over' "$ruleset" || fail 'no per-address connection limit'
lacks "$ruleset" '[[:space:]]log\([[:space:]]\|$\)' 'rules must not log client traffic'

if [ "${SAEFORA_HOST_VERIFY:-}" = 1 ]; then
	systemd-analyze verify "$units"/*.service "$units"/*.timer || fail 'systemd-analyze verify'
	nft -c -f "$ruleset" || fail 'nft -c'
fi

if [ "$failures" -ne 0 ]; then
	printf '%s host configuration check(s) failed\n' "$failures" >&2
	exit 1
fi
printf 'host-config: all checks passed\n'
