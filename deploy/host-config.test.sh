#!/bin/sh
# Contract test for the host configuration under deploy/: the VPS systemd
# units and timers, the nftables edge policy, the sshd, sysctl, unattended
# upgrade and sudoers hardening, the environment templates and the backup
# account and the backup machine's pull.
#
# The structural checks are portable and run in `make test`. Linux validators
# need Debian 13's openssh-server, sudo, apt, nftables, util-linux and systemd,
# and root, so they run only when asked:
#   SAEFORA_HOST_VERIFY=1 deploy/host-config.test.sh
# runs `systemd-analyze verify` on the units, `nft -c -f` on the ruleset and
# loads it twice into a throwaway network namespace, checks the effective sshd
# settings per account with `sshd -T` on top of the system's own sshd_config,
# `visudo -cf` on the sudoers rule, `apt-config` on the upgrade policy and that
# every sysctl key exists in the running kernel. Nothing is installed or loaded
# into the host's own firewall, sshd or kernel. SAEFORA_HOST_VERIFY_UNITS=0 skips
# only the unit check, whose commands come from a release, on a host that has
# none yet; provision-vps.sh sets it before the first deployment.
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

# The nightly regeneration holds no secrets, reaches only loopback, is bounded
# and, because V8 compiles at run time, cannot deny writable-executable memory.
regenerate="$units/saefora-web-regenerate.service"
for line in 'Type=oneshot' 'User=saefora-web' 'ExecStart=/opt/saefora/current/deploy/scripts/regenerate.sh' \
	'CacheDirectory=saefora-web' 'ReadWritePaths=/var/lib/saefora-web' 'IPAddressDeny=any' 'IPAddressAllow=localhost' \
	'OnSuccess=saefora-indexnow.service' \
	'MemoryMax=2G' 'MemorySwapMax=0' 'CPUQuota=100%' 'TimeoutStartSec=5min' 'UMask=0022'; do
	has "$regenerate" "$line"
done
lacks "$regenerate" '^EnvironmentFile=\|saefora\.env\|telegram\.env' 'the generator must not load secrets'
lacks "$regenerate" '^MemoryDenyWriteExecute=yes\|^\[Install\]' 'it must run V8 and start only from its timer'
for line in 'OnCalendar=*-*-* 03:00:00 UTC' 'Persistent=true' 'WantedBy=timers.target'; do
	has "$units/saefora-web-regenerate.timer" "$line"
done

# The IndexNow notifier runs after regeneration with outbound network, its own
# state directory and no application secrets.
indexnow="$units/saefora-indexnow.service"
for line in 'Type=oneshot' 'User=saefora-web' 'ExecStart=/opt/saefora/current/deploy/scripts/notify-indexnow.sh' \
	'ConditionPathExists=/opt/saefora/current/deploy/scripts/notify-indexnow.sh' \
	'StateDirectory=saefora-indexnow' 'MemoryMax=256M' 'MemorySwapMax=0' 'CPUQuota=50%' 'TimeoutStartSec=1min' 'UMask=0022'; do
	has "$indexnow" "$line"
done
lacks "$indexnow" '^EnvironmentFile=\|saefora\.env\|telegram\.env' 'the IndexNow notifier must not load secrets'
lacks "$indexnow" '^MemoryDenyWriteExecute=yes\|^\[Install\]\|^IPAddressDeny=any' 'it must run V8, reach IndexNow and start only from OnSuccess'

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

# The VPS backup account forces the root-owned installed export command, the
# same one sshd's ForceCommand names, never a file of an uploaded release.
backup="$deploy/backup"
keys="$backup/authorized_keys.example"
grep -q '^command="/usr/local/sbin/saefora-vps-export-backup",' "$keys" ||
	fail 'authorized_keys does not force the installed export command'
for option in no-port-forwarding no-agent-forwarding no-X11-forwarding no-pty no-user-rc; do
	grep -v '^#' "$keys" | grep -q ",$option[, ]" || fail "authorized_keys lacks $option"
done

# The backup machine's pull runs only from its timer, as the backup account, without
# application secrets.
unit="$backup/saefora-backup-pull.service"
timer="$backup/saefora-backup-pull.timer"
for line in 'Type=oneshot' 'User=saefora_backup' 'EnvironmentFile=/etc/saefora/backup.env' \
	'EnvironmentFile=/etc/saefora/telegram.env' 'ExecStart=/usr/local/lib/saefora/pull-backup.sh' \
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
grep -q 'tcp dport \$ssh_port ct state new jump ssh_new' "$ruleset" || fail 'new SSH connections bypass the SSH limit'
lacks "$ruleset" 'tcp dport \$ssh_port accept' 'SSH must be accepted only through its rate limit'
for family in v4 v6; do
	grep -q "set ssh_rate_$family {" "$ruleset" || fail "no ssh_rate_$family set"
