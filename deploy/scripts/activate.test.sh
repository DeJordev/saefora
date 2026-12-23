#!/bin/sh
# Behavioural test for the VPS side of a deployment: activate.sh (cutover and
# automatic code rollback) and rollback.sh (confirmed database restore).
# Deterministic doubles replace systemctl, curl, runuser, chown and the
# PostgreSQL client tools; the release's own goose and caddy are doubles too.
# Every double appends "<name> <args> @<current release>" to $WORK/calls, so a
# test can see which release was live when each effect happened. The runuser
# double records the account it switches to, and the release's goose and caddy
# refuse to run under any other, so an uploaded binary never runs as root.
set -eu

scripts="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

doubles="$work/doubles"
mkdir -p "$doubles"
cat >"$doubles/double" <<'EOF'
#!/bin/sh
name="$(basename "$0")"
current="$(readlink "$ROOT/current" 2>/dev/null || echo none)"
current="${current##*/}"
printf '%s %s @%s\n' "$name" "$*" "$current" >>"$WORK/calls"
case "$name" in
runuser)
	RUN_AS="$2"
	export RUN_AS
	while [ "$1" != -- ]; do shift; done
	shift
	exec "$@"
	;;
esac
case "$name:${RUN_AS:-root}" in
goose:saefora | caddy:saefora-caddy) ;;
goose:* | caddy:*)
	printf 'uploaded %s ran as %s\n' "$name" "${RUN_AS:-root}" >>"$WORK/calls"
	exit 9
	;;
esac
case "$name" in
goose)
	if [ "${GOOSE_DRIVER:-}" != postgres ] || [ "${GOOSE_DBSTRING:-}" != "$EXPECT_DSN" ]; then
		echo 'goose: database not taken from the environment' >&2
		exit 9
	fi
	case "$*" in
	*status*)
		[ -z "${GOOSE_STATUS_FAIL:-}" ] || exit 1
		echo '    Mon Jan  5 10:00:00 2026 -- 00001_platform.sql' >&2
		[ ! -f "$WORK/pending" ] || echo '    Pending                  -- 00030_next.sql' >&2
		;;
	*up*)
		[ -z "${GOOSE_UP_FAIL:-}" ] || exit 1
		rm -f "$WORK/pending"
		;;
	esac
	;;
caddy) [ -z "${CADDY_FAIL:-}" ] || exit 1 ;;
pg_dump)
	printf 'custom-dump'
	[ -z "${PG_DUMP_FAIL:-}" ] || exit 1
	;;
curl)
	[ -f "$WORK/ready-$current" ] || exit 22
	printf '{"status":"ready"}'
	;;
systemctl)
	case "$*" in
	'restart saefora-caddy.service') [ "${SYSTEMCTL_FAIL_EDGE_ON:-}" != "$current" ] || exit 1 ;;
	esac
	;;
esac
exit 0
EOF
chmod +x "$doubles/double"
bin="$work/bin"
mkdir -p "$bin"
for tool in systemctl curl runuser chown pg_dump pg_restore dropdb createdb goose caddy; do
	ln -s "$doubles/double" "$bin/$tool"
done

root="$work/opt"
env_file="$work/saefora.env"
pre_deploy="$work/pre-deploy"
password='sentinel-db-password'
dsn="postgres://saefora:$password@127.0.0.1:5432/saefora?sslmode=disable"
failures=0

fail() {
	printf 'FAIL: %s\n' "$1" >&2
	failures=$((failures + 1))
}

# release <id>: a complete release whose notifier and directories are
# private to the uploader, as an rsync under a restrictive umask leaves them.
# Its goose and caddy are regular scripts, since links are refused.
release() {
	dir="$root/releases/$1"
	mkdir -p "$dir/bin" "$dir/deploy/caddy" "$dir/deploy/systemd" "$dir/deploy/backup" "$dir/db/migrations" \
		"$dir/web/public" "$dir/web/artifacts" "$dir/web/errors"
	for tool in api worker admin; do
		printf '#!/bin/sh\n' >"$dir/bin/$tool"
		chmod 0700 "$dir/bin/$tool"
	done
	for tool in goose caddy; do
		printf '#!/bin/sh\nexec "%s" "$@"\n' "$bin/$tool" >"$dir/bin/$tool"
		chmod 0700 "$dir/bin/$tool"
	done
	printf '{\n}\n' >"$dir/deploy/caddy/Caddyfile"
	printf '#!/bin/sh\n' >"$dir/deploy/systemd/notify-failure.sh"
	printf '#!/bin/sh\n' >"$dir/deploy/backup/vps-export-backup.sh"
	printf 'index\n' >"$dir/web/public/index.html"
	chmod 0700 "$dir/deploy/systemd/notify-failure.sh" "$dir/deploy/backup/vps-export-backup.sh" "$dir/web" "$dir/web/public"
	chmod 0600 "$dir/web/public/index.html"
}

