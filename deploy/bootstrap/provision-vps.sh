#!/bin/sh
# Provisions and hardens a fresh Debian 13 (trixie) VPS for Sae Fora, run as
# root on the VPS from an uploaded copy of deploy/:
#   provision-vps.sh --admin <user> --deploy-key <file> [--backup-key <file>]
#
# --admin names the existing administrator who keeps SSH access; it must
# already hold an ed25519 key in its authorized_keys. --deploy-key and
# --backup-key are files with the single ed25519 public key of the deploy
# account and of the backup machine. Every precondition, including that
# anti-lockout check, passes before anything changes.
#
# It installs Debian's base tools and PostgreSQL 18 + PostGIS 3.7 from PGDG,
# sets the clock to UTC with systemd-timesyncd, and installs from deploy/ the
# sysctl and automatic-update policies, the accounts and /opt/saefora layout,
# the database roles, database and PostGIS extension, pinned Node.js 24.19.0
# under /opt/saefora/node, the environment files and IndexNow key file under
# /etc/saefora/indexnow/<key>.txt, the root-owned host commands, the systemd
# units (services enabled, not started; timers wait for the first release), the
# nftables edge, the SSH keys, the sudoers rule and, last, the sshd hardening. sysctl precedes sudoers,
# because the activation relies on fs.protected_hardlinks; the keys precede
# sshd, and each of nftables, sudoers and sshd is installed only after
# `nft -c`, `visudo -cf` and `sshd -t` accept it. It ends with
# `SAEFORA_HOST_VERIFY=1 host-config.test.sh`, which checks the units only once
# a release is live, so the run after the first deployment verifies them too.
#
# Every step converges, so a second run changes nothing. An existing
# /etc/saefora/saefora.env is never rewritten: its database password becomes
# the role's. A new one gets a generated password and route publication key,
# which are never printed or passed on a command line; psql reads the password
# on its standard input. SAEFORA_PROVISION_PREFIX moves every host path under
# another root, for the local test harness only.
#
# Exit status: 0 provisioned, 1 a step failed, 2 usage or precondition error.
set -eu

program=provision-vps
deploy="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
p="${SAEFORA_PROVISION_PREFIX:-}"
usage='usage: provision-vps.sh --admin <user> --deploy-key <file> [--backup-key <file>]'
node_version=24.19.0
node_sha256_x64=14b342e71204f811bde6153be8e04b62aef63c236fef92b55f9c83154b409647
node_sha256_arm64=01443c1e1a29e531ccad5a46fefa6df490d2189c49f7955904aecdbb0fe86fdc

say() {
	printf '%s: %s\n' "$program" "$1" >&2
}

die() {
	say "$2"
	exit "$1"
}

admin=''
deploy_key=''
backup_key=''
while [ "$#" -gt 0 ]; do
	[ "$#" -ge 2 ] || die 2 "$usage"
	case "$1" in
	--admin) admin="$2" ;;
	--deploy-key) deploy_key="$2" ;;
	--backup-key) backup_key="$2" ;;
	*) die 2 "$usage" ;;
	esac
	shift 2
done
[ -n "$admin" ] && [ -n "$deploy_key" ] || die 2 "$usage"