done
grep -q 'update @ssh_rate_v4 { ip saddr limit rate over .* } drop' "$ruleset" || fail 'no per-address IPv4 SSH limit'
grep -q 'update @ssh_rate_v6 { ip6 saddr limit rate over .* } drop' "$ruleset" || fail 'no per-address IPv6 SSH limit'
lacks "$ruleset" '[[:space:]]log\([[:space:]]\|$\)' 'rules must not log client traffic'

# sshd accepts only ed25519 public keys of the named accounts over hybrid post-quantum
# key exchange; only the deploy account may forward, and only to the API loopback.
sshd_conf="$deploy/sshd/10-saefora-hardening.conf"
pqc_kex='mlkem768x25519-sha256,sntrup761x25519-sha512@openssh.com'
pqc_ciphers='chacha20-poly1305@openssh.com,aes256-gcm@openssh.com'
pqc_macs='hmac-sha2-512-etm@openssh.com,hmac-sha2-256-etm@openssh.com'
if [ -f "$sshd_conf" ]; then
	for line in 'Port 22' 'HostKey /etc/ssh/ssh_host_ed25519_key' "KexAlgorithms $pqc_kex" \
		"Ciphers $pqc_ciphers" "MACs $pqc_macs" 'HostKeyAlgorithms ssh-ed25519' \
		'PubkeyAcceptedAlgorithms ssh-ed25519' 'PermitRootLogin no' 'PasswordAuthentication no' \
		'KbdInteractiveAuthentication no' 'PubkeyAuthentication yes' 'AuthenticationMethods publickey' \
		'PermitEmptyPasswords no' 'X11Forwarding no' 'AllowAgentForwarding no' 'AllowTcpForwarding no' \
		'AllowStreamLocalForwarding no' 'PermitTunnel no' 'MaxAuthTries 3' 'MaxStartups 10:30:60' \
		'LoginGraceTime 20s' 'ClientAliveInterval 300' 'ClientAliveCountMax 2' \
		'AllowUsers saefora_deploy saefora_backup' 'Match User saefora_deploy' \
		'	AllowTcpForwarding local' '	PermitOpen 127.0.0.1:8080' 'Match User saefora_backup' \
		'	ForceCommand /usr/local/sbin/saefora-vps-export-backup' '	AllowTcpForwarding no' \
		'	PermitTTY no'; do
		has "$sshd_conf" "$line"
	done
	lacks "$sshd_conf" '^[[:space:]]*\(Include\|PermitOpen any\)' 'sshd hardening must not include files or open any forwarding'
	# Global settings precede every Match block; a later global line would apply to the last Match only.
	if awk '/^Match / { inside = 1; next } inside && /^[^#[:space:]]/ { bad = 1 } END { exit !bad }' "$sshd_conf"; then
		fail '10-saefora-hardening.conf has a global setting after a Match block'
	fi
else
	fail 'missing 10-saefora-hardening.conf'
fi

# The kernel drops redirects and source routing and restricts kernel pointers, logs,
# links and core dumps.
sysctl_conf="$deploy/sysctl/90-saefora-hardening.conf"
sysctl_keys='net.ipv4.tcp_syncookies=1 net.ipv4.conf.all.rp_filter=1 net.ipv4.conf.default.rp_filter=1
net.ipv4.conf.all.accept_redirects=0 net.ipv4.conf.default.accept_redirects=0
net.ipv4.conf.all.secure_redirects=0 net.ipv4.conf.default.secure_redirects=0
net.ipv4.conf.all.send_redirects=0 net.ipv4.conf.default.send_redirects=0
net.ipv4.conf.all.accept_source_route=0 net.ipv4.conf.default.accept_source_route=0
net.ipv6.conf.all.accept_redirects=0 net.ipv6.conf.default.accept_redirects=0
net.ipv6.conf.all.accept_source_route=0 net.ipv6.conf.default.accept_source_route=0
kernel.kptr_restrict=2 kernel.dmesg_restrict=1 fs.protected_hardlinks=1 fs.protected_symlinks=1
fs.protected_fifos=2 fs.protected_regular=2 fs.suid_dumpable=0'
if [ -f "$sysctl_conf" ]; then
	for pair in $sysctl_keys; do
		has "$sysctl_conf" "${pair%%=*} = ${pair#*=}"
	done