# reset: release `old` is live and ready; `new` is uploaded and not active.
reset() {
	rm -rf "$root" "$pre_deploy" "$work"/calls "$work"/pending "$work"/ready-* "$work"/out "$work"/err "$work"/web-state
	mkdir -p "$root/releases"
	release old
	release new
	ln -s releases/old "$root/current"
	touch "$work/ready-old"
	: >"$work/calls"
}

# run <expected-exit> <script> <args...>
run() {
	expected="$1"
	shift
	status=0
	env PATH="$bin:/usr/bin:/bin" WORK="$work" ROOT="$root" EXPECT_DSN="$dsn" \
		SAEFORA_ROOT="$root" SAEFORA_ENV_FILE="$env_file" SAEFORA_PRE_DEPLOY_DIR="$pre_deploy" \
		SAEFORA_WEB_STATE_DIR="$work/web-state" \
		SAEFORA_READY_ATTEMPTS=2 SAEFORA_READY_INTERVAL=0 \
		"$@" >"$work/out" 2>"$work/err" || status=$?
	[ "$status" -eq "$expected" ] || fail "exit $status, want $expected for: $*"
	if grep -F -q -- "$password" "$work/out" "$work/err" "$work/calls"; then
		fail "database password exposed: $*"
	fi
}

current_is() {
	actual="$(readlink "$root/current" 2>/dev/null || echo none)"
	[ "${actual##*/}" = "$1" ] || fail "current is ${actual##*/}, want $1: $2"
}

called() {
	grep -F -q -- "$1" "$work/calls" || fail "not called '$1': $2"
}

not_called() {
	if grep -F -q -- "$1" "$work/calls"; then fail "called '$1': $2"; fi
}

untouched() {
	current_is old "$1"
	not_called systemctl "$1"
}

said() {
	grep -F -q -- "$1" "$work/err" || fail "stderr lacks '$1': $2"
}

# before <first> <second> <reason>: both calls happen, in this order.
before() {
	first="$(grep -n -F -- "$1" "$work/calls" | head -n 1 | cut -d: -f1)"
	second="$(grep -n -F -- "$2" "$work/calls" | head -n 1 | cut -d: -f1)"
	if [ -z "$first" ] || [ -z "$second" ] || [ "$first" -ge "$second" ]; then
		fail "'$1' does not precede '$2': $3"
	fi
}

printf 'DATABASE_URL=%s\nHTTP_ADDR=127.0.0.1:18080\n' "$dsn" >"$env_file"
activate="$scripts/activate.sh"
rollback="$scripts/rollback.sh"

# Without pending migrations the release switches without a dump.
reset
touch "$work/ready-new"
run 0 "$activate" new
current_is new 'clean activation'
[ ! -d "$pre_deploy" ] || [ -z "$(ls "$pre_deploy")" ] || fail 'dumped without pending migrations'
not_called 'pg_dump' 'clean activation'
not_called ' up @' 'clean activation migrates'
called 'caddy validate' 'clean activation'
before 'systemctl stop saefora-api.service @old' 'systemctl restart saefora-api.service @new' 'clean cutover'
before 'systemctl restart saefora-api.service @new' 'systemctl restart saefora-caddy.service @new' 'api before edge'
called 'curl -fsS --max-time 5 http://127.0.0.1:18080/api/v1/health/ready @new' 'readiness probe'
not_called 'caddy reload' 'admin endpoint is off'

# Root takes the uploaded release before reading it and runs none of its
# binaries: Caddy validates as saefora-caddy and goose reads as saefora.
called "chown -R root:root $root/releases/new @old" 'release ownership transfer'
before 'chown -R root:root' 'caddy validate' 'ownership before validation'
before 'chown -R root:root' 'goose -dir' 'ownership before migration status'
called "runuser -u saefora-caddy -- $root/releases/new/bin/caddy validate" 'Caddy validates unprivileged'
called "runuser -u saefora -- $root/releases/new/bin/goose -dir $root/releases/new/db/migrations status" 'goose reads unprivileged'
called 'chown saefora-caddy ' 'Caddy validation directory belongs to saefora-caddy'
not_called 'ran as' 'uploaded binary ran as root'

# The live release is readable by Caddy and the notifier's dynamic user, and
# the notifier stays executable.
for path in web web/public deploy/systemd; do
	[ -x "$root/releases/new/$path" ] && ls -ld "$root/releases/new/$path" | grep -q '^d......r.x' ||
		fail "$path is not traversable by others"
done
ls -l "$root/releases/new/web/public/index.html" | grep -q '^-......r--' || fail 'web file is not readable by others'
ls -l "$root/releases/new/deploy/systemd/notify-failure.sh" | grep -q '^-..x..xr-x' ||
	fail 'notifier is not executable by others'