abs() {
	case "$1" in
	'' | /*) printf '%s' "$1" ;;
	*) printf '%s/%s' "${PWD%/}" "$1" ;;
	esac
}
deploy_key="$(abs "$deploy_key")"
backup_key="$(abs "$backup_key")"
cd /

# ed25519_keys <file>: how many ed25519 keys sshd would accept from <file>,
# and nothing if it holds another kind of key.
ed25519_keys() {
	fingerprints="$(ssh-keygen -l -f "$1" 2>/dev/null)" || return 0
	total="$(printf '%s\n' "$fingerprints" | grep -c .)" || return 0
	ed25519="$(printf '%s\n' "$fingerprints" | grep -c '(ED25519)$')" || true
	[ "$total" = "$ed25519" ] && printf '%s' "$ed25519"
}

# preflight refuses anything that would fail midway or lock the operator out.
preflight() {
	[ "$(id -u)" = 0 ] || die 2 'run as root'
	codename="$(sed -n 's/^VERSION_CODENAME=//p' "$p/etc/os-release" 2>/dev/null)"
	grep -q '^ID=debian$' "$p/etc/os-release" 2>/dev/null && [ "$codename" = trixie ] ||
		die 2 'this host is not Debian 13 (trixie)'
	case "$(uname -m)" in
	x86_64) arch=x64; sha256="$node_sha256_x64" ;;
	aarch64 | arm64) arch=arm64; sha256="$node_sha256_arm64" ;;
	*) die 2 'unsupported CPU architecture for Node.js' ;;
	esac
	command -v ssh-keygen >/dev/null || die 2 'ssh-keygen is missing; this host has no OpenSSH to harden'
	case "$admin" in
	root | '' | [!a-z_]* | *[!a-z0-9_-]*) die 2 "--admin must name a non-root login account" ;;
	esac
	getent passwd "$admin" >/dev/null || die 2 "account $admin does not exist"
	admin_home="$(getent passwd "$admin" | cut -d: -f6)"
	[ "$(ed25519_keys "$p$admin_home/.ssh/authorized_keys")" -ge 1 ] 2>/dev/null ||
		die 2 "$admin has no ed25519 key in authorized_keys; it would be locked out"
	for key in "$deploy_key" ${backup_key:+"$backup_key"}; do
		[ "$(ed25519_keys "$key")" = 1 ] || die 2 "$key must hold exactly one ed25519 public key"
	done
}

apt_install() {
	DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends "$@" >/dev/null ||
		die 1 "cannot install $*"
}

install_packages() {
	DEBIAN_FRONTEND=noninteractive apt-get update >/dev/null || die 1 'apt-get update failed'
	apt_install ca-certificates curl rsync sudo nftables openssh-server unattended-upgrades \
		systemd-timesyncd util-linux xz-utils postgresql-common
	if [ ! -e "$p/etc/apt/sources.list.d/pgdg.sources" ] && [ ! -e "$p/etc/apt/sources.list.d/pgdg.list" ]; then
		"$p/usr/share/postgresql-common/pgdg/apt.postgresql.org.sh" -y >/dev/null || die 1 'cannot add PGDG'
	fi
	apt_install postgresql-18 postgresql-18-postgis-3
}

configure_system() {
	ln -sf /usr/share/zoneinfo/Etc/UTC "$p/etc/localtime"
	printf 'Etc/UTC\n' >"$p/etc/timezone"
	systemctl enable --now systemd-timesyncd.service || die 1 'cannot enable systemd-timesyncd'
	install -o root -g root -m 0644 "$deploy/sysctl/90-saefora-hardening.conf" "$p/etc/sysctl.d/90-saefora-hardening.conf"
	sysctl --system >/dev/null || die 1 'sysctl rejects the hardening'
	install -o root -g root -m 0644 "$deploy/apt/50unattended-upgrades-saefora" \
		"$p/etc/apt/apt.conf.d/50unattended-upgrades-saefora"
}

# account <user> <useradd options...>
account() {
	user="$1"
	shift
	id -u "$user" >/dev/null 2>&1 || useradd "$@" "$user" || die 1 "cannot create account $user"
}

create_layout() {
	account saefora --system --home-dir /nonexistent --shell /usr/sbin/nologin
	account saefora-caddy --system --home-dir /nonexistent --shell /usr/sbin/nologin
	account saefora-web --system --home-dir /nonexistent --shell /usr/sbin/nologin
	account saefora_backup --system --create-home --home-dir /home/saefora_backup --shell /bin/sh
	account saefora_deploy --create-home --home-dir /home/saefora_deploy --shell /bin/sh
	install -d -o root -g root -m 0755 "$p/opt/saefora" "$p/etc/saefora" "$p/etc/saefora/indexnow" \
		"$p/usr/local/lib/saefora" "$p/usr/local/sbin" "$p/var/lib/saefora-web"
	install -d -o root -g saefora_deploy -m 1775 "$p/opt/saefora/releases"
}

install_node() {
	node_dir="$p/opt/saefora/node"
	if [ -x "$node_dir/bin/node" ] && [ "$("$node_dir/bin/node" -v 2>/dev/null || true)" = "v$node_version" ]; then
		return 0
	fi
	archive="node-v$node_version-linux-$arch.tar.xz"
	curl -fsSL --proto =https --tlsv1.2 "https://nodejs.org/dist/v$node_version/$archive" -o "$stage/$archive" || die 1 "cannot download $archive"
	printf '%s  %s\n' "$sha256" "$stage/$archive" | sha256sum -c - >/dev/null || die 1 "checksum mismatch for $archive"
	mkdir -p "$stage/node" && tar -xJf "$stage/$archive" -C "$stage/node" || die 1 "cannot extract $archive"
	extracted="$stage/node/node-v$node_version-linux-$arch"
	chown -R root:root "$extracted" && chmod -R a+rX,go-w "$extracted" || die 1 'cannot set Node.js permissions'
	rm -rf "$node_dir.new" && mv "$extracted" "$node_dir.new" && rm -rf "$node_dir" && mv "$node_dir.new" "$node_dir" || die 1 'cannot install Node.js'
}

write_indexnow_key() {
	key_dir="$p/etc/saefora/indexnow"
	count=0
	for f in "$key_dir"/*.txt; do
		[ -e "$f" ] || continue
		count=$((count + 1))
	done
	[ "$count" -le 1 ] || die 1 "expected at most one IndexNow key file in $key_dir"
	[ "$count" -eq 0 ] || return 0
	key="$(LC_ALL=C tr -dc 'a-f0-9' </dev/urandom | head -c 32)"
	printf '%s\n' "$key" >"$stage/$key.txt"
	install -o root -g root -m 0644 "$stage/$key.txt" "$key_dir/$key.txt"
}

# write_environment creates saefora.env with fresh secrets and telegram.env
# from their templates, keeping either file when it exists.
write_environment() {
	env_file="$p/etc/saefora/saefora.env"
	if [ ! -e "$env_file" ]; then
		new_password="$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 40)"
		token_key="$(head -c 32 /dev/urandom | base64)"
		sed -e "s|replace-with-the-database-password|$new_password|" \
			-e "s|^ROUTE_PUBLICATION_TOKEN_KEY=\$|ROUTE_PUBLICATION_TOKEN_KEY=$token_key|" \
			"$deploy/env/production.env.example" >"$stage/saefora.env"
		install -o root -g saefora -m 0640 "$stage/saefora.env" "$env_file"
		say "created $env_file; set METEOSIX_API_KEY there before the first deployment"
	fi
	[ -e "$p/etc/saefora/telegram.env" ] ||
		install -o root -g root -m 0600 "$deploy/env/telegram.env.example" "$p/etc/saefora/telegram.env"
	password="$(sed -n 's|^DATABASE_URL=postgres://saefora:\([^@]*\)@.*|\1|p' "$env_file" | tail -n 1)"
	case "$password" in
	'' | replace-with-the-database-password | *[!A-Za-z0-9._~-]*)
		die 1 "DATABASE_URL in $env_file needs a plain saefora password" ;;
	esac
}

provision_database() {
	systemctl enable --now postgresql.service || die 1 'cannot start PostgreSQL'
	attempt=0
	until runuser -u postgres -- pg_isready -q; do
		attempt=$((attempt + 1))
		[ "$attempt" -lt 30 ] || die 1 'PostgreSQL is not ready'
		sleep 1
	done
	runuser -u postgres -- psql -X -q -v ON_ERROR_STOP=1 -d postgres <<EOF || die 1 'cannot provision the database'
SET client_min_messages = warning;
\\set saefora_password '$password'
SELECT 'CREATE ROLE saefora' WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'saefora')\\gexec
ALTER ROLE saefora WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD :'saefora_password';
SELECT 'CREATE ROLE saefora_backup LOGIN' WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'saefora_backup')\\gexec
SELECT 'CREATE DATABASE saefora OWNER saefora' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'saefora')\\gexec
GRANT CONNECT ON DATABASE saefora TO saefora_backup;
GRANT pg_read_all_data TO saefora_backup;
\\connect saefora
SET client_min_messages = warning;
CREATE EXTENSION IF NOT EXISTS postgis;
EOF
}

install_host_commands() {
	install -o root -g root -m 0644 "$deploy/scripts/host-release.sh" "$p/usr/local/lib/saefora/host-release.sh"
	install -o root -g root -m 0755 "$deploy/scripts/activate.sh" "$p/usr/local/sbin/saefora-activate"
	install -o root -g root -m 0755 "$deploy/scripts/rollback.sh" "$p/usr/local/sbin/saefora-rollback"
	install -o root -g root -m 0755 "$deploy/backup/vps-export-backup.sh" "$p/usr/local/sbin/saefora-vps-export-backup"
	for unit in "$deploy"/systemd/*.service "$deploy"/systemd/*.timer; do
		install -o root -g root -m 0644 "$unit" "$p/etc/systemd/system/${unit##*/}"
	done
	systemctl daemon-reload || die 1 'systemctl daemon-reload failed'
	systemctl enable saefora-api.service saefora-caddy.service || die 1 'cannot enable the services'
}

