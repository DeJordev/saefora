#!/bin/sh
# Behavioural test for the backup chain: the VPS forced export command, the
# pull into Restic on the backup machine with its Telegram alert, and the guided restore.
# Deterministic doubles replace ssh, restic, curl, runuser and the PostgreSQL
# client tools. Every double appends "<name> <args>" to $WORK/calls; curl
# keeps the alert configuration it reads on stdin in $WORK/alert.
set -eu

backup="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

doubles="$work/doubles"
mkdir -p "$doubles"
cat >"$doubles/double" <<'EOF'
#!/bin/sh
name="$(basename "$0")"
printf '%s %s\n' "$name" "$*" >>"$WORK/calls"
case "$name" in
pg_dump)
	[ -z "${PG_DUMP_FAIL:-}" ] || { printf 'partial'; exit 1; }
	printf 'custom-dump'
	;;
ssh)
	[ -z "${SSH_FAIL:-}" ] || exit 255
	printf 'custom-dump'
	;;
restic)
	case "$1" in
	backup)
		[ -z "${RESTIC_BACKUP_FAIL:-}" ] || exit 1
		while [ "$1" != -- ]; do shift; done
		shift
		"$@" >"$WORK/snapshot" || exit 1
		;;
	forget) [ -z "${RESTIC_FORGET_FAIL:-}" ] || exit 1 ;;
	check) [ -z "${RESTIC_CHECK_FAIL:-}" ] || exit 1 ;;
	esac
	;;
curl)
	cat >"$WORK/alert"
	[ -z "${CURL_FAIL:-}" ] || exit 7
	;;
runuser)
	while [ "$1" != -- ]; do shift; done
	shift
	exec "$@"
	;;
pg_restore)
	case "$*" in
	*--list*) [ -z "${ARCHIVE_CORRUPT:-}" ] || exit 1 ;;
	*) [ -z "${PG_RESTORE_FAIL:-}" ] || exit 1 ;;
	esac
	;;
createdb) [ -z "${TARGET_EXISTS:-}" ] || exit 1 ;;
psql) printf '%s\n' "${RESTORED_VERSION-2}" ;;
esac
exit 0
EOF
chmod +x "$doubles/double"
bin="$work/bin"
mkdir -p "$bin"
for tool in pg_dump ssh restic curl runuser pg_restore createdb psql; do
	ln -s "$doubles/double" "$bin/$tool"
done

failures=0
restic_password='sentinel-restic-password'
bot_token='123456:sentinel-bot-token'

fail() {
	printf 'FAIL: %s\n' "$1" >&2
	failures=$((failures + 1))
}

reset() {
	rm -f "$work/calls" "$work/alert" "$work/snapshot" "$work/out" "$work/err"
	: >"$work/calls"
}

# run <expected-exit> <env assignments...> <script> <args...>
run() {
	expected="$1"
	shift
	status=0
	env PATH="$bin:/usr/bin:/bin" WORK="$work" "$@" >"$work/out" 2>"$work/err" || status=$?
	[ "$status" -eq "$expected" ] || fail "exit $status, want $expected for: $*"
	if grep -F -q -e "$restic_password" -e "$bot_token" "$work/out" "$work/err" "$work/calls"; then
		fail "secret exposed: $*"
	fi
}

called() {
	grep -F -q -- "$1" "$work/calls" || fail "not called '$1': $2"
}

not_called() {
	if grep -F -q -- "$1" "$work/calls"; then fail "called '$1': $2"; fi
}

said() {
	grep -F -q -- "$1" "$work/err" || fail "stderr lacks '$1': $2"
}

# --- VPS forced export command ---------------------------------------------
export_cmd="$backup/vps-export-backup.sh"

# Only the bare forced command reaches PostgreSQL, and its stdout is the dump.
reset
run 0 "$export_cmd"
called 'pg_dump --format=custom --no-password --dbname=saefora' 'export'
[ "$(cat "$work/out")" = custom-dump ] || fail 'export stdout is not the dump'
reset
run 0 SSH_ORIGINAL_COMMAND= "$export_cmd"
called 'pg_dump' 'empty requested command'

# Any requested command or argument is refused before PostgreSQL is touched.
for hostile in 'pg_dump --file=/tmp/x' 'sh' 'export; id' '$(id)' ' '; do
	reset
	run 2 SSH_ORIGINAL_COMMAND="$hostile" "$export_cmd"
	not_called pg_dump "requested command '$hostile'"
	[ ! -s "$work/out" ] || fail "refused export wrote to stdout: '$hostile'"