ls -l "$root/releases/new/bin/api" | grep -q '^-rwxr-xr-x' || fail 'binary mode is not 0755'

# The first deployment has no previous release.
reset
rm "$root/current"
touch "$work/ready-new"
run 0 "$activate" new
current_is new 'first deployment'

# Pending migrations are dumped before the API stops, migrated while the
# previous release is still linked, and only then switched.
reset
touch "$work/pending" "$work/ready-new"
run 0 "$activate" new
current_is new 'migrated activation'
dump="$(ls "$pre_deploy"/*-new.dump 2>/dev/null || true)"
[ -n "$dump" ] && [ "$(cat "$dump")" = custom-dump ] || fail 'pre-deploy dump missing'
ls -l "$dump" | grep -q '^-rw-------' || fail 'pre-deploy dump is not private'
called 'runuser -u postgres -- pg_dump --format=custom --dbname=saefora' 'dump runs as the postgres peer'
before 'pg_dump' 'systemctl stop saefora-api.service' 'dump precedes the stop'
before 'systemctl stop saefora-api.service @old' ' up @old' 'migrate with the API stopped'
called "goose -dir $root/releases/new/db/migrations up @old" 'migrate before the switch'
called "runuser -u saefora -- $root/releases/new/bin/goose -dir $root/releases/new/db/migrations up" 'goose migrates unprivileged'
not_called 'ran as' 'uploaded binary ran as root while migrating'

# A link or special file anywhere in the upload is refused before root takes
# the release or runs anything from it.
for kind in file-link dir-link fifo; do
	reset
	case "$kind" in
	file-link) ln -s /etc/passwd "$root/releases/new/web/public/leak" ;;
	dir-link) ln -s / "$root/releases/new/deploy/systemd/escape" ;;
	fifo) mkfifo "$root/releases/new/db/migrations/00031_wait.sql" ;;
	esac
	run 1 "$activate" new
	untouched "release with a $kind"
	not_called chown "release with a $kind"
	not_called caddy "release with a $kind"
	not_called goose "release with a $kind"
	said 'neither a regular file nor a directory' "release with a $kind"
done

reset
rm -rf "$root/releases/new"
ln -s old "$root/releases/new"
run 1 "$activate" new
untouched 'release directory that is a link'
not_called chown 'release directory that is a link'

# Failures before the cutover leave the live release and services alone.
reset
rm "$root/releases/new/bin/goose"
run 1 "$activate" new
untouched 'incomplete release'
said 'incomplete release' 'incomplete release'

reset
rm "$root/releases/new/deploy/systemd/notify-failure.sh"
run 1 "$activate" new
untouched 'release without notifier'

reset
run 2 "$activate" ../new
untouched 'release id with a path'
run 2 "$activate"
untouched 'missing release id'
run 2 "$activate" old
untouched 'activating the live release'

reset
run 1 CADDY_FAIL=1 "$activate" new
untouched 'invalid Caddy configuration'

reset
run 1 GOOSE_STATUS_FAIL=1 "$activate" new
untouched 'unreadable migration status'

reset
touch "$work/pending"
run 1 PG_DUMP_FAIL=1 "$activate" new
untouched 'failed dump'
[ -z "$(ls -A "$pre_deploy")" ] || fail 'failed dump left a file'

reset
mkdir "$root/.deploy.lock"
run 1 "$activate" new
untouched 'concurrent deployment'
[ -d "$root/.deploy.lock" ] || fail 'removed a foreign deployment lock'

reset
printf 'HTTP_ADDR=127.0.0.1:18080\n' >"$work/no-dsn.env"
run 2 SAEFORA_ENV_FILE="$work/no-dsn.env" "$activate" new
untouched 'environment without DATABASE_URL'

# An unready release without migrations is replaced by the previous one.
reset
run 1 "$activate" new
current_is old 'automatic rollback'
said 'rolled back to old' 'automatic rollback'
before 'systemctl restart saefora-api.service @new' 'systemctl restart saefora-api.service @old' 'rollback restarts the API'
before 'systemctl restart saefora-api.service @old' 'systemctl restart saefora-caddy.service @old' 'rollback restarts the edge'
called 'curl -fsS --max-time 5 http://127.0.0.1:18080/api/v1/health/ready @old' 'rollback revalidates readiness'
[ ! -d "$root/.deploy.lock" ] || fail 'lock kept after rollback'

reset
rm "$work/ready-old"
run 1 "$activate" new
current_is old 'rollback to an unready release'
said 'previous release old is not ready either' 'failed rollback'

reset
touch "$work/ready-new"
run 1 SYSTEMCTL_FAIL_EDGE_ON=new "$activate" new
current_is old 'edge start failure rolls back'
said 'saefora-caddy.service failed to start' 'edge start failure logged'
said 'rolled back to old' 'edge start failure triggers rollback'
called 'curl -fsS --max-time 5 http://127.0.0.1:18080/api/v1/health/ready @old' 'edge failure rollback revalidates readiness'

