#!/bin/sh
# Activates an uploaded release on the VPS. Run as root by deploy.sh:
#   activate.sh <release-id>
#
# Before the cutover it checks that the release is complete, makes it readable
# by the Caddy and notifier users, validates its Caddyfile and reads the
# pending Goose migrations; with pending migrations it dumps the database to
# $SAEFORA_PRE_DEPLOY_DIR. Any failure up to here leaves the live release and
# the services untouched.
#
# Cutover: stop the API, apply the migrations, switch `current` atomically,
# start the API, restart Caddy (its admin API is off) and wait for
# /api/v1/health/ready. If readiness fails without migrations, `current` goes
# back to the previous release and readiness is checked again. With
# migrations the schema has moved, so the new release stays and the message
# names the rollback.sh command that restores the dump; it never runs alone.
#
# Exit status: 0 activated, 1 not activated or rolled back, 2 usage or
# configuration error.
set -eu

program=activate
script_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
. "$script_dir/host-release.sh"
cd /

[ "$#" -eq 1 ] && valid_release_id "$1" || die 2 'usage: activate.sh <release-id>'
id="$1"
load_host_config
take_lock
release="$root/releases/$id"
previous="$(live_release)"
[ "$id" != "$previous" ] || die 2 "release $id is already live"

# prepare checks and readies the release without touching live state; it
# sets `dump` when migrations are pending.
prepare() {
	release_complete "$release" || exit 1
	chmod -R u+rwX,go+rX,go-w "$release"
	validation="$(mktemp -d)"
	XDG_DATA_HOME="$validation" XDG_CONFIG_HOME="$validation" SAEFORA_WEB_RELEASE_DIR="$release/web" \
		"$release/bin/caddy" validate --config "$release/deploy/caddy/Caddyfile" --adapter caddyfile >/dev/null 2>&1 ||
		{ rm -rf "$validation"; die 1 "Caddy rejects $release/deploy/caddy/Caddyfile"; }
	rm -rf "$validation"
	status="$(goose status 2>&1)" || die 1 'cannot read the migration status'
	dump=''
	case "$status" in *Pending*) take_dump ;; esac
}

goose() {
	GOOSE_DRIVER=postgres GOOSE_DBSTRING="$database_url" \
		"$release/bin/goose" -dir "$release/db/migrations" "$@"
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
	say "  $release/deploy/scripts/rollback.sh --confirm-db-restore --dump $dump --release ${previous:-<release-id>}"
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
systemctl stop "$api_unit" || die 1 "cannot stop $api_unit"
if [ -n "$dump" ] && ! goose up >&2; then
	systemctl start "$api_unit" || say "$api_unit failed to start"
	say "migrations failed; ${previous:-no release} stays live"
	restore_hint
	exit 1
fi
point_current "$id"
start_live_release && ready || recover
say "activated $id"
