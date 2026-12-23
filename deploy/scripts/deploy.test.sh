#!/bin/sh
# Behavioural test for the operator side of a deployment, deploy.sh.
# Deterministic doubles replace go, npm, ssh and rsync: go writes a stub for
# each `-o` output, npm writes a minimal route pages release where
# build:routes was told to, rsync copies the staged release into
# $WORK/uploaded, and every double appends "<name> <args>" to $WORK/calls.
set -eu

scripts="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

bin="$work/bin"
mkdir -p "$bin"
cat >"$bin/go" <<'EOF'
#!/bin/sh
printf 'go %s GOOS=%s GOARCH=%s CGO_ENABLED=%s\n' "$*" "${GOOS:-}" "${GOARCH:-}" "${CGO_ENABLED:-}" >>"$WORK/calls"
case "$*" in *"${GO_FAIL:-never}"*) exit 1 ;; esac
while [ "$#" -gt 0 ]; do
	if [ "$1" = -o ]; then
		printf '#!/bin/sh\n' >"$2"
		chmod 0755 "$2"
	fi
	shift
done
EOF
cat >"$bin/npm" <<'EOF'
#!/bin/sh
printf 'npm %s SAEFORA_SITE_ORIGIN=%s\n' "$*" "${SAEFORA_SITE_ORIGIN:-}" >>"$WORK/calls"
[ -z "${NPM_SIGNAL_DEPLOY:-}" ] || kill -s "$NPM_SIGNAL_DEPLOY" "$PPID"
[ "${NPM_EXIT:-0}" -eq 0 ] || exit "$NPM_EXIT"
if [ "$1" = ci ]; then
	mkdir -p node_modules/pkg node_modules/.bin
	: >node_modules/pkg/index.js
	ln -s ../pkg/index.js node_modules/.bin/pkg
	exit "${NPM_CI_EXIT:-0}"
fi
while [ "$1" != --output ]; do shift; done
mkdir -p "$2/releases/r/public" "$2/releases/r/artifacts/shell" "$2/releases/r/errors"
printf 'generated\n' >"$2/releases/r/public/index.html"
ln -s releases/r "$2/current"
EOF
cat >"$bin/ssh" <<'EOF'
#!/bin/sh
printf 'ssh %s\n' "$*" >>"$WORK/calls"
case "$*" in
*' -O exit '*) exit 0 ;;
*' -L '*) exit "${SSH_TUNNEL_EXIT:-0}" ;;
*'grep -q prepare_live_web'*) exit "${SSH_HOST_EXIT:-0}" ;;
*'test ! -e'*) exit "${SSH_EXISTS_EXIT:-0}" ;;
*saefora-activate*) exit "${SSH_ACTIVATE_EXIT:-0}" ;;
esac
exit 99
EOF
cat >"$bin/rsync" <<'EOF'
#!/bin/sh
printf 'rsync %s\n' "$*" >>"$WORK/calls"
[ "${RSYNC_EXIT:-0}" -eq 0 ] || exit "$RSYNC_EXIT"
while [ "$1" != -- ]; do shift; done
rm -rf "$WORK/uploaded"
mkdir "$WORK/uploaded"
cp -R "$2." "$WORK/uploaded/"
EOF
chmod +x "$bin/go" "$bin/npm" "$bin/ssh" "$bin/rsync"

web="$work/route-pages/releases/r1"
mkdir -p "$web/public" "$web/artifacts/shell" "$web/errors"
printf 'index\n' >"$web/public/index.html"
printf 'shell\n' >"$web/artifacts/shell/index.html"
printf '404\n' >"$web/errors/404.html"
printf 'not part of a release\n' >"$web/stray.txt"
id='20261202T120000Z-abc123'
failures=0

fail() {
	printf 'FAIL: %s\n' "$1" >&2
	failures=$((failures + 1))
}

# run <expected-exit> [VAR=value...] <args...>: deploy.sh with the doubles.
run() {
	expected="$1"
	shift
	rm -rf "$work/calls" "$work/uploaded" "$work/tmp"
	mkdir "$work/tmp"
	: >"$work/calls"
	status=0
	env PATH="$bin:/usr/bin:/bin" WORK="$work" TMPDIR="$work/tmp" "$@" >"$work/out" 2>"$work/err" || status=$?
	[ "$status" -eq "$expected" ] || fail "exit $status, want $expected for: $*"
	[ -z "$(ls -A "$work/tmp")" ] || fail "staging left behind: $*"
}