# An unready release after migrations stays live: the schema moved, so the
# operator decides on the database restore.
reset
touch "$work/pending"
run 1 "$activate" new
current_is new 'unready after migration'
not_called 'pg_restore' 'no restore without confirmation'
said "/usr/local/sbin/saefora-rollback --confirm-db-restore --dump $pre_deploy/" 'restore guidance names the installed command'
said '.dump --release old' 'restore guidance names the previous release'

reset
touch "$work/pending"
run 1 GOOSE_UP_FAIL=1 "$activate" new
current_is old 'failed migration'
called 'systemctl start saefora-api.service @old' 'failed migration restarts the previous API'
said '--confirm-db-restore' 'failed migration guidance'

# The database restore refuses to run without explicit confirmation.
reset
mkdir -p "$pre_deploy"
printf 'custom-dump' >"$pre_deploy/new.dump"
rm "$root/current"
ln -s releases/new "$root/current"
: >"$work/calls"
run 2 "$rollback" --dump "$pre_deploy/new.dump" --release old
current_is new 'unconfirmed restore'
not_called systemctl 'unconfirmed restore'
said '--confirm-db-restore' 'unconfirmed restore'

run 2 "$rollback" --confirm-db-restore --dump "$pre_deploy/missing.dump" --release old
not_called systemctl 'restore without a dump'
run 2 "$rollback" --confirm-db-restore --dump "$pre_deploy/new.dump" --release ../old
not_called systemctl 'restore to a path'

run 0 "$rollback" --confirm-db-restore --dump "$pre_deploy/new.dump" --release old
current_is old 'confirmed restore'
before 'systemctl stop saefora-api.service @new' 'dropdb' 'restore with the API stopped'
called 'runuser -u postgres -- dropdb --if-exists --force saefora @new' 'drop the migrated database'
called 'runuser -u postgres -- createdb --owner=saefora saefora @new' 'recreate it for the owner'
called "runuser -u postgres -- pg_restore --exit-on-error --single-transaction --dbname=saefora @new" 'restore the dump'
before 'pg_restore' 'systemctl restart saefora-api.service @old' 'restore before the previous API starts'
called 'systemctl restart saefora-caddy.service @old' 'restore restarts the edge'
called 'curl -fsS --max-time 5 http://127.0.0.1:18080/api/v1/health/ready @old' 'restore checks readiness'

rm "$root/current"
ln -s releases/new "$root/current"
: >"$work/calls"
run 1 SYSTEMCTL_FAIL_EDGE_ON=old "$rollback" --confirm-db-restore --dump "$pre_deploy/new.dump" --release old
said 'saefora-caddy.service failed to start' 'restore fails when edge fails to start'

# Each release serves its own web state, which starts as the web it shipped;
# only the live release and the previous one keep theirs, and a running
# regeneration is stopped before the cutover.
state="$work/web-state"
reset
mkdir -p "$state/older" "$state/old"
ln -s /nowhere "$root/releases/new/live-web"
touch "$work/ready-new"
run 0 "$activate" new
[ "$(readlink "$root/releases/new/live-web")" = "$state/new/current" ] || fail 'release does not serve its own web state'
[ "$(readlink "$state/new/current")" = "$root/releases/new/web" ] || fail 'web state does not start at the shipped web'
[ -f "$state/new/.saefora-route-pages" ] || fail 'web state is not owned by the generator'
called "chown -R -h saefora-web:saefora-web $state/.new.new" 'web state belongs to the generator'
[ -d "$state/old" ] && [ ! -e "$state/older" ] || fail 'web state retention'
before 'systemctl stop saefora-web-regenerate.service @old' 'systemctl stop saefora-api.service' 'regeneration stops first'

# A rollback keeps the generated web the previous release already had.
reset
mkdir -p "$state/old/releases/g1"
ln -s releases/g1 "$state/old/current"
run 1 "$activate" new
[ "$(readlink "$state/old/current")" = releases/g1 ] || fail 'rollback lost the generated web'

# A database restore prepares the web state of a release that lost it.
reset
mkdir -p "$pre_deploy"
printf 'custom-dump' >"$pre_deploy/new.dump"
run 0 "$rollback" --confirm-db-restore --dump "$pre_deploy/new.dump" --release old
[ "$(readlink "$state/old/current")" = "$root/releases/old/web" ] || fail 'restore did not prepare the web state'
called 'systemctl stop saefora-web-regenerate.service' 'restore stops the regeneration'

if [ "$failures" -ne 0 ]; then
	printf 'activate: %d check(s) failed\n' "$failures" >&2
	exit 1
fi
echo 'activate: all checks passed'
