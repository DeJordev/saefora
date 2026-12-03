#!/bin/sh
# Behavioural test for the operator side of a deployment, deploy.sh.
# Deterministic doubles replace go, ssh and rsync: go writes a stub for each
# `-o` output, rsync copies the staged release into $WORK/uploaded, and every
# double appends "<name> <args>" to $WORK/calls.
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
cat >"$bin/ssh" <<'EOF'
#!/bin/sh
printf 'ssh %s\n' "$*" >>"$WORK/calls"
case "$*" in
*'test ! -e'*) exit "${SSH_EXISTS_EXIT:-0}" ;;
*activate.sh*) exit "${SSH_ACTIVATE_EXIT:-0}" ;;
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
chmod +x "$bin/go" "$bin/ssh" "$bin/rsync"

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

# A complete release is built for Linux, uploaded once and activated.
run 0 "$deploy" --host operator@vps --web "$web" --release-id "$id"
for tool in api worker admin; do
	called "go build -trimpath -o " "build $tool"
	called "/bin/$tool ./cmd/$tool GOOS=linux GOARCH=amd64 CGO_ENABLED=0" "build $tool for linux/amd64"
done
called '/bin/goose github.com/pressly/goose/v3/cmd/goose GOOS=linux' 'build goose'
called '-modfile=tools/caddy/go.mod -o ' 'build the pinned caddy'
called "ssh -- operator@vps test ! -e /opt/saefora/releases/$id" 'refuse an existing release'
called "rsync -rlt --rsync-path=sudo -n rsync -e ssh -- " 'upload'
called "operator@vps:/opt/saefora/releases/$id/" 'upload target'
called "ssh -- operator@vps sudo -n /opt/saefora/releases/$id/deploy/scripts/activate.sh $id" 'activate'
before 'test ! -e' 'rsync' 'check before upload'
before 'rsync' 'activate.sh' 'upload before activation'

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
for file in deploy/scripts/activate.sh deploy/scripts/rollback.sh deploy/systemd/notify-failure.sh \
	deploy/backup/vps-export-backup.sh deploy/backup/restore-backup.sh; do
	[ -x "$uploaded/$file" ] || fail "release lacks executable $file"
done
[ -f "$uploaded/deploy/scripts/host-release.sh" ] || fail 'release lacks host-release.sh'
[ ! -e "$uploaded/web/stray.txt" ] || fail 'release carries files outside public, artifacts and errors'

run 0 GOARCH=arm64 "$deploy" --host operator@vps --web "$web" --release-id "$id"
called './cmd/api GOOS=linux GOARCH=arm64' 'GOARCH selects the target'

# The default release id is a UTC timestamp and the commit.
run 0 "$deploy" --host operator@vps --web "$web"
grep -E -q 'activate\.sh [0-9]{8}T[0-9]{6}Z-[0-9a-f]{12}$' "$work/calls" || fail 'default release id'

# Invalid invocations stop before building.
run 2 "$deploy" --web "$web"
not_called go 'missing host'
run 2 "$deploy" --host -oProxyCommand=x --web "$web"
not_called go 'host that is an ssh option'
run 2 "$deploy" --host operator@vps --web "$web" --release-id ../x
not_called go 'release id with a path'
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
if grep -q 'activate.sh' "$work/calls"; then fail 'activated after a failed upload'; fi

# The activation outcome is the deployment outcome.
run 1 SSH_ACTIVATE_EXIT=1 "$deploy" --host operator@vps --web "$web" --release-id "$id"

if [ "$failures" -ne 0 ]; then
	printf 'deploy: %d check(s) failed\n' "$failures" >&2
	exit 1
fi
echo 'deploy: all checks passed'
