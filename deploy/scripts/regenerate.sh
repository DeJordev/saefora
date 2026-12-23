#!/bin/sh
# Regenerates the route pages of the live release from the loopback API. Run
# nightly by saefora-web-regenerate.service as saefora-web, which holds no
# secrets and no database access; systemd never runs two instances at once.
#
# The generator ships in the release, so it always matches the deployed code,
# and writes under $SAEFORA_WEB_STATE_DIR/<release id>/, which only that
# release serves. It runs from a throwaway copy in $CACHE_DIRECTORY because
# Nuxt writes next to its sources. build-routes.mjs activates a complete
# generation atomically or leaves the served one in place; afterwards only the
# served generation and the previous one are kept.
#
# It does nothing while a deployment holds the lock, and activate.sh stops the
# unit before its cutover. Exit status: 0 regenerated or skipped, otherwise 1.
set -eu

program=regenerate
script_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
. "$script_dir/host-release.sh"

node="${SAEFORA_NODE:-/opt/saefora/node/bin/node}"
api_base="${SAEFORA_API_BASE:-http://127.0.0.1:8080}"
cache="${CACHE_DIRECTORY:-/var/cache/saefora-web}"

if [ -d "$root/.deploy.lock" ]; then
	say 'a deployment is in progress; skipping this regeneration'
	exit 0
fi
# The id is resolved once: a later switch of `current` cannot mix releases.
id="$(live_release)"
[ -n "$id" ] || die 1 'there is no live release'
generator="$root/releases/$id/generator"
output="$web_state/$id"
[ -d "$generator" ] || die 1 "release $id ships no generator"
[ -d "$output" ] || die 1 "$output was not prepared by the activation"

rm -rf "$cache"/work.*
scratch="$(mktemp -d "$cache/work.XXXXXX")"
trap 'rm -rf "$scratch" "$output"/staging-*' EXIT
trap 'exit 143' INT TERM

cp -R "$generator/." "$scratch/" || die 1 'cannot copy the generator'
previous="$(readlink "$output/current" 2>/dev/null || true)"
(cd "$scratch" && HOME="$scratch" NUXT_TELEMETRY_DISABLED=1 \
	"$node" scripts/build-routes.mjs --api-base "$api_base" --output "$output") ||
	die 1 "generation failed; release $id keeps serving its previous pages"

active="$(readlink "$output/current")"
for generation in "$output"/releases/*; do
	case "${generation##*/}" in
	"${active##*/}" | "${previous##*/}") ;;
	*) rm -rf "$generation" ;;
	esac
done
