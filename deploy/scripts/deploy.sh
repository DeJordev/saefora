#!/bin/sh
# Deploys Sae Fora to the VPS in one command, from the operator machine:
#   deploy/scripts/deploy.sh [--env-file <file>] [--host <ssh-target>]
#     (--web <route-pages-release> | --cold-start | --auto-web) [--release-id <id>]
#
# The web release comes from exactly one source:
#   --web <dir>    a release already produced by `npm --prefix web run build:routes`;
#   --cold-start   generated here with `build:routes --empty-catalog`, for the
#                  first deployment, when no API runs yet;
#   --auto-web     generated here from the production API through an
#                  ephemeral SSH tunnel to the VPS loopback 127.0.0.1:8080,
#                  closed when generation ends and again on any exit.
#
# It builds api, worker, admin, goose and the Caddy pinned in
# tools/caddy/go.mod for linux/$GOARCH (amd64 by default), stages them with
# the Caddy configuration, the failure notifier, the backup export and restore
# commands, the migrations, the host scripts and the public/, artifacts/ and
# errors/ of the web release, plus generator/ (the web sources and their
# production dependencies for linux/$GOARCH, for the nightly regeneration on
# the VPS), uploads the stage once with plain rsync to the
# deploy account's new /opt/saefora/releases/<id>/ and runs the root-owned
# /usr/local/sbin/saefora-activate <id>, the account's only sudo command.
# Every SSH connection requires the hybrid post-quantum key exchange, AEAD
# ciphers and a host key already known: an unknown key fails.
#
# --env-file reads KEY=value lines (blank lines and # comments allowed) as
# data, never as shell code; command-line flags override it:
#   SAEFORA_DEPLOY_HOST          user@host of the deploy account.
#   SAEFORA_DEPLOY_SSH_PORT      VPS SSH port, 1-65535 (default: 22).
#   SAEFORA_DEPLOY_SSH_KEY       private key of the deploy account.
#   SAEFORA_DEPLOY_KNOWN_HOSTS   absolute known_hosts file pinning the VPS key.
#   SAEFORA_DEPLOY_TUNNEL_PORT   local port of the --auto-web tunnel (18080).
#   SAEFORA_SITE_ORIGIN          public origin passed to build:routes.
#
# A failure before activation leaves the live release and the services
# untouched; an interrupted upload leaves only the unlinked release
# directory, which a later deployment never reuses because its id is new.
#
# Exit status: saefora-activate's status once it runs; otherwise 1 for a
# failed generation, build, check or upload and 2 for a usage error.
set -eu

program=deploy
script_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
repo="$(CDPATH= cd -- "$script_dir/../.." && pwd)"
. "$script_dir/host-release.sh"

usage='usage: deploy.sh [--env-file <file>] [--host <ssh-target>] (--web <route-pages-release> | --cold-start | --auto-web) [--release-id <id>]'
pqc_kex='mlkem768x25519-sha256,sntrup761x25519-sha512@openssh.com'
pqc_ciphers='chacha20-poly1305@openssh.com,aes256-gcm@openssh.com'
pqc_macs='hmac-sha2-512-etm@openssh.com,hmac-sha2-256-etm@openssh.com'

# read_env_file <file>: sets the known SAEFORA_* names from KEY=value lines.
read_env_file() {
	[ -f "$1" ] && [ -r "$1" ] || die 2 "env file $1 is not a readable file"
	line_number=0
	while IFS= read -r line || [ -n "$line" ]; do
		line_number=$((line_number + 1))
		case "$line" in
		'' | '#'*) continue ;;
		SAEFORA_DEPLOY_HOST=*)
			valid_host "${line#*=}" || die 2 "env file $1 line $line_number: SAEFORA_DEPLOY_HOST must be user@host"
			SAEFORA_DEPLOY_HOST="${line#*=}"
			;;
		SAEFORA_DEPLOY_SSH_PORT=* | SAEFORA_DEPLOY_SSH_KEY=* | SAEFORA_DEPLOY_KNOWN_HOSTS=* | \
			SAEFORA_DEPLOY_TUNNEL_PORT=* | SAEFORA_SITE_ORIGIN=*)
			eval "${line%%=*}=\${line#*=}"
			;;
		*) die 2 "env file $1 line $line_number is not a known KEY=value setting" ;;
		esac
	done <"$1"
}

# valid_host <value>: an ssh destination that cannot be read as an option.
valid_host() {
	case "$1" in '' | -* | *[!A-Za-z0-9@._-]*) return 1 ;; esac
}

