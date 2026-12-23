#!/bin/sh
# Behavioural test for deploy/bootstrap/provision-vps.sh. The script runs as
# on a fresh Debian 13 VPS, but against a throwaway filesystem root
# (SAEFORA_PROVISION_PREFIX) and with deterministic doubles for every system
# command: apt, the accounts, install, PostgreSQL, systemd, nftables, sshd,
# sudo and ssh-keygen. Every double appends "<name> <args>" to $WORK/calls and
# psql keeps its standard input in $WORK/sql, so a test sees what ran, in what
# order and where a secret went. The final host verification is a stub that
# records its call; the real one runs in the Debian 13 container rehearsal of
# docs/how-to/run-tests.md. Run it with another shell through TEST_SHELL=dash.
set -eu

here="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# A copy of deploy/ whose host verification only records that it ran.
deploy="$work/deploy"
cp -R "$here/.." "$deploy"
printf '#!/bin/sh\necho "host-config SAEFORA_HOST_VERIFY=${SAEFORA_HOST_VERIFY:-} UNITS=${SAEFORA_HOST_VERIFY_UNITS:-}" >>"$WORK/calls"\n' \
	>"$deploy/host-config.test.sh"
script="$deploy/bootstrap/provision-vps.sh"

bin="$work/bin"
mkdir -p "$bin"
cat >"$bin/double" <<'EOF'
#!/bin/sh
name="$(basename "$0")"
printf '%s %s\n' "$name" "$*" >>"$WORK/calls"
case "$name" in
id)
	[ "$#" -gt 1 ] || { echo "${FAKE_UID:-0}"; exit 0; }
	grep -F -x -q -- "$2" "$WORK/users"
	;;
getent)
	grep -F -x -q -- "$2" "$WORK/users" || exit 2
	echo "$2:x:1000:1000::/home/$2:/bin/sh"
	;;
useradd)
	for user; do :; done
	echo "$user" >>"$WORK/users"
	;;
install)
	directory=''
	while [ "$#" -gt 0 ]; do
		case "$1" in
		-d) directory=1 ;;
		-o | -g | -m) shift ;;
		*) break ;;
		esac
		shift
	done
	if [ -n "$directory" ]; then mkdir -p "$@"; else cp "$1" "$2"; fi
	;;
runuser)
	while [ "$1" != -- ]; do shift; done
	shift
	exec "$@"
	;;
psql) cat >>"$WORK/sql" ;;
sshd) [ -z "${SSHD_FAIL:-}" ] ;;
visudo) [ -z "${VISUDO_FAIL:-}" ] ;;
ssh-keygen)
	[ "$1" = -l ] || exit 0
	grep -q 'ssh-' "$3" 2>/dev/null || { echo "$3 is not a public key file." >&2; exit 1; }
	sed -n -e 's/.*ssh-ed25519 .*/256 SHA256:test key (ED25519)/p' -e 's/.*ssh-rsa .*/3072 SHA256:test key (RSA)/p' "$3"
	;;
apt.postgresql.org.sh) printf 'Types: deb\n' >"$PREFIX/etc/apt/sources.list.d/pgdg.sources" ;;
esac
EOF
chmod +x "$bin/double"
for tool in id getent useradd install runuser psql pg_isready sshd visudo ssh-keygen apt-get systemctl \
	nft sysctl; do
	ln -s "$bin/double" "$bin/$tool"
done

prefix="$work/root"
keys="$work/keys"
failures=0
deploy_key='ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDeployDeployDeployDeployDeployDeployDeploy saefora-deploy'
backup_key='ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBackupBackupBackupBackupBackupBackupBack saefora-backup-machine'

fail() {
	printf 'FAIL: %s\n' "$1" >&2
	failures=$((failures + 1))
}