called() {
	grep -F -q -- "$1" "$work/calls" || fail "not called '$1': $2"
}

not_called() {
	if grep -q -- "^$1" "$work/calls"; then fail "called $1: $2"; fi
}

before() {
	first="$(grep -n -F -- "$1" "$work/calls" | head -n 1 | cut -d: -f1)"
	second="$(grep -n -F -- "$2" "$work/calls" | head -n 1 | cut -d: -f1)"
	if [ -z "$first" ] || [ -z "$second" ] || [ "$first" -ge "$second" ]; then
		fail "'$1' does not precede '$2': $3"
	fi
}

deploy="$scripts/deploy.sh"
pqc='-o KexAlgorithms=mlkem768x25519-sha256,sntrup761x25519-sha512@openssh.com'
pqc="$pqc -o Ciphers=chacha20-poly1305@openssh.com,aes256-gcm@openssh.com"
pqc="$pqc -o MACs=hmac-sha2-512-etm@openssh.com,hmac-sha2-256-etm@openssh.com"
strict="-o BatchMode=yes -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes $pqc"

# A complete release is built for Linux, uploaded once without sudo over PQC
# SSH and activated through the installed root-owned command.
run 0 "$deploy" --host operator@vps --web "$web" --release-id "$id"
for tool in api worker admin; do
	called "go build -trimpath -o " "build $tool"
	called "/bin/$tool ./cmd/$tool GOOS=linux GOARCH=amd64 CGO_ENABLED=0" "build $tool for linux/amd64"
done
called 'go build -trimpath -tags no_sqlite3 -o ' 'build goose without sqlite3'
called '/bin/goose github.com/pressly/goose/v3/cmd/goose GOOS=linux' 'build goose'
called '-modfile=tools/caddy/go.mod -o ' 'build the pinned caddy'
called "ssh $strict -p 22 -- operator@vps test ! -e /opt/saefora/releases/$id" 'refuse an existing release over PQC SSH'
called "rsync -rlt -e ssh $strict -p 22 -- " 'upload over PQC SSH'
called "operator@vps:/opt/saefora/releases/$id/" 'upload target'
called "ssh $strict -p 22 -- operator@vps sudo -n /usr/local/sbin/saefora-activate $id" 'activate through the installed command'
if grep -q -- '--rsync-path' "$work/calls"; then fail 'upload runs rsync through sudo'; fi
if grep -q -- 'deploy/scripts/activate.sh' "$work/calls"; then fail 'runs the uploaded activate.sh'; fi
if grep -q 'build:routes' "$work/calls"; then fail 'an explicit web release was generated again'; fi
called 'npm ci --omit=dev --ignore-scripts --os=linux --cpu=x64 --libc=glibc' 'generator dependencies for the VPS'
for file in generator/scripts/build-routes.mjs generator/nuxt.config.ts generator/package-lock.json \
	generator/node_modules/pkg/index.js deploy/scripts/regenerate.sh; do
	[ -f "$work/uploaded/$file" ] || fail "release lacks $file"
done
[ -z "$(find "$work/uploaded" -type l)" ] || fail 'release carries links, which activation refuses'
[ -z "$(find "$work/uploaded/generator" -name '*.test.mjs')" ] || fail 'release carries generator tests'
before 'test ! -e' 'rsync' 'check before upload'
before 'rsync' 'sudo -n /usr/local/sbin/saefora-activate' 'upload before activation'

uploaded="$work/uploaded"
(
	program=deploy-test
	. "$scripts/host-release.sh"
	release_complete "$uploaded"
) || fail 'uploaded release is incomplete for activation'
for file in deploy/caddy/Caddyfile deploy/caddy/route-guard.caddy deploy/caddy/route-errors.caddy \
	db/migrations/00001_platform.sql web/public/index.html web/artifacts/shell/index.html web/errors/404.html; do
	[ -f "$uploaded/$file" ] || fail "release lacks $file"
done
for file in deploy/scripts/activate.sh deploy/scripts/rollback.sh deploy/scripts/regenerate.sh deploy/scripts/notify-indexnow.sh \
	deploy/systemd/notify-failure.sh deploy/backup/vps-export-backup.sh deploy/backup/restore-backup.sh; do
	[ -x "$uploaded/$file" ] || fail "release lacks executable $file"