done
reset
run 2 "$export_cmd" --file=/tmp/x
not_called pg_dump 'positional argument'

# A failed dump exits non-zero so the puller never keeps it.
reset
run 1 PG_DUMP_FAIL=1 "$export_cmd"
said 'pg_dump failed' 'failed dump'

# --- Backup machine pull into Restic -----------------------------------------
pull="$backup/pull-backup.sh"
printf '%s\n' "$restic_password" >"$work/restic-password"
: >"$work/backup-key"
pull_env="RESTIC_REPOSITORY=$work/repo RESTIC_PASSWORD_FILE=$work/restic-password
SAEFORA_BACKUP_SSH_TARGET=saefora_backup@vps.example SAEFORA_BACKUP_SSH_KEY=$work/backup-key
TELEGRAM_BOT_TOKEN=$bot_token TELEGRAM_CHAT_ID=-1001 SAEFORA_ALERT_HOST=backup-host"

# run_pull <expected-exit> <extra env assignments...>
run_pull() {
	expected="$1"
	shift
	# pull_env holds whitespace-free assignments, split on purpose.
	run "$expected" $pull_env "$@" "$pull"
}

alerted() {
	[ -f "$work/alert" ] || { fail "no alert: $2"; return; }
	grep -F -q -- "$1" "$work/alert" || fail "alert lacks '$1': $2"
}

no_alert() {
	[ ! -f "$work/alert" ] || fail "unexpected alert: $1"
}

# The VPS stream becomes a snapshot, then retention and verification run.
reset
run_pull 0
[ "$(cat "$work/snapshot" 2>/dev/null)" = custom-dump ] || fail 'snapshot does not hold the VPS stream'
called 'restic backup --tag saefora --host saefora-vps --stdin-filename saefora.dump --stdin-from-command --' 'snapshot'
pqc_kex='mlkem768x25519-sha256,sntrup761x25519-sha512@openssh.com'
pqc_aead='-o Ciphers=chacha20-poly1305@openssh.com,aes256-gcm@openssh.com -o MACs=hmac-sha2-512-etm@openssh.com,hmac-sha2-256-etm@openssh.com'
called "ssh -T -o BatchMode=yes -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes -o KexAlgorithms=$pqc_kex $pqc_aead -p 22 -i $work/backup-key -- saefora_backup@vps.example" 'hybrid post-quantum transport on the default port'
called 'restic forget --tag saefora --prune --keep-daily 7 --keep-weekly 5 --keep-monthly 12' 'retention 7/5/12'
called 'restic check' 'verification'
not_called 'curl' 'success'
no_alert 'success'

# An explicit SSH port reaches ssh with the same hybrid key exchange.
reset
run_pull 0 SAEFORA_BACKUP_SSH_PORT=2222
called "ssh -T -o BatchMode=yes -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes -o KexAlgorithms=$pqc_kex $pqc_aead -p 2222 -i $work/backup-key -- saefora_backup@vps.example" 'custom SSH port'

# Every failing stage stops the chain, alerts with its name and exits 1.
reset
run_pull 1 SSH_FAIL=1
alerted 'Stage: ssh-export' 'SSH transport failure'
alerted 'Host: backup-host' 'alert host label'
not_called 'restic forget' 'retention after a failed export'
said 'SSH export from the VPS failed' 'SSH transport failure'
grep -q '^pull-backup: ' "$work/err" || fail 'pull log lacks the pull-backup: prefix'
reset
run_pull 1 RESTIC_BACKUP_FAIL=1
alerted 'Stage: snapshot' 'snapshot write failure'
not_called 'restic forget' 'retention after a failed snapshot'
reset
run_pull 1 RESTIC_FORGET_FAIL=1
alerted 'Stage: retention' 'retention failure'
not_called 'restic check' 'verification after failed retention'
reset
run_pull 1 RESTIC_CHECK_FAIL=1
alerted 'Stage: verification' 'restic check failure'

# The token travels to curl only on stdin.
grep -F -q "bot$bot_token/sendMessage" "$work/alert" || fail 'alert does not address the bot'
grep -F -q 'chat_id=-1001' "$work/alert" || fail 'alert does not address the chat'

# A failed delivery is reported and the stage failure is kept.
reset
run_pull 1 RESTIC_CHECK_FAIL=1 CURL_FAIL=1
said 'Telegram alert delivery failed' 'failed delivery'