# reset [codename]: a fresh Debian host with an administrator `admin` holding an
# ed25519 key, the key files of the deploy and backup machines, and nothing of
# Sae Fora yet.
reset() {
	rm -rf "$prefix" "$keys" "$work/calls" "$work/sql" "$work/users" "$work/out" "$work/err"
	mkdir -p "$prefix/etc/apt/sources.list.d" "$prefix/etc/apt/apt.conf.d" "$prefix/etc/sysctl.d" \
		"$prefix/etc/systemd/system" "$prefix/etc/sudoers.d" "$prefix/etc/ssh/sshd_config.d" "$prefix/home/admin/.ssh" \
		"$prefix/usr/share/postgresql-common/pgdg" "$keys"
	printf 'ID=debian\nVERSION_CODENAME=%s\n' "${1:-trixie}" >"$prefix/etc/os-release"
	printf 'Include /etc/ssh/sshd_config.d/*.conf\n' >"$prefix/etc/ssh/sshd_config"
	printf 'flush ruleset\n' >"$prefix/etc/nftables.conf"
	printf 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAdmin admin@laptop\n' >"$prefix/home/admin/.ssh/authorized_keys"
	ln -s "$bin/double" "$prefix/usr/share/postgresql-common/pgdg/apt.postgresql.org.sh"
	printf '%s\n' "$deploy_key" >"$keys/deploy.pub"
	printf '%s\n' "$backup_key" >"$keys/backup.pub"
	printf 'admin\npostgres\n' >"$work/users"
	: >"$work/calls"
	: >"$work/sql"
}

# run <expected-exit> <args...>: provision-vps.sh as root, with the doubles first.
run() {
	expected="$1"
	shift
	status=0
	env PATH="$bin:/usr/bin:/bin" WORK="$work" PREFIX="$prefix" SAEFORA_PROVISION_PREFIX="$prefix" \
		"${TEST_SHELL:-sh}" "$script" "$@" >"$work/out" 2>"$work/err" || status=$?
	[ "$status" -eq "$expected" ] || { fail "exit $status, want $expected for: $*"; sed 's/^/  /' "$work/err" >&2; }
}

provision() {
	run "$1" --admin admin --deploy-key "$keys/deploy.pub" --backup-key "$keys/backup.pub"
}

called() {
	grep -q -- "$1" "$work/calls" || fail "$2"
}

not_called() {
	if grep -q -- "$1" "$work/calls"; then fail "$2"; fi
}

# line_of <pattern>: the first line of the call log matching <pattern>, or 0.
line_of() {
	grep -n -- "$1" "$work/calls" | head -n 1 | cut -d: -f1 | grep . || echo 0
}

# before <first> <second> <message>: both ran and <first> ran earlier.
before() {
	first="$(line_of "$1")"
	second="$(line_of "$2")"
	[ "$first" -gt 0 ] && [ "$second" -gt "$first" ] || fail "$3"
}

# same_file <installed> <source>
same_file() {
	cmp -s "$prefix$1" "$deploy/$2" || fail "$1 is not a copy of deploy/$2"
}

env_value() {
	sed -n "s/^$1=//p" "$prefix/etc/saefora/saefora.env"
}

# Preconditions fail before anything changes.
reset bookworm
provision 2
grep -q 'Debian 13' "$work/err" || fail 'a non-trixie host is not refused as such'
not_called 'apt-get\|useradd\|install' 'a non-trixie host was changed'

reset
FAKE_UID=1000
export FAKE_UID
provision 2
unset FAKE_UID
not_called 'apt-get\|install' 'a non-root run changed the host'

reset
run 2 --admin admin
not_called 'apt-get\|install' 'a run without the deploy key changed the host'

# Anti-lockout: every key that must log in after hardening is a single ed25519
# key, and the administrator already holds one, before anything changes.
for case in missing rsa mixed two empty-admin rsa-admin root-admin unknown-admin; do
	reset
	admin=admin
	case "$case" in
	missing) rm "$keys/deploy.pub" ;;
	rsa) printf 'ssh-rsa AAAAB3NzaC1yc2E deploy\n' >"$keys/deploy.pub" ;;
	mixed) printf 'ssh-rsa AAAAB3NzaC1yc2E deploy\n%s\n' "$deploy_key" >"$keys/deploy.pub" ;;
	two) printf '%s\n%s\n' "$deploy_key" "$backup_key" >"$keys/deploy.pub" ;;
	empty-admin) : >"$prefix/home/admin/.ssh/authorized_keys" ;;
	rsa-admin) printf 'ssh-rsa AAAAB3NzaC1yc2E admin\n' >"$prefix/home/admin/.ssh/authorized_keys" ;;
	root-admin) admin=root ;;
	unknown-admin) admin=ghost ;;
	esac
	run 2 --admin "$admin" --deploy-key "$keys/deploy.pub"
	not_called 'apt-get\|useradd\|install\|systemctl' "lockout guard ($case) let the host change"
	[ "$case" != unknown-admin ] || grep -q 'account ghost does not exist' "$work/err" || fail 'an unknown administrator is not named'
