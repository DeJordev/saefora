#!/bin/sh
# Submits changed public URLs of the live release to IndexNow. Triggered by
# saefora-web-regenerate.service via OnSuccess= as saefora-web, which holds
# no application secrets and no database access.
#
# It skips cleanly while a deployment holds the lock or before an IndexNow key
# file is provisioned. Exit status: 0 submitted, skipped or deferred to the next
# nightly run; 1 on local configuration or invocation errors.
set -eu

program=notify-indexnow
script_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
. "$script_dir/host-release.sh"

node="${SAEFORA_NODE:-/opt/saefora/node/bin/node}"
key_dir="${SAEFORA_INDEXNOW_DIR:-/etc/saefora/indexnow}"
state_dir="${STATE_DIRECTORY:-/var/lib/saefora-indexnow}"

if [ -d "$root/.deploy.lock" ]; then
	say 'a deployment is in progress; skipping IndexNow notification'
	exit 0
fi
if [ ! -d "$key_dir" ]; then
	say "no IndexNow key directory at $key_dir; skipping"
	exit 0
fi

key_file=''
key_count=0
for candidate in "$key_dir"/*.txt; do
	[ -e "$candidate" ] || continue
	key_file="$candidate"
	key_count=$((key_count + 1))
done
if [ "$key_count" -eq 0 ]; then
	say "no IndexNow key file in $key_dir; skipping"
	exit 0
fi
[ "$key_count" -eq 1 ] || die 1 "expected one IndexNow key file in $key_dir, found $key_count"

id="$(live_release)"
[ -n "$id" ] || die 1 'there is no live release'
script="$root/releases/$id/generator/scripts/indexnow.mjs"
release_web="$root/releases/$id/live-web"
[ -f "$script" ] || die 1 "release $id ships no IndexNow script"
[ -d "$release_web" ] || die 1 "release $id has no live web state"

exec "$node" "$script" \
	--release "$release_web" \
	--state "$state_dir/state.json" \
	--key-file "$key_file"
