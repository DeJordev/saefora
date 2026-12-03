#!/bin/sh
# Restores a Sae Fora backup into a new, empty database and checks that its
# schema is the one a release expects. Run as root on the host of the target
# PostgreSQL, only by an explicit operator decision:
#   restore-backup.sh --confirm-restore --dump <file> --database <name> --owner <role>
#                     [--migrations <dir>]
#
# <file> is a vps-export-backup.sh archive, for example from
# `restic dump --tag saefora latest saefora.dump > <file>` on the backup machine.
# It checks that the archive is readable, creates <name> owned by <role> as the
# `postgres` superuser (failing if <name> already exists, so it never
# overwrites data), restores in one transaction and compares the latest applied
# Goose version with the newest migration in <dir>, by default this release's
# db/migrations. Replacing the live database is the operator's earlier,
# deliberate step: stop the API and timers and drop or rename it first; the API
# then reports /api/v1/health/ready only on a compatible schema.
#
# Exit status: 0 restored with the expected schema, 1 failure or incompatible
# schema (the restored database is kept for inspection), 2 usage error.
set -eu

script_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
usage='usage: restore-backup.sh --confirm-restore --dump <file> --database <name> --owner <role> [--migrations <dir>]'
version_query='WITH current_migrations AS (
	SELECT DISTINCT ON (version_id) version_id, is_applied
	FROM goose_db_version ORDER BY version_id, id DESC
) SELECT version_id FROM current_migrations WHERE is_applied ORDER BY version_id DESC LIMIT 1'

die() {
	printf 'restore-backup: %s\n' "$2" >&2
	exit "$1"
}

plain_name() {
	case "$1" in '' | [0-9]* | *[!A-Za-z0-9_]*) return 1 ;; esac
}

confirmed=''
dump=''
database=''
owner=''
migrations="$script_dir/../../db/migrations"
while [ "$#" -gt 0 ]; do
	case "$1" in
	--confirm-restore) confirmed=1; shift; continue ;;
	--dump | --database | --owner | --migrations) [ "$#" -ge 2 ] || die 2 "$usage" ;;
	*) die 2 "$usage" ;;
	esac
	case "$1" in
	--dump) dump="$2" ;;
	--database) database="$2" ;;
	--owner) owner="$2" ;;
	--migrations) migrations="$2" ;;
	esac
	shift 2
done
[ -n "$confirmed" ] || die 2 "restoring creates and fills a database; pass --confirm-restore. $usage"
plain_name "$database" && plain_name "$owner" || die 2 "$usage"
[ -f "$dump" ] || die 2 "dump $dump does not exist"
case "$dump" in /*) ;; *) dump="$PWD/$dump" ;; esac
expected="$(ls "$migrations" 2>/dev/null | sed -n 's/^\([0-9][0-9]*\)_.*\.sql$/\1/p' | sort -n | tail -n 1 | sed 's/^0*//')"
[ -n "$expected" ] || die 2 "no Goose migrations in $migrations"
cd /

runuser -u postgres -- pg_restore --list <"$dump" >/dev/null || die 1 "$dump is not a readable pg_dump archive"
runuser -u postgres -- createdb --owner="$owner" "$database" ||
	die 1 "cannot create $database: a restore needs a clean target that does not exist yet and an existing role $owner"
runuser -u postgres -- pg_restore --exit-on-error --single-transaction --dbname="$database" <"$dump" ||
	die 1 "restore of $dump failed; $database was created and left empty"
actual="$(runuser -u postgres -- psql -X -A -t -v ON_ERROR_STOP=1 --dbname="$database" -c "$version_query")" ||
	die 1 "cannot read the schema version of $database"
case "$actual" in
'' | *[!0-9]*) die 1 "$database has no applied Goose version; the archive is not a Sae Fora backup" ;;
esac
[ "$actual" -le "$expected" ] ||
	die 1 "$database schema version $actual is newer than migration $expected; restore with a matching release"
[ "$actual" -eq "$expected" ] ||
	die 1 "$database schema version $actual is behind migration $expected; apply the migrations before starting the API"
printf 'restore-backup: %s restored; schema version %s matches the release\n' "$database" "$actual" >&2