done

# First pass on a fresh host.
reset
provision 0
called 'apt.postgresql.org.sh -y' 'PGDG is not configured'
called 'apt-get install .*postgresql-18 postgresql-18-postgis-3' 'PostgreSQL 18 and PostGIS 3.7 are not installed'
called 'systemctl enable --now systemd-timesyncd.service' 'time synchronisation is not enabled'
[ "$(readlink "$prefix/etc/localtime")" = /usr/share/zoneinfo/Etc/UTC ] || fail 'the host clock is not UTC'
for user in saefora saefora-caddy saefora-web saefora_backup saefora_deploy; do
	called "useradd .* $user\$" "account $user is not created"
done
called 'install -d -o root -g saefora_deploy -m 1775 .*/opt/saefora/releases$' 'releases is not root:saefora_deploy 1775'
called 'install -d -o root -g root -m 0755 .*/var/lib/saefora-web$' 'the web state root is not root-owned'
same_file /etc/sysctl.d/90-saefora-hardening.conf sysctl/90-saefora-hardening.conf
called 'sysctl --system' 'the kernel hardening is not applied'
same_file /etc/apt/apt.conf.d/50unattended-upgrades-saefora apt/50unattended-upgrades-saefora
same_file /usr/local/sbin/saefora-activate scripts/activate.sh
same_file /usr/local/sbin/saefora-rollback scripts/rollback.sh
same_file /usr/local/sbin/saefora-vps-export-backup backup/vps-export-backup.sh
same_file /usr/local/lib/saefora/host-release.sh scripts/host-release.sh
same_file /etc/sudoers.d/saefora-deploy sudoers/saefora-deploy
same_file /etc/ssh/sshd_config.d/10-saefora-hardening.conf sshd/10-saefora-hardening.conf
same_file /etc/saefora/saefora.nft nftables/saefora.nft
same_file /etc/systemd/system/saefora-api.service systemd/saefora-api.service
same_file /etc/systemd/system/saefora-forecast-sync.timer systemd/saefora-forecast-sync.timer
called 'install -o root -g root -m 0755 .*/scripts/activate.sh .*/usr/local/sbin/saefora-activate$' \
	'saefora-activate is not root-owned 0755'
called 'install -o root -g root -m 0440 .*/etc/sudoers.d/saefora-deploy$' 'sudoers is not root-owned 0440'
called 'install -o root -g saefora -m 0640 .*/etc/saefora/saefora.env$' 'saefora.env is not root:saefora 0640'
called 'install -o root -g root -m 0600 .*/etc/saefora/telegram.env$' 'telegram.env is not root-only'
called 'systemctl enable saefora-api.service saefora-caddy.service' 'the services are not enabled'
not_called 'systemctl .*\.timer' 'timers start before the first release'
[ "$(cat "$prefix/home/saefora_deploy/.ssh/authorized_keys")" = "$deploy_key" ] ||
	fail 'the deploy key is not the only authorized key of saefora_deploy'
grep -F -x -q "$(grep -v '^#' "$deploy/backup/authorized_keys.example" | cut -d' ' -f1) $backup_key" \
	"$prefix/home/saefora_backup/.ssh/authorized_keys" || fail 'the backup key is not bound to the forced export'
grep -F -x -q 'AllowUsers admin' "$prefix/etc/ssh/sshd_config.d/05-saefora-admin.conf" ||
	fail 'the administrator is not allowed by its own drop-in'