# Missing or unsafe configuration is refused before any transfer and alerted.
for broken in RESTIC_REPOSITORY= SAEFORA_BACKUP_SSH_TARGET= SAEFORA_BACKUP_SSH_TARGET=-oProxyCommand=id \
	"SAEFORA_BACKUP_SSH_KEY=$work/missing-key" "RESTIC_PASSWORD_FILE=$work/missing-password" \
	SAEFORA_BACKUP_SSH_PORT=0 SAEFORA_BACKUP_SSH_PORT=65536 \
	SAEFORA_BACKUP_SSH_PORT=022 SAEFORA_BACKUP_SSH_PORT=-oProxyCommand=id; do
	reset
	run_pull 2 "$broken"
	not_called 'restic' "configuration $broken"
	not_called 'ssh' "configuration $broken"
	alerted 'Stage: configuration' "configuration $broken"
done

# Without Telegram credentials a failure still exits non-zero, unsent.
reset
run_pull 1 SSH_FAIL=1 TELEGRAM_BOT_TOKEN=
not_called 'curl' 'no bot token'
said 'TELEGRAM_BOT_TOKEN' 'no bot token'

# --- Guided restore -----------------------------------------------------------
restore="$backup/restore-backup.sh"
migrations="$work/migrations"
mkdir -p "$migrations"
: >"$migrations/00001_platform.sql"
: >"$migrations/00002_next.sql"
printf 'custom-dump' >"$work/saefora.dump"
target="--dump $work/saefora.dump --database saefora_restore --owner saefora --migrations $migrations"

# run_restore <expected-exit> <env assignments...> -- <restore args...>
run_restore() {
	expected="$1"
	shift
	assignments=''
	while [ "$1" != -- ]; do assignments="$assignments $1"; shift; done
	shift
	# Assignments and arguments are whitespace-free, split on purpose.
	run "$expected" $assignments "$restore" "$@"
}

# Without explicit confirmation nothing runs.
reset
run_restore 2 -- $target
said '--confirm-restore' 'missing confirmation'
not_called 'createdb' 'unconfirmed restore'
not_called 'pg_restore' 'unconfirmed restore'

# A confirmed restore checks the archive, creates a clean target, restores in
# one transaction and accepts the schema the release expects.
reset
run_restore 0 -- --confirm-restore $target
called 'pg_restore --list' 'archive check'
called 'createdb --owner=saefora saefora_restore' 'clean target'
called 'pg_restore --exit-on-error --single-transaction --dbname=saefora_restore' 'restore'
called 'psql -X -A -t -v ON_ERROR_STOP=1 --dbname=saefora_restore' 'schema version query'
said 'schema version 2 matches' 'compatible schema'
first="$(grep -n 'createdb' "$work/calls" | head -n 1 | cut -d: -f1)"
second="$(grep -n 'single-transaction' "$work/calls" | head -n 1 | cut -d: -f1)"
[ -n "$first" ] && [ -n "$second" ] && [ "$first" -lt "$second" ] || fail 'restore before creating the target'

# A relative dump path is read from the caller's directory.
reset
cd "$work"
run_restore 0 -- --confirm-restore --dump saefora.dump --database saefora_restore --owner saefora --migrations "$migrations"
cd - >/dev/null

# A corrupt archive is refused before any database is created.
reset
run_restore 1 ARCHIVE_CORRUPT=1 -- --confirm-restore $target
not_called 'createdb' 'corrupt archive'

# An existing target database is never overwritten.
reset
run_restore 1 TARGET_EXISTS=1 -- --confirm-restore $target
not_called 'single-transaction' 'existing target'
said 'clean target' 'existing target'

# A failed restore and an incompatible schema are reported.
reset
run_restore 1 PG_RESTORE_FAIL=1 -- --confirm-restore $target
not_called 'psql' 'failed restore'
reset
run_restore 1 RESTORED_VERSION=1 -- --confirm-restore $target
said 'behind' 'older schema'
reset
run_restore 1 RESTORED_VERSION=3 -- --confirm-restore $target
said 'newer' 'newer schema'
reset
run_restore 1 RESTORED_VERSION= -- --confirm-restore $target
said 'no applied Goose version' 'missing schema version'

# Unsafe names and unknown options are usage errors.
for args in "--database x;y --owner saefora" "--database saefora --owner -x" "--force"; do
	reset
	run_restore 2 -- --confirm-restore --dump "$work/saefora.dump" --migrations "$migrations" $args
	not_called 'createdb' "arguments $args"
done

if [ "$failures" -ne 0 ]; then
	printf '%s backup check(s) failed\n' "$failures" >&2
	exit 1
fi
printf 'backup tests passed\n'