# valid_port <value>: a decimal port from 1 to 65535 without leading zeros.
valid_port() {
	case "$1" in '' | 0* | *[!0-9]* | ??????*) return 1 ;; esac
	[ "$1" -le 65535 ]
}

# safe_path <value>: an absolute path ssh options can carry unquoted.
safe_path() {
	case "$1" in /*) ;; *) return 1 ;; esac
	case "$1" in *[!A-Za-z0-9._/@+-]*) return 1 ;; esac
}

host=''
web=''
mode=''
id=''
while [ "$#" -gt 0 ]; do
	case "$1" in
	--cold-start | --auto-web)
		[ -z "$mode" ] || die 2 "$usage"
		mode="${1#--}"
		shift
		continue
		;;
	esac
	[ "$#" -ge 2 ] || die 2 "$usage"
	case "$1" in
	--env-file) read_env_file "$2" ;;
	--host) host="$2" ;;
	--web)
		[ -z "$mode" ] || die 2 "$usage"
		mode=web
		web="$2"
		;;
	--release-id) id="$2" ;;
	*) die 2 "$usage" ;;
	esac
	shift 2
done

[ -n "$host" ] || host="${SAEFORA_DEPLOY_HOST:-}"
valid_host "$host" || die 2 "$usage"
[ -n "$mode" ] || die 2 "$usage"
port="${SAEFORA_DEPLOY_SSH_PORT:-22}"
valid_port "$port" || die 2 'SAEFORA_DEPLOY_SSH_PORT must be a port number from 1 to 65535'
tunnel_port="${SAEFORA_DEPLOY_TUNNEL_PORT:-18080}"
valid_port "$tunnel_port" || die 2 'SAEFORA_DEPLOY_TUNNEL_PORT must be a port number from 1 to 65535'
ssh_options="-o BatchMode=yes -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes"
ssh_options="$ssh_options -o KexAlgorithms=$pqc_kex -o Ciphers=$pqc_ciphers -o MACs=$pqc_macs -p $port"
if [ -n "${SAEFORA_DEPLOY_SSH_KEY:-}" ]; then
	safe_path "$SAEFORA_DEPLOY_SSH_KEY" && [ -r "$SAEFORA_DEPLOY_SSH_KEY" ] ||
		die 2 'SAEFORA_DEPLOY_SSH_KEY must be a readable absolute path without spaces'
	ssh_options="$ssh_options -i $SAEFORA_DEPLOY_SSH_KEY"
fi
if [ -n "${SAEFORA_DEPLOY_KNOWN_HOSTS:-}" ]; then
	safe_path "$SAEFORA_DEPLOY_KNOWN_HOSTS" ||
		die 2 'SAEFORA_DEPLOY_KNOWN_HOSTS must be an absolute path without spaces'
	ssh_options="$ssh_options -o UserKnownHostsFile=$SAEFORA_DEPLOY_KNOWN_HOSTS"
fi
case "${GOARCH:-amd64}" in
amd64) node_cpu=x64 ;;
arm64) node_cpu=arm64 ;;
*) die 2 'GOARCH must be amd64 or arm64' ;;
esac
[ -z "${SAEFORA_SITE_ORIGIN:-}" ] || export SAEFORA_SITE_ORIGIN
if [ "$mode" = web ]; then
	for dir in public artifacts errors; do
		[ -d "$web/$dir" ] || die 2 "$web is not a route pages release: it lacks $dir/"
	done
fi
[ -n "$id" ] || id="$(date -u +%Y%m%dT%H%M%SZ)-$(git -C "$repo" rev-parse --short=12 HEAD)"
valid_release_id "$id" || die 2 "$usage"
remote="/opt/saefora/releases/$id"

# Word splitting of $ssh_options is intended: every part was validated above.
remote_ssh() {
	# shellcheck disable=SC2086
	ssh $ssh_options "$@"
}

stage="$(mktemp -d)"
scratch="$(mktemp -d)"
tunnel_socket="$scratch/tunnel"
tunnel_open=''
# close_tunnel: stops the --auto-web control master if it is open; idempotent.
close_tunnel() {
	[ "$tunnel_open" = yes ] || return 0
	tunnel_open=''
	remote_ssh -S "$tunnel_socket" -O exit -- "$host" 2>/dev/null || true
}
trap 'close_tunnel; rm -rf "$stage" "$scratch"' EXIT
# The control master runs detached, so a signal must also reach the EXIT trap.
trap 'exit 130' INT
trap 'exit 143' TERM

generate_web() {
	pages="$scratch/route-pages"
	case "$mode" in
	cold-start)
		npm --prefix "$repo/web" run build:routes -- --empty-catalog --output "$pages" ||
			die 1 'empty catalogue generation failed; nothing was uploaded'
		;;
	auto-web)
		remote_ssh -o ExitOnForwardFailure=yes -f -N -M -S "$tunnel_socket" \
			-L "$tunnel_port:127.0.0.1:8080" -- "$host" ||
			die 1 "cannot open the API tunnel to $host; nothing was uploaded"
		tunnel_open=yes
		status=0
		npm --prefix "$repo/web" run build:routes -- --api-base "http://127.0.0.1:$tunnel_port" --output "$pages" ||
			status=$?
		close_tunnel
		[ "$status" -eq 0 ] || die 1 'route pages generation failed; nothing was uploaded'
		;;
	esac
	web="$pages/current"
}

build() {
	mkdir -p "$stage/bin"
	export GOOS=linux GOARCH="${GOARCH:-amd64}" CGO_ENABLED=0
	cd "$repo"
	for command in api worker admin; do
		go build -trimpath -o "$stage/bin/$command" "./cmd/$command"
	done
	go build -trimpath -tags no_sqlite3 -o "$stage/bin/goose" github.com/pressly/goose/v3/cmd/goose
	go build -trimpath -modfile=tools/caddy/go.mod -o "$stage/bin/caddy" github.com/caddyserver/caddy/v2/cmd/caddy
}

assemble() {
	mkdir -p "$stage/deploy/caddy" "$stage/deploy/systemd" "$stage/deploy/scripts" "$stage/deploy/backup" "$stage/db" "$stage/web"
	cp "$repo/deploy/caddy/Caddyfile" "$repo/deploy/caddy/route-guard.caddy" "$repo/deploy/caddy/route-errors.caddy" \
		"$stage/deploy/caddy/"
	cp "$repo/deploy/systemd/notify-failure.sh" "$stage/deploy/systemd/"
	cp "$repo/deploy/backup/vps-export-backup.sh" "$repo/deploy/backup/restore-backup.sh" "$stage/deploy/backup/"
	cp "$script_dir/activate.sh" "$script_dir/rollback.sh" "$script_dir/host-release.sh" \
		"$script_dir/regenerate.sh" "$script_dir/notify-indexnow.sh" "$stage/deploy/scripts/"
	cp -R "$repo/db/migrations" "$stage/db/"
	cp -R "$web/public" "$web/artifacts" "$web/errors" "$stage/web/"
}

# assemble_generator stages what regenerate.sh runs. Dependencies are installed
# here for the VPS platform, so the server needs no registry access. Install
# scripts would run for the wrong platform and links are refused at activation.
assemble_generator() {
	generator="$stage/generator"
	mkdir -p "$generator"
	for item in app generated public scripts nuxt.config.ts tsconfig.json package.json package-lock.json; do
		cp -R "$repo/web/$item" "$generator/" || return 1
	done
	rm -f "$generator"/scripts/*.test.mjs
	(cd "$generator" && npm ci --omit=dev --ignore-scripts --os=linux --cpu="$node_cpu" --libc=glibc) || return 1
	find "$generator/node_modules" -type d -name .bin -prune -exec rm -rf {} + || return 1
	[ -z "$(find "$generator" -type l)" ]
}

[ "$mode" = web ] || generate_web
(build) || die 1 'build failed; nothing was uploaded'
assemble
assemble_generator || die 1 'generator packaging failed; nothing was uploaded'
release_complete "$stage" || die 1 'staged release is incomplete; nothing was uploaded'
remote_ssh -- "$host" "test ! -e $remote" ||
	die 1 "release $id already exists on $host or the host is unreachable; nothing was uploaded"
# An older activation would never create the live-web link Caddy now serves.
remote_ssh -- "$host" 'grep -q prepare_live_web /usr/local/sbin/saefora-activate' ||
	die 1 "$host cannot activate this release; run provision-vps.sh there first. Nothing was uploaded"
rsync -rlt -e "ssh $ssh_options" -- "$stage/" "$host:$remote/" ||
	die 1 "upload failed; the live release is unchanged and $remote may hold a partial copy"
say "uploaded release $id; activating"
remote_ssh -- "$host" "sudo -n /usr/local/sbin/saefora-activate $id"