grep -F -x -q 'include "/etc/saefora/saefora.nft"' "$prefix/etc/nftables.conf" || fail 'nftables.conf lacks the edge'
before '90-saefora-hardening.conf' 'sudoers.d/saefora-deploy' 'sudoers is installed before fs.protected_hardlinks'
before 'visudo -cf' 'sudoers.d/saefora-deploy' 'sudoers is installed before visudo -cf'
before 'nft -c -f' 'nft -f ' 'the ruleset is loaded before nft -c'
called 'nft -c -f .*/etc/nftables.conf$' 'the boot ruleset is not checked'
before 'saefora_deploy/.ssh/authorized_keys' 'sshd_config.d/10-saefora-hardening.conf' \
	'sshd hardening is installed before the deploy key'
before 'sshd -t -f' 'sshd_config.d/10-saefora-hardening.conf' 'sshd hardening is installed before sshd -t'
before 'sshd_config.d/10-saefora-hardening.conf' 'systemctl reload ssh.service' 'sshd is not reloaded after hardening'
called 'host-config SAEFORA_HOST_VERIFY=1 UNITS=0' 'the host is not verified at the end, units aside before a release'
password="$(env_value DATABASE_URL | sed 's|^postgres://saefora:\([^@]*\)@.*|\1|')"
case "$password" in
replace-with-the-database-password | '' | *[!A-Za-z0-9]*) fail "generated password is not a fresh alphanumeric: $password" ;;
esac
[ "${#password}" -ge 32 ] || fail 'generated password is too short'
[ "$(env_value ROUTE_PUBLICATION_TOKEN_KEY | base64 -d | wc -c | tr -d ' ')" = 32 ] ||
	fail 'ROUTE_PUBLICATION_TOKEN_KEY is not 32 random bytes in base64'
if grep -F -q -- "$password" "$work/out" "$work/err" "$work/calls"; then fail 'the database password is exposed'; fi
grep -F -q "\\set saefora_password '$password'" "$work/sql" || fail 'psql does not get the password on its input'
grep -q 'CREATE EXTENSION IF NOT EXISTS postgis' "$work/sql" || fail 'PostGIS is not created as superuser'
grep -q 'GRANT pg_read_all_data TO saefora_backup' "$work/sql" || fail 'the backup role cannot read'
grep -q 'METEOSIX_API_KEY' "$work/err" || fail 'the operator is not told to fill METEOSIX_API_KEY'

# Second pass: the same result, without recreating anything or rotating secrets.
cp "$prefix/etc/saefora/saefora.env" "$work/env.first"
printf 'TELEGRAM_BOT_TOKEN=operator-token\n' >"$prefix/etc/saefora/telegram.env"
: >"$work/calls"
: >"$work/sql"
provision 0
not_called 'useradd' 'a second pass recreates accounts'
not_called 'apt.postgresql.org.sh' 'a second pass reconfigures PGDG'
not_called 'saefora.env$' 'a second pass rewrites saefora.env'
cmp -s "$work/env.first" "$prefix/etc/saefora/saefora.env" || fail 'a second pass changes saefora.env'
grep -q '^TELEGRAM_BOT_TOKEN=operator-token$' "$prefix/etc/saefora/telegram.env" || fail 'a second pass rewrites telegram.env'
[ "$(grep -c -F -x 'include "/etc/saefora/saefora.nft"' "$prefix/etc/nftables.conf")" = 1 ] ||
	fail 'a second pass includes the edge twice'
grep -F -q "\\set saefora_password '$password'" "$work/sql" || fail 'a second pass changes the role password'
called 'host-config SAEFORA_HOST_VERIFY=1 UNITS=0' 'a second pass does not verify the host'

# Once a release is live without regenerate.sh (pre-SV-09 upgrade), unit
# verification stays deferred until the release ships all unit commands.
: >"$work/calls"
mkdir "$prefix/opt/saefora/releases/first"
ln -s releases/first "$prefix/opt/saefora/current"
provision 0
called 'host-config SAEFORA_HOST_VERIFY=1 UNITS=0' 'units are verified before a release ships regenerate.sh'

