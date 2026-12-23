# Release handling sourced, never executed, by activate.sh and rollback.sh on
# the VPS, where it is installed root-owned as
# /usr/local/lib/saefora/host-release.sh; deploy.sh reuses its messages and
# release checks. It owns the host layout:
#   $SAEFORA_ROOT/releases/<id>/   uploaded releases, root's once activated
#   $SAEFORA_ROOT/current          symlink to the live release, always complete
#   $SAEFORA_ROOT/.deploy.lock     held while a release or database changes
#   $SAEFORA_ROOT/releases/<id>/live-web  what Caddy serves for that release,
#                                  a link into its web state
#   $SAEFORA_WEB_STATE_DIR/<id>/current   the web the release shipped, until
#                                  regenerate.sh replaces it
# The SAEFORA_* overrides exist for the local test harness; production uses
# the defaults, which match the systemd units and the Caddyfile.
#
# Secrets: DATABASE_URL is read from the environment file and passed to goose
# only through its environment, never on a command line or in a message.
# Database dumps and restores run as the local `postgres` superuser through
# peer authentication, which can recreate the PostGIS extension.

root="${SAEFORA_ROOT:-/opt/saefora}"
env_file="${SAEFORA_ENV_FILE:-/etc/saefora/saefora.env}"
pre_deploy_dir="${SAEFORA_PRE_DEPLOY_DIR:-/var/backups/saefora/pre-deploy}"
ready_attempts="${SAEFORA_READY_ATTEMPTS:-30}"
ready_interval="${SAEFORA_READY_INTERVAL:-2}"
web_state="${SAEFORA_WEB_STATE_DIR:-/var/lib/saefora-web}"
web_user=saefora-web
regenerate_unit=saefora-web-regenerate.service
api_unit=saefora-api.service
edge_unit=saefora-caddy.service

say() {
	printf '%s: %s\n' "$program" "$1" >&2
}

die() {
	say "$2"
	exit "$1"
}

# valid_release_id <id>: a single path segment of safe characters.
valid_release_id() {
	case "$1" in
	'' | .* | *[!A-Za-z0-9._-]*) return 1 ;;
	esac
}

# config_value <key>: the last literal value of <key> in the environment file,
# taken as systemd's EnvironmentFile= reads it, without evaluating it.
config_value() {
	sed -n "s/^$1=//p" "$env_file" | tail -n 1
}

# load_host_config sets database_url, db_name, db_owner and http_addr, or
# exits with the configuration status 2.
load_host_config() {
	[ -r "$env_file" ] || die 2 "cannot read $env_file"
	database_url="$(config_value DATABASE_URL)"
	[ -n "$database_url" ] || die 2 "DATABASE_URL is not set in $env_file"
	db_name="$(printf '%s' "$database_url" | sed -e 's|^[^:]*://||' -e 's|^[^@]*@||' -e 's|^[^/]*/||' -e 's|?.*$||')"
	db_owner="$(printf '%s' "$database_url" | sed -e 's|^[^:]*://||' -e 's|[:@].*$||')"
	for name in "$db_name" "$db_owner"; do
		case "$name" in
		'' | *[!A-Za-z0-9_]*) die 2 "DATABASE_URL in $env_file lacks a plain database or user name" ;;
		esac
	done
	http_addr="$(config_value HTTP_ADDR)"
	http_addr="${http_addr:-127.0.0.1:8080}"
}

# live_release prints the id the current link points to, or nothing.
live_release() {
	target="$(readlink "$root/current" 2>/dev/null || true)"
	printf '%s' "${target##*/}"
}

# release_complete <dir>: every file the units, Caddy and the notifier run
# from `current` is present, so switching to it never breaks a unit. The
# backup export runs from its installed copy, not from a release.
release_complete() {
	missing=''
	for tool in api worker admin caddy goose; do
		[ -x "$1/bin/$tool" ] || missing="$missing bin/$tool"
	done
	[ -f "$1/deploy/caddy/Caddyfile" ] || missing="$missing deploy/caddy/Caddyfile"
	[ -x "$1/deploy/systemd/notify-failure.sh" ] || missing="$missing deploy/systemd/notify-failure.sh"
	for dir in db/migrations web/public web/artifacts web/errors; do
		[ -d "$1/$dir" ] || missing="$missing $dir"
	done
	[ -z "$missing" ] || say "incomplete release $1, missing:$missing"
	[ -z "$missing" ]
}

take_lock() {
	mkdir "$root/.deploy.lock" 2>/dev/null || die 1 "another deployment holds $root/.deploy.lock"
	trap 'rmdir "$root/.deploy.lock"' EXIT
}

# point_current <id> replaces the current link with one rename(2), so readers
# see either the old or the new release, never a missing link.
point_current() {
	rm -f "$root/.current.next"
	ln -s "releases/$1" "$root/.current.next"
	mv -T "$root/.current.next" "$root/current" 2>/dev/null ||
		mv -h -f "$root/.current.next" "$root/current"
}

# stop_regeneration ends a running nightly generation, which would fail
# against a stopped API. New ones skip while the deployment lock exists.
stop_regeneration() {
	systemctl stop "$regenerate_unit" || say "cannot stop $regenerate_unit"
}

# prepare_live_web <id> links the release to its own web state, creating it on
# the shipped web the first time, so switching `current` switches code and
# pages together. $web_state is root's; only the <id> directory is handed to
# the generator, and it is complete before it gets its name.
prepare_live_web() {
	state="$web_state/$1"
	if [ ! -d "$state" ]; then
		new_state="$web_state/.$1.new"
		rm -rf "$new_state"
		mkdir -p "$new_state" &&
			: >"$new_state/.saefora-route-pages" &&
			ln -s "$root/releases/$1/web" "$new_state/current" &&
			chmod 0755 "$web_state" "$new_state" &&
			chown -R -h "$web_user:$web_user" "$new_state" &&
			mv "$new_state" "$state" || return 1
	fi
	rm -f "$root/releases/$1/live-web" && ln -s "$state/current" "$root/releases/$1/live-web"
}

# prune_web_state <id>... removes the web state of every other release.
prune_web_state() {
	for state in "$web_state"/*; do
		[ -d "$state" ] || continue
		case " $* " in
		*" ${state##*/} "*) ;;
		*) rm -rf "$state" ;;
		esac
	done
}

# ready: /api/v1/health/ready answers 200 with status ready within the bound.
ready() {
	attempt=1
	while :; do
		body="$(curl -fsS --max-time 5 "http://$http_addr/api/v1/health/ready" 2>/dev/null)" && {
			case "$body" in *'"status":"ready"'*) return 0 ;; esac
		}
		[ "$attempt" -lt "$ready_attempts" ] || return 1
		attempt=$((attempt + 1))
		sleep "$ready_interval"
	done
}

# start_live_release (re)starts the API from the current link and then the
# edge, which reads its configuration only at start because its admin API is
# off. It returns non-zero if either service fails to start.
start_live_release() {
	started=0
	systemctl restart "$api_unit" || { say "$api_unit failed to start"; started=1; }
	systemctl restart "$edge_unit" || { say "$edge_unit failed to start"; started=1; }
	return "$started"
}