done
[ -f "$uploaded/deploy/scripts/host-release.sh" ] || fail 'release lacks host-release.sh'
[ ! -e "$uploaded/web/stray.txt" ] || fail 'release carries files outside public, artifacts and errors'

run 0 GOARCH=arm64 "$deploy" --host operator@vps --web "$web" --release-id "$id"
called './cmd/api GOOS=linux GOARCH=arm64' 'GOARCH selects the target'
called '--cpu=arm64 ' 'GOARCH selects the generator dependencies'
run 1 NPM_CI_EXIT=1 "$deploy" --host operator@vps --web "$web" --release-id "$id"
not_called rsync 'failed generator install'
run 1 SSH_HOST_EXIT=1 "$deploy" --host operator@vps --web "$web" --release-id "$id"
not_called rsync 'host without regeneration support'

# The default release id is a UTC timestamp and the commit.
run 0 "$deploy" --host operator@vps --web "$web"
grep -E -q 'saefora-activate [0-9]{8}T[0-9]{6}Z-[0-9a-f]{12}$' "$work/calls" || fail 'default release id'

# An operator env file supplies the target and the SSH identity; flags win.
mkdir -p "$work/ops"
key="$work/ops/id_deploy"
: >"$key"
{
	echo '# private deploy inventory'
	echo 'SAEFORA_DEPLOY_HOST=saefora_deploy@vps.example'
	echo ''
	echo 'SAEFORA_DEPLOY_SSH_PORT=2222'
	echo "SAEFORA_DEPLOY_SSH_KEY=$key"
	echo "SAEFORA_DEPLOY_KNOWN_HOSTS=$work/ops/known_hosts"
	echo 'SAEFORA_DEPLOY_TUNNEL_PORT=18181'
	echo 'SAEFORA_SITE_ORIGIN=https://staging.example.org'
} >"$work/ops/deploy.env"
identity="-p 2222 -i $key -o UserKnownHostsFile=$work/ops/known_hosts"
run 0 "$deploy" --env-file "$work/ops/deploy.env" --web "$web" --release-id "$id"
called "ssh $strict $identity -- saefora_deploy@vps.example test ! -e" 'env file target and identity'
called "rsync -rlt -e ssh $strict $identity -- " 'env file identity for the upload'
called "saefora_deploy@vps.example:/opt/saefora/releases/$id/" 'env file upload target'
run 0 "$deploy" --env-file "$work/ops/deploy.env" --host other@vps --web "$web" --release-id "$id"
called ' -- other@vps sudo -n /usr/local/sbin/saefora-activate' 'a flag overrides the env file'

# An env file is data: anything but known assignments is refused unread.
for line in 'SAEFORA_DEPLOY_HOST=x; touch pwned' 'PATH=/tmp' 'export SAEFORA_DEPLOY_HOST=a@b' \
	'SAEFORA_DEPLOY_SSH_PORT=70000' 'SAEFORA_DEPLOY_SSH_PORT=022' 'SAEFORA_DEPLOY_SSH_KEY=/no such/key' \
	'SAEFORA_DEPLOY_KNOWN_HOSTS=relative/known_hosts' 'SAEFORA_DEPLOY_TUNNEL_PORT=0'; do
	printf '%s\n' "$line" >"$work/ops/bad.env"
	run 2 "$deploy" --env-file "$work/ops/bad.env" --host operator@vps --web "$web"
	not_called go "env file line: $line"
	not_called ssh "env file line: $line"
done
[ ! -e pwned ] && [ ! -e "$work/pwned" ] || fail 'env file was executed'
run 2 "$deploy" --env-file "$work/ops/missing.env" --host operator@vps --web "$web"
not_called go 'missing env file'

# Exactly one web source.
run 2 "$deploy" --host operator@vps
not_called go 'no web source'
run 2 "$deploy" --host operator@vps --web "$web" --cold-start
not_called go 'web release and cold start'
run 2 "$deploy" --host operator@vps --cold-start --auto-web
not_called go 'cold start and auto web'