# A live release with regenerate.sh but no notify-indexnow.sh, as when
# upgrading from a release before IndexNow, keeps unit verification deferred.
: >"$work/calls"
mkdir -p "$prefix/opt/saefora/releases/first/deploy/scripts"
: >"$prefix/opt/saefora/releases/first/deploy/scripts/regenerate.sh"
chmod 0755 "$prefix/opt/saefora/releases/first/deploy/scripts/regenerate.sh"
provision 0
called 'host-config SAEFORA_HOST_VERIFY=1 UNITS=0' 'units are verified before a release ships notify-indexnow.sh'

# Once the live release ships both executable unit commands, units are verified.
: >"$work/calls"
: >"$prefix/opt/saefora/releases/first/deploy/scripts/notify-indexnow.sh"
chmod 0755 "$prefix/opt/saefora/releases/first/deploy/scripts/notify-indexnow.sh"
provision 0
called 'host-config SAEFORA_HOST_VERIFY=1 UNITS=1' 'the units are not verified with a complete live release'

# An existing saefora.env is the source of the role password and stays untouched.
reset
mkdir -p "$prefix/etc/saefora"
sed 's/replace-with-the-database-password/operatorChosen42/' "$deploy/env/production.env.example" \
	>"$prefix/etc/saefora/saefora.env"
cp "$prefix/etc/saefora/saefora.env" "$work/env.operator"
provision 0
cmp -s "$work/env.operator" "$prefix/etc/saefora/saefora.env" || fail 'an existing saefora.env is changed'
grep -F -q "\\set saefora_password 'operatorChosen42'" "$work/sql" || fail 'the role does not take the existing password'
if grep -q 'METEOSIX_API_KEY' "$work/err"; then fail 'an existing saefora.env is reported as new'; fi

# A saefora.env still holding the placeholder never reaches PostgreSQL.
reset
mkdir -p "$prefix/etc/saefora"
cp "$deploy/env/production.env.example" "$prefix/etc/saefora/saefora.env"
provision 1
[ ! -s "$work/sql" ] || fail 'the placeholder password reached PostgreSQL'

# A hardening that sshd rejects is never installed nor reloaded.
reset
SSHD_FAIL=1
export SSHD_FAIL
provision 1
unset SSHD_FAIL
[ ! -e "$prefix/etc/ssh/sshd_config.d/10-saefora-hardening.conf" ] || fail 'rejected sshd hardening was installed'
[ ! -e "$prefix/etc/ssh/sshd_config.d/05-saefora-admin.conf" ] || fail 'rejected admin drop-in was installed'
not_called 'systemctl reload ssh.service' 'sshd reloaded after sshd -t failed'

# A sudoers rule that visudo rejects is never installed.
reset
VISUDO_FAIL=1
export VISUDO_FAIL
provision 1
unset VISUDO_FAIL
[ ! -e "$prefix/etc/sudoers.d/saefora-deploy" ] || fail 'rejected sudoers rule was installed'

# Relative key paths resolve from the caller's working directory before cd /.
reset
status=0
(cd "$keys" && env PATH="$bin:/usr/bin:/bin" WORK="$work" PREFIX="$prefix" SAEFORA_PROVISION_PREFIX="$prefix" \
	"${TEST_SHELL:-sh}" "$script" --admin admin --deploy-key deploy.pub --backup-key backup.pub >"$work/out" 2>"$work/err") || status=$?
[ "$status" -eq 0 ] || { fail "exit $status, want 0 for relative key paths"; sed 's/^/  /' "$work/err" >&2; }
[ "$(cat "$prefix/home/saefora_deploy/.ssh/authorized_keys" 2>/dev/null || true)" = "$deploy_key" ] ||
	fail 'relative --deploy-key did not install the deploy key'
grep -F -x -q "$(grep -v '^#' "$deploy/backup/authorized_keys.example" | cut -d' ' -f1) $backup_key" \
	"$prefix/home/saefora_backup/.ssh/authorized_keys" 2>/dev/null ||
	fail 'relative --backup-key did not install the backup key'

if [ "$failures" -ne 0 ]; then
	printf '%s provision-vps check(s) failed\n' "$failures" >&2
	exit 1
fi
printf 'provision-vps: all checks passed\n'