else
	fail 'missing 90-saefora-hardening.conf'
fi

# Debian 13 security and PGDG updates install daily, without unattended reboots.
apt_conf="$deploy/apt/50unattended-upgrades-saefora"
if [ -f "$apt_conf" ]; then
	for line in 'APT::Periodic::Update-Package-Lists "1";' 'APT::Periodic::Unattended-Upgrade "1";' \
		'	"origin=Debian,codename=${distro_codename}-security,label=Debian-Security";' \
		'	"origin=apt.postgresql.org,codename=${distro_codename}-pgdg";' \
		'Unattended-Upgrade::Automatic-Reboot "false";'; do
		has "$apt_conf" "$line"
	done
else
	fail 'missing 50unattended-upgrades-saefora'
fi

# The deploy account may run only the root-owned activation command as root.
sudoers="$deploy/sudoers/saefora-deploy"
if [ -f "$sudoers" ]; then
	rules="$(grep -v '^[[:space:]]*\(#\|$\)' "$sudoers")"
	[ "$rules" = 'saefora_deploy ALL=(root) NOPASSWD: /usr/local/sbin/saefora-activate' ] ||
		fail 'sudoers/saefora-deploy must grant exactly saefora-activate'
	lacks "$sudoers" 'rsync\|rollback\|\*\|ALL$\|:[[:space:]]*ALL' 'sudoers must not grant rsync, rollback, wildcards or ALL'
else
	fail 'missing sudoers/saefora-deploy'
fi

# sshd_effective <user> <expected lowercase line>...: `sshd -T` output for a connection of
# <user>, with the hardening included before the system's own sshd_config as Debian does.
sshd_effective() {
	user="$1"
	shift
	settings="$(sshd -T -f "$verify_dir/sshd_config" -C "user=$user,host=client.invalid,addr=192.0.2.1,laddr=192.0.2.2,lport=22")" ||
		{ fail "sshd -T for $user"; return; }
	for line in "$@"; do
		printf '%s\n' "$settings" | grep -F -x -q -- "$line" || fail "sshd for $user lacks '$line'"
	done
}

verify_linux_hardening() {
	verify_dir="$(mktemp -d)"
	printf 'Include %s\nInclude /etc/ssh/sshd_config\n' "$sshd_conf" >"$verify_dir/sshd_config"
	sshd -t -f "$verify_dir/sshd_config" || fail 'sshd -t'
	sshd_effective saefora_deploy 'allowtcpforwarding local' 'permitopen 127.0.0.1:8080' \
		'x11forwarding no' 'passwordauthentication no' "kexalgorithms $pqc_kex" "ciphers $pqc_ciphers" "macs $pqc_macs"
	sshd_effective saefora_backup 'allowtcpforwarding no' 'permittty no' \
		'forcecommand /usr/local/sbin/saefora-vps-export-backup'
	sshd_effective nobody 'allowtcpforwarding no' 'permitopen any' 'permittty yes' 'permitrootlogin no'
	rm -rf "$verify_dir"

	visudo -cf "$sudoers" >/dev/null || fail 'visudo -cf'
	apt-config -c "$apt_conf" dump | grep -F -x -q 'Unattended-Upgrade::Automatic-Reboot "false";' ||
		fail 'apt-config does not read the upgrade policy'
	for pair in $sysctl_keys; do
		[ -e "/proc/sys/$(printf '%s' "${pair%%=*}" | tr . /)" ] || fail "kernel lacks sysctl ${pair%%=*}"
	done
	# Two loads into a private network namespace leave exactly one edge table.
	tables="$(unshare --net sh -c 'nft -f "$1" && nft -f "$1" && nft list tables' sh "$ruleset")" ||
		fail 'nft -f reload'
	[ "$tables" = 'table inet saefora_edge' ] || fail "nft reload is not idempotent: $tables"
}

if [ "${SAEFORA_HOST_VERIFY:-}" = 1 ]; then
	if [ "${SAEFORA_HOST_VERIFY_UNITS:-1}" = 1 ]; then
		systemd-analyze verify "$units"/*.service "$units"/*.timer || fail 'systemd-analyze verify'
	else
		printf 'host-config: units not verified: their commands arrive with the first release\n' >&2
	fi
	nft -c -f "$ruleset" || fail 'nft -c'
	verify_linux_hardening
fi

if [ "$failures" -ne 0 ]; then
	printf '%s host configuration check(s) failed\n' "$failures" >&2
	exit 1
fi
printf 'host-config: all checks passed\n'
