#!/bin/sh
# Activates an uploaded release on the VPS. Installed root-owned as
# /usr/local/sbin/saefora-activate, the deploy account's only sudo command:
#   saefora-activate <release-id>
#
# The deploy account uploads the release, so nothing in it is trusted and none
# of its files ever runs as root. Before the cutover it refuses a release that
# holds anything but regular files and directories, makes the release root's
# and readable by the service accounts, checks that it is complete, validates
# its Caddyfile as saefora-caddy and reads the pending Goose migrations as
# saefora; with pending migrations it dumps the database to
# $SAEFORA_PRE_DEPLOY_DIR. Any failure up to here leaves the live release and
# the services untouched.
#
# Cutover: stop any web regeneration and the API, apply the migrations, switch `current` atomically,
# start the API, restart Caddy (its admin API is off) and wait for
# /api/v1/health/ready. If readiness fails without migrations, `current` goes
# back to the previous release and readiness is checked again. With
# migrations the schema has moved, so the new release stays and the message
# names the saefora-rollback command that restores the dump; it never runs
# alone.
#
# Exit status: 0 activated, 1 not activated or rolled back, 2 usage or
# configuration error.
set -eu

program=activate
script_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
library="$script_dir/host-release.sh"
[ -f "$library" ] || library=/usr/local/lib/saefora/host-release.sh
. "$library"
cd /

app_user=saefora
edge_user=saefora-caddy
rollback_command=/usr/local/sbin/saefora-rollback

[ "$#" -eq 1 ] && valid_release_id "$1" || die 2 'usage: saefora-activate <release-id>'
id="$1"
load_host_config
take_lock
release="$root/releases/$id"
previous="$(live_release)"
[ "$id" != "$previous" ] || die 2 "release $id is already live"

# prepare checks and readies the release without touching live state; it
# sets `dump` when migrations are pending.
prepare() {
	take_release
	release_complete "$release" || exit 1
	validation="$(mktemp -d)"
	chown "$edge_user" "$validation" || { rm -rf "$validation"; die 1 'cannot prepare the Caddy validation'; }
	XDG_DATA_HOME="$validation" XDG_CONFIG_HOME="$validation" SAEFORA_WEB_RELEASE_DIR="$release/web" \
		runuser -u "$edge_user" -- "$release/bin/caddy" validate --config "$release/deploy/caddy/Caddyfile" \
		--adapter caddyfile >/dev/null 2>&1 ||
		{ rm -rf "$validation"; die 1 "Caddy rejects $release/deploy/caddy/Caddyfile"; }
	rm -rf "$validation"
	status="$(goose status 2>&1)" || die 1 'cannot read the migration status'
	dump=''
	case "$status" in *Pending*) take_dump ;; esac
}

# take_release refuses an upload that is not a plain tree, then makes it
# root's and readable, but not writable, by the service accounts. The tree is
# checked again once the uploader can no longer write to it, so an entry added
# while ownership moves is refused too.
take_release() {
	[ -d "$release" ] && [ ! -L "$release" ] || die 1 "release $release is not a directory"
	# Left by an earlier activation of this release; prepare_live_web redoes it.
	[ ! -L "$release/live-web" ] || rm -f "$release/live-web"
	plain_tree || exit 1
	chown -R root:root "$release" || die 1 "cannot take ownership of $release"
	chmod -R u+rwX,go+rX,go-w "$release" || die 1 "cannot set the permissions of $release"
	plain_tree || exit 1
}

# plain_tree: the release holds only regular files and directories, so no
# link can point root's chown or a service account outside it.
plain_tree() {
	odd="$(find "$release" ! -type f ! -type d -print -quit)" || { say "cannot inspect $release"; return 1; }
	[ -n "$odd" ] || return 0
	say "$odd is neither a regular file nor a directory"
	return 1
}

# goose runs the release's goose as the application account, with the
# database URL only in its environment.
goose() {
	GOOSE_DRIVER=postgres GOOSE_DBSTRING="$database_url" \
		runuser -u "$app_user" -- "$release/bin/goose" -dir "$release/db/migrations" "$@"
}

take_dump() {
	mkdir -p "$pre_deploy_dir"
	dump="$pre_deploy_dir/$(date -u +%Y%m%dT%H%M%SZ)-$id.dump"
	(umask 077 && runuser -u postgres -- pg_dump --format=custom --dbname="$db_name" >"$dump.partial") ||
		{ rm -f "$dump.partial"; die 1 'pre-deploy dump failed'; }
	mv "$dump.partial" "$dump"
	say "pending migrations; database dumped to $dump"
}

restore_hint() {
	say "the database was migrated; to restore it and return to ${previous:-the previous release}, run:"
	say "  $rollback_command --confirm-db-restore --dump $dump --release ${previous:-<release-id>}"
}

# recover runs after the new release failed readiness.
recover() {
	if [ -n "$dump" ]; then
		say "release $id is not ready after migrating"
		restore_hint
		exit 1
	fi
	[ -n "$previous" ] || die 1 "release $id is not ready and there is no previous release"
	point_current "$previous"
	start_live_release && ready || die 1 "release $id is not ready; previous release $previous is not ready either"
	die 1 "release $id is not ready; rolled back to $previous"
}

prepare
prepare_live_web "$id" || die 1 "cannot prepare the web state of $id"
stop_regeneration
systemctl stop "$api_unit" || die 1 "cannot stop $api_unit"
if [ -n "$dump" ] && ! goose up >&2; then
	systemctl start "$api_unit" || say "$api_unit failed to start"
	say "migrations failed; ${previous:-no release} stays live"
	restore_hint
	exit 1
fi
point_current "$id"
start_live_release && ready || recover
prune_web_state "$id" "$previous"
say "activated $id"
