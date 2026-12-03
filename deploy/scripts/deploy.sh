#!/bin/sh
# Deploys Sae Fora to the VPS in one command, from the operator machine:
#   deploy/scripts/deploy.sh --host <ssh-target> --web <route-pages-release> [--release-id <id>]
#
# It builds api, worker, admin, goose and the Caddy pinned in
# tools/caddy/go.mod for linux/$GOARCH (amd64 by default), stages them with
# the Caddy configuration, the failure notifier, the backup export and restore
# commands, the migrations, the host scripts and the public/, artifacts/ and
# errors/ of a release produced by `npm --prefix web run build:routes`, uploads
# the stage once to /opt/saefora/releases/<id>/ and runs activate.sh there as
# root.
#
# The SSH target needs non-interactive sudo (`sudo -n`) for rsync and
# activate.sh. A failure before activation leaves the live release and the
# services untouched; an interrupted upload leaves only the unlinked release
# directory, which a later deployment never reuses because its id is new.
#
# Exit status: activate.sh's status once it runs; otherwise 1 for a failed
# build, check or upload and 2 for a usage error.
set -eu

program=deploy
script_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
repo="$(CDPATH= cd -- "$script_dir/../.." && pwd)"
. "$script_dir/host-release.sh"

usage='usage: deploy.sh --host <ssh-target> --web <route-pages-release> [--release-id <id>]'
host=''
web=''
id=''
while [ "$#" -gt 0 ]; do
	[ "$#" -ge 2 ] || die 2 "$usage"
	case "$1" in
	--host) host="$2" ;;
	--web) web="$2" ;;
	--release-id) id="$2" ;;
	*) die 2 "$usage" ;;
	esac
	shift 2
done
case "$host" in '' | -*) die 2 "$usage" ;; esac
for dir in public artifacts errors; do
	[ -d "$web/$dir" ] || die 2 "$web is not a route pages release: it lacks $dir/"
done
[ -n "$id" ] || id="$(date -u +%Y%m%dT%H%M%SZ)-$(git -C "$repo" rev-parse --short=12 HEAD)"
valid_release_id "$id" || die 2 "$usage"
remote="/opt/saefora/releases/$id"

stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT

build() {
	mkdir -p "$stage/bin"
	export GOOS=linux GOARCH="${GOARCH:-amd64}" CGO_ENABLED=0
	cd "$repo"
	for command in api worker admin; do
		go build -trimpath -o "$stage/bin/$command" "./cmd/$command"
	done
	go build -trimpath -o "$stage/bin/goose" github.com/pressly/goose/v3/cmd/goose
	go build -trimpath -modfile=tools/caddy/go.mod -o "$stage/bin/caddy" github.com/caddyserver/caddy/v2/cmd/caddy
}

assemble() {
	mkdir -p "$stage/deploy/caddy" "$stage/deploy/systemd" "$stage/deploy/scripts" "$stage/deploy/backup" "$stage/db" "$stage/web"
	cp "$repo/deploy/caddy/Caddyfile" "$repo/deploy/caddy/route-guard.caddy" "$repo/deploy/caddy/route-errors.caddy" \
		"$stage/deploy/caddy/"
	cp "$repo/deploy/systemd/notify-failure.sh" "$stage/deploy/systemd/"
	cp "$repo/deploy/backup/vps-export-backup.sh" "$repo/deploy/backup/restore-backup.sh" "$stage/deploy/backup/"
	cp "$script_dir/activate.sh" "$script_dir/rollback.sh" "$script_dir/host-release.sh" "$stage/deploy/scripts/"
	cp -R "$repo/db/migrations" "$stage/db/"
	cp -R "$web/public" "$web/artifacts" "$web/errors" "$stage/web/"
}

(build) || die 1 'build failed; nothing was uploaded'
assemble
release_complete "$stage" || die 1 'staged release is incomplete; nothing was uploaded'
ssh -- "$host" "test ! -e $remote" ||
	die 1 "release $id already exists on $host or the host is unreachable; nothing was uploaded"
rsync -rlt --rsync-path='sudo -n rsync' -e ssh -- "$stage/" "$host:$remote/" ||
	die 1 "upload failed; the live release is unchanged and $remote may hold a partial copy"
say "uploaded release $id; activating"
ssh -- "$host" "sudo -n $remote/deploy/scripts/activate.sh $id"