# A cold start generates an empty catalogue without any API or tunnel.
run 0 "$deploy" --host operator@vps --cold-start --release-id "$id"
called '/web run build:routes -- --empty-catalog --output ' 'cold start generates an empty catalogue'
if grep -q -- ' -L ' "$work/calls"; then fail 'cold start opened a tunnel'; fi
if grep -q -- '--api-base' "$work/calls"; then fail 'cold start used an API'; fi
grep -q generated "$work/uploaded/web/public/index.html" 2>/dev/null || fail 'cold start did not upload the generated release'
before 'build:routes' 'go build' 'generate before the long build'
before 'build:routes' 'rsync' 'generate before upload'

# Auto web generates through an ephemeral tunnel to the API loopback port.
run 0 "$deploy" --env-file "$work/ops/deploy.env" --auto-web --release-id "$id"
called "ssh $strict $identity -o ExitOnForwardFailure=yes -f -N -M -S " 'tunnel over PQC SSH as a control master'
called ' -L 18181:127.0.0.1:8080 -- saefora_deploy@vps.example' 'tunnel to the API loopback'
called '/web run build:routes -- --api-base http://127.0.0.1:18181 --output ' 'generate through the tunnel'
called 'SAEFORA_SITE_ORIGIN=https://staging.example.org' 'site origin from the env file'
called ' -O exit -- saefora_deploy@vps.example' 'close the tunnel'
before ' -L ' 'build:routes' 'tunnel before generation'
before 'build:routes' ' -O exit' 'generation before closing the tunnel'
before ' -O exit' 'rsync' 'tunnel closed before the upload'

run 0 "$deploy" --host operator@vps --auto-web --release-id "$id"
called ' -L 18080:127.0.0.1:8080 -- operator@vps' 'default local tunnel port'

run 1 NPM_EXIT=1 "$deploy" --env-file "$work/ops/deploy.env" --auto-web --release-id "$id"
called ' -O exit -- saefora_deploy@vps.example' 'close the tunnel after a failed generation'
not_called go 'failed generation'
not_called rsync 'failed generation'

# An interrupted or terminated deployment still closes the tunnel.
run 130 NPM_SIGNAL_DEPLOY=INT "$deploy" --env-file "$work/ops/deploy.env" --auto-web --release-id "$id"
called ' -O exit -- saefora_deploy@vps.example' 'close the tunnel after an interrupt'
not_called rsync 'interrupted generation'
run 143 NPM_SIGNAL_DEPLOY=TERM "$deploy" --env-file "$work/ops/deploy.env" --auto-web --release-id "$id"
called ' -O exit -- saefora_deploy@vps.example' 'close the tunnel after termination'
not_called rsync 'terminated generation'

run 1 SSH_TUNNEL_EXIT=255 "$deploy" --env-file "$work/ops/deploy.env" --auto-web --release-id "$id"
not_called npm 'tunnel that did not open'
not_called rsync 'tunnel that did not open'

# Invalid invocations stop before building.
run 2 "$deploy" --web "$web"
not_called go 'missing host'
run 2 "$deploy" --host -oProxyCommand=x --web "$web"
not_called go 'host that is an ssh option'
run 2 "$deploy" --host operator@vps --web "$web" --release-id ../x
not_called go 'release id with a path'
run 2 "$deploy" --host operator@vps --web "$web" --unknown x
not_called go 'unknown option'
rm -r "$web/errors"
run 2 "$deploy" --host operator@vps --web "$web"
not_called go 'web release without errors'
mkdir "$web/errors"
printf '404\n' >"$web/errors/404.html"

# Failures before the upload completes never activate anything.
run 1 GO_FAIL=./cmd/worker "$deploy" --host operator@vps --web "$web" --release-id "$id"
not_called ssh 'failed build'
not_called rsync 'failed build'

run 1 SSH_EXISTS_EXIT=1 "$deploy" --host operator@vps --web "$web" --release-id "$id"
not_called rsync 'existing release'
grep -F -q "$id" "$work/err" || fail 'existing release is not named'

run 1 RSYNC_EXIT=23 "$deploy" --host operator@vps --web "$web" --release-id "$id"
if grep -q 'sudo -n' "$work/calls"; then fail 'activated after a failed upload'; fi

# The activation outcome is the deployment outcome.
run 1 SSH_ACTIVATE_EXIT=1 "$deploy" --host operator@vps --web "$web" --release-id "$id"

if [ "$failures" -ne 0 ]; then
	printf 'deploy: %d check(s) failed\n' "$failures" >&2
	exit 1
fi
echo 'deploy: all checks passed'
