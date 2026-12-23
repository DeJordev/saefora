#!/bin/sh
# Restores the database from a pre-deploy dump and makes a previous release
# live again. Installed root-owned as /usr/local/sbin/saefora-rollback and run
# as root by an administrator, never by the deploy account, and only by an
# explicit operator decision:
#   saefora-rollback --confirm-db-restore --dump <file> --release <release-id>
#
# It drops and recreates the application database as the `postgres`
# superuser, restores the dump in one transaction, switches `current` to the
# named release, starts the API, restarts Caddy and waits for
# /api/v1/health/ready. Every write made after the dump is lost, which is why
# it refuses to run without --confirm-db-restore.
#
# Exit status: 0 restored and ready, 1 failure, 2 usage or configuration error.
set -eu

program=rollback
script_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
library="$script_dir/host-release.sh"
[ -f "$library" ] || library=/usr/local/lib/saefora/host-release.sh
. "$library"
cd /

usage='usage: saefora-rollback --confirm-db-restore --dump <file> --release <release-id>'
confirmed=''
dump=''
id=''
while [ "$#" -gt 0 ]; do
	case "$1" in
	--confirm-db-restore) confirmed=1 ;;
	--dump) [ "$#" -ge 2 ] || die 2 "$usage"; dump="$2"; shift ;;
	--release) [ "$#" -ge 2 ] || die 2 "$usage"; id="$2"; shift ;;
	*) die 2 "$usage" ;;
	esac
	shift
done
[ -n "$confirmed" ] || die 2 "restoring discards every database change since the dump; pass --confirm-db-restore. $usage"
valid_release_id "$id" || die 2 "$usage"
[ -f "$dump" ] || die 2 "dump $dump does not exist"
load_host_config
release="$root/releases/$id"
release_complete "$release" || exit 2

take_lock
prepare_live_web "$id" || die 1 "cannot prepare the web state of $id"
stop_regeneration
systemctl stop "$api_unit" || die 1 "cannot stop $api_unit"
runuser -u postgres -- dropdb --if-exists --force "$db_name" || die 1 'cannot drop the database; the API is stopped'
runuser -u postgres -- createdb --owner="$db_owner" "$db_name" || die 1 'cannot create the database; the API is stopped'
runuser -u postgres -- pg_restore --exit-on-error --single-transaction --dbname="$db_name" <"$dump" ||
	die 1 "restore of $dump failed; the database is empty and the API is stopped"
point_current "$id"
start_live_release && ready || die 1 "database restored and $id linked, but it is not ready"
say "database restored from $dump; $id is live"