install_firewall() {
	nft -c -f "$deploy/nftables/saefora.nft" || die 1 'nft rejects the edge ruleset'
	install -o root -g root -m 0644 "$deploy/nftables/saefora.nft" "$p/etc/saefora/saefora.nft"
	nft -f "$p/etc/saefora/saefora.nft" || die 1 'cannot load the edge ruleset'
	include='include "/etc/saefora/saefora.nft"'
	grep -F -x -q "$include" "$p/etc/nftables.conf" || printf '%s\n' "$include" >>"$p/etc/nftables.conf"
	nft -c -f "$p/etc/nftables.conf" || die 1 'nft rejects /etc/nftables.conf, which loads at boot'
	systemctl enable nftables.service || die 1 'cannot enable nftables'
}

# authorize <home> <options-prefix> <key file>: the key as the account's only
# one, in a root-owned file the account cannot change.
authorize() {
	line="$(grep -v '^[[:space:]]*\(#\|$\)' "$3" | head -n 1)"
	printf '%s\n' "${2:+$2 }$line" >"$stage/authorized_keys"
	install -d -o root -g root -m 0755 "$p$1/.ssh"
	install -o root -g root -m 0644 "$stage/authorized_keys" "$p$1/.ssh/authorized_keys"
}

install_access() {
	authorize /home/saefora_deploy '' "$deploy_key"
	if [ -n "$backup_key" ]; then
		authorize /home/saefora_backup "$(grep -v '^#' "$deploy/backup/authorized_keys.example" | cut -d' ' -f1)" "$backup_key"
	fi
	visudo -cf "$deploy/sudoers/saefora-deploy" >/dev/null || die 1 'visudo rejects sudoers/saefora-deploy'
	install -o root -g root -m 0440 "$deploy/sudoers/saefora-deploy" "$p/etc/sudoers.d/saefora-deploy"

	printf '# Keeps the bootstrap administrator in AllowUsers.\nAllowUsers %s\n' "$admin" >"$stage/05-saefora-admin.conf"
	cp "$deploy/sshd/10-saefora-hardening.conf" "$stage/10-saefora-hardening.conf"
	printf 'Include %s\nInclude %s\nInclude %s\n' "$stage/05-saefora-admin.conf" "$stage/10-saefora-hardening.conf" \
		"$p/etc/ssh/sshd_config" >"$stage/sshd_config"
	ssh-keygen -A >/dev/null || die 1 'cannot create the SSH host keys'
	sshd -t -f "$stage/sshd_config" || die 1 'sshd rejects the hardening; nothing installed'
	for conf in 05-saefora-admin.conf 10-saefora-hardening.conf; do
		install -o root -g root -m 0644 "$stage/$conf" "$p/etc/ssh/sshd_config.d/$conf"
	done
	systemctl reload ssh.service || die 1 'cannot reload sshd'
}

preflight
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
install_packages
configure_system
create_layout
install_node
write_environment
write_indexnow_key
provision_database
install_host_commands
install_firewall
install_access
units_ready=1
if [ ! -x "$p/opt/saefora/current/deploy/scripts/regenerate.sh" ] || \
	[ ! -x "$p/opt/saefora/current/deploy/scripts/notify-indexnow.sh" ]; then
	units_ready=0
	say 'live release lacks unit commands: run provision-vps.sh again after deploying to verify the units'
fi
SAEFORA_HOST_VERIFY=1 SAEFORA_HOST_VERIFY_UNITS="$units_ready" sh "$deploy/host-config.test.sh" ||
	die 1 'host verification failed'
say "provisioned; keep this session open and check a new SSH login as $admin before closing it"
