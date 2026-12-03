#!/bin/sh
# Pulls the Sae Fora database backup from the VPS into an encrypted Restic
# repository on the backup machine, applies the retention policy and verifies the
# repository. saefora-backup-pull.timer runs it daily; it opens only an
# outgoing SSH connection to the restricted account, whose forced command
# (vps-export-backup.sh) writes the dump to the connection.
#
# Stages, stopping at the first failure:
#   snapshot      restic backup --stdin-from-command over SSH. Restic keeps the
#                 snapshot only when the SSH command succeeds, so a broken
#                 transfer never becomes a partial backup (needs restic 0.17+).
#   retention     restic forget --prune keeping 7 daily, 5 weekly, 12 monthly.
#   verification  restic check.
# A failure sends one Telegram alert naming the stage: ssh-export when the
# transfer failed, snapshot when Restic could not store it, then retention,
# verification or configuration.
#
# Environment (from /etc/saefora/backup.env and /etc/saefora/telegram.env):
#   RESTIC_REPOSITORY, RESTIC_PASSWORD_FILE  Restic repository and password
#                                file; read by restic itself, never printed.
#   SAEFORA_BACKUP_SSH_TARGET    user@host of the restricted VPS account.
#   SAEFORA_BACKUP_SSH_KEY       private key dedicated to that account.
#   SAEFORA_BACKUP_SSH_PORT      VPS SSH port, 1-65535 (default: 22).
#   TELEGRAM_BOT_TOKEN, TELEGRAM_CHAT_ID, SAEFORA_ALERT_HOST  as for
#                                deploy/systemd/notify-failure.sh.
# The VPS host key must already be in known_hosts: an unknown key fails.
# The connection accepts only the hybrid post-quantum key exchanges
# mlkem768x25519-sha256 and sntrup761x25519-sha512, so an endpoint that offers
# neither fails at the ssh-export stage instead of falling back to classical
# key exchange; ciphers and MACs are limited to the same AEAD and
# encrypt-then-MAC set the VPS sshd requires.
#
# Exit status: 0 backed up and verified, 1 stage failed, 2 configuration error.
set -eu

say() {
	printf 'pull-backup: %s\n' "$1" >&2
}

# alert <stage> sends the failure to Telegram. The token reaches curl only on
# stdin, and every interpolated value is restricted to quote- and
# backslash-free characters, so the curl config needs no escaping.
alert() {
	if [ -z "${TELEGRAM_BOT_TOKEN:-}" ] || [ -z "${TELEGRAM_CHAT_ID:-}" ]; then
		say 'TELEGRAM_BOT_TOKEN or TELEGRAM_CHAT_ID is not set; alert not sent'
		return
	fi
	case "$TELEGRAM_BOT_TOKEN" in *[!A-Za-z0-9:_-]*)
		say 'TELEGRAM_BOT_TOKEN contains unsupported characters; alert not sent'
		return
		;;
	esac
	case "${TELEGRAM_CHAT_ID#-}" in '' | *[!0-9]*)
		say 'TELEGRAM_CHAT_ID must be a numeric chat id; alert not sent'
		return
		;;
	esac
	host="${SAEFORA_ALERT_HOST:-$(uname -n)}"
	case "$host" in '' | -* | *[!A-Za-z0-9._-]*) host=unknown-host ;; esac
	curl --config - >/dev/null 2>&1 <<EOF || say 'Telegram alert delivery failed'
url = "https://api.telegram.org/bot$TELEGRAM_BOT_TOKEN/sendMessage"
fail
silent
max-time = 20
retry = 2
output = "/dev/null"
data-urlencode = "chat_id=$TELEGRAM_CHAT_ID"
data-urlencode = "text=Sae Fora backup failed\\nHost: $host\\nStage: $1"
EOF
}

# fail <status> <stage> <message>
fail() {
	say "$3"
	alert "$2"
	exit "$1"
}

check_config() {
	[ -n "${RESTIC_REPOSITORY:-}" ] || fail 2 configuration 'RESTIC_REPOSITORY is not set'
	[ -r "${RESTIC_PASSWORD_FILE:-}" ] || fail 2 configuration 'RESTIC_PASSWORD_FILE is not a readable file'
	[ -r "${SAEFORA_BACKUP_SSH_KEY:-}" ] || fail 2 configuration 'SAEFORA_BACKUP_SSH_KEY is not a readable file'
	case "${SAEFORA_BACKUP_SSH_TARGET:-}" in
	'' | -* | *[!A-Za-z0-9@._-]*) fail 2 configuration 'SAEFORA_BACKUP_SSH_TARGET must be user@host' ;;
	esac
	case "${SAEFORA_BACKUP_SSH_PORT:=22}" in
	0* | *[!0-9]* | ??????*) fail 2 configuration 'SAEFORA_BACKUP_SSH_PORT must be a port number from 1 to 65535' ;;
	esac
	[ "$SAEFORA_BACKUP_SSH_PORT" -le 65535 ] ||
		fail 2 configuration 'SAEFORA_BACKUP_SSH_PORT must be a port number from 1 to 65535'
}

pqc_kex='mlkem768x25519-sha256,sntrup761x25519-sha512@openssh.com'
pqc_ciphers='chacha20-poly1305@openssh.com,aes256-gcm@openssh.com'
pqc_macs='hmac-sha2-512-etm@openssh.com,hmac-sha2-256-etm@openssh.com'

check_config
state="$(mktemp -d)"
trap 'rm -rf "$state"' EXIT

# The wrapper records the SSH exit status, so a failed snapshot can be told
# apart from a failed transfer.
if ! SAEFORA_SSH_STATUS="$state/ssh" restic backup --tag saefora --host saefora-vps \
	--stdin-filename saefora.dump --stdin-from-command -- \
	sh -c '"$@"; status=$?; echo "$status" >"$SAEFORA_SSH_STATUS"; exit "$status"' ssh-export \
	ssh -T -o BatchMode=yes -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes \
	-o KexAlgorithms="$pqc_kex" -o Ciphers="$pqc_ciphers" -o MACs="$pqc_macs" -p "$SAEFORA_BACKUP_SSH_PORT" -i "$SAEFORA_BACKUP_SSH_KEY" -- "$SAEFORA_BACKUP_SSH_TARGET"; then
	ssh_status="$(cat "$state/ssh" 2>/dev/null || echo 0)"
	[ "$ssh_status" -eq 0 ] || fail 1 ssh-export "SSH export from the VPS failed (ssh exit $ssh_status); no snapshot was kept"
	fail 1 snapshot 'Restic could not store the snapshot'
fi
restic forget --tag saefora --prune --keep-daily 7 --keep-weekly 5 --keep-monthly 12 ||
	fail 1 retention 'restic forget --prune failed'
restic check || fail 1 verification 'restic check failed'
say 'snapshot stored, retention applied and repository verified'
