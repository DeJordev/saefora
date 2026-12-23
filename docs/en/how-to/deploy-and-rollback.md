# Deploy and roll back a release

[Galego](../../how-to/deploy-and-rollback.md)

Deployment builds everything on your workstation and ships a new release to production with a single command: the server builds nothing and never reaches the npm registry. Node.js is used there only for the [nightly regeneration](#nightly-web-regeneration). This guide assumes a server prepared with the [server runbook](operate-servers.md).

## Requirements

On your workstation:

- A checkout at the commit to deploy, Go, Node.js with `web` dependencies (`npm --prefix web ci`), and `rsync`.
- OpenSSH 10 or newer, the `saefora_deploy` private key, and the server's host key already in `known_hosts` (an unknown host key aborts the connection).

On the server, everything installed by [`provision-vps.sh`](../../../deploy/bootstrap/provision-vps.sh): `/opt/saefora/releases/` (`root:saefora_deploy`, mode `1775`), `/usr/local/sbin/saefora-activate` and its `sudo` rule, the `systemd` units, `/etc/saefora/saefora.env` with a plain database name and username in `DATABASE_URL`, `rsync`, and PostgreSQL reachable by `postgres` over *peer* authentication.

Every SSH connection during deployment requires hybrid post-quantum key exchange (`mlkem768x25519-sha256` or `sntrup761x25519-sha512@openssh.com`), authenticated encryption (`chacha20-poly1305` or `aes256-gcm`), and SHA-2 *encrypt-then-MAC*.

## Private configuration

You can place the target host and SSH identity in an env file outside the repository and pass it with `--env-file`. It is parsed line by line as plain data: only blank lines, `#` comments, and unquoted `KEY=value` entries are allowed; anything else fails before building.

| Key | Purpose |
|---|---|
| `SAEFORA_DEPLOY_HOST` | SSH target, `saefora_deploy@server`. |
| `SAEFORA_DEPLOY_SSH_PORT` | Server SSH port (default `22`). |
| `SAEFORA_DEPLOY_SSH_KEY` | Absolute path to the `saefora_deploy` private key. |
| `SAEFORA_DEPLOY_KNOWN_HOSTS` | Absolute path to `known_hosts` containing the server host key. |
| `SAEFORA_DEPLOY_TUNNEL_PORT` | Local port for the `--auto-web` tunnel (default `18080`). |
| `SAEFORA_SITE_ORIGIN` | Public origin for `robots.txt` and `sitemap.xml`. |

Paths cannot contain spaces. `--host` overrides the file.

## 1. Choose the web source

Every release bundles a build of the route pages. Pass exactly one of these flags:

- `--cold-start`: for the first deploy, before an API exists. Builds the site with an empty catalog (`build:routes --empty-catalog`) without calling any API.
- `--auto-web`: for routine deploys. Opens a temporary SSH tunnel from the local port to `127.0.0.1:8080` on the server (the only destination `saefora_deploy` may forward), generates the pages against production, and closes the tunnel afterward even on failure.
- `--web <directory>`: a pre-built directory, such as `"$ROUTE_PAGES_DIR/current"` after `npm --prefix web run build:routes -- --api-base <local API> --output "$ROUTE_PAGES_DIR"`.

`--cold-start` and `--auto-web` build into a temporary directory deleted on exit. See [generate static route pages](generate-route-pages.md) for generation details and leak checks.

## 2. Deploy

```sh
deploy/scripts/deploy.sh --env-file "$SAEFORA_DEPLOY_ENV" --auto-web
```

`SAEFORA_DEPLOY_ENV` points to your private file; without it, pass `--host saefora_deploy@server`. The script builds the web site first, then cross-compiles `api`, `worker`, `admin`, `goose`, and the pinned Caddy for `linux/amd64` (override with `GOARCH`), bundles the Caddy config, failure notifier, backup/restore scripts, migrations, web output, and the generator (`generator/`: the web sources with their production dependencies installed for `linux` and the chosen architecture), and uploads everything in one `rsync` without `sudo` to `/opt/saefora/releases/<id>/`. The default ID combines the UTC timestamp and commit (`20261203T101500Z-0123456789ab`); use `--release-id` to set it explicitly. Existing release IDs are never overwritten.

Next, it runs `sudo -n /usr/local/sbin/saefora-activate <id>` on the server, invoking the root-installed copy of [`activate.sh`](../../../deploy/scripts/activate.sh), which:

1. Rejects the release if it contains symlinks or anything other than regular files and directories. Transfers ownership to root (non-writable by others) and checks completeness.
2. Validates Caddy as `saefora-caddy` and checks pending migrations as `saefora` (no uploaded binary runs as root). If migrations are pending, writes a database dump to `/var/backups/saefora/pre-deploy/`.
3. Stops the API, applies pending migrations as `saefora`, atomically swaps the `current` symlink to the new release, and starts the API and Caddy.
4. Waits up to about 60 seconds for `/api/v1/health/ready` to return `ready`.

Success exits `0` and prints `activated <id>`. During cutover, the API is down for a few seconds and monitoring may notice; a timer overlapping cutover can fail and alert via Telegram, then succeed on the next run since jobs are idempotent.

Before uploading it checks that the installed `saefora-activate` supports regeneration; if not, rerun [`provision-vps.sh`](../../../deploy/bootstrap/provision-vps.sh) on the server. On activation each release gets its own web state in `/var/lib/saefora-web/<id>/`, starting on the deployed web; only the active and previous releases keep theirs.

## Nightly web regeneration

`saefora-web-regenerate.timer` (03:00 UTC) runs [`regenerate.sh`](../../../deploy/scripts/regenerate.sh) as `saefora-web`, with no secrets, database access, or network beyond loopback. It generates the pages from the local API with the live release's code and switches the web atomically; on failure the previous pages stay live and a Telegram alert is sent. It keeps the active and previous generations, does not run during a deployment, and a deployment stops it before the cutover.

`provision-vps.sh` installs SHA-256-verified Node.js 24.19.0 at `/opt/saefora/node` and creates the public IndexNow verification file at `/etc/saefora/indexnow/<key>.txt`. Leave `SAEFORA_INDEXNOW_DIR` unset in `caddy.env`: it only changes where Caddy looks for the key, while provisioning and the notifier keep using `/etc/saefora/indexnow`. On a server provisioned before these steps existed, rerun `provision-vps.sh`, deploy, and enable the timer with `sudo systemctl enable --now saefora-web-regenerate.timer`. After each successful regeneration, `saefora-indexnow.service` runs via `OnSuccess=` as `saefora-web` (no secrets or database access, outbound HTTPS enabled), fingerprints the public HTML of every sitemap URL (ignoring `buildId` and rotated publication tokens), and submits only added, changed, or deleted URLs for `https://saefora.com`. Accepted state (`200` or `202`) persists in `/var/lib/saefora-indexnow/state.json`; any other response is logged and retried the next night without affecting the live site.

## When something fails

| Failure stage | Final state | Next action |
|---|---|---|
| Tunnel, web build, compile, check, or upload | Active release and services are untouched. An interrupted upload leaves only an unlinked directory in `releases/`. | Fix the cause and retry; the next attempt uses a new ID. |
| Caddy validation or migration status check | Nothing active changed. | See [diagnose migrations](#diagnose-migrations). |
| Failed migrations | Previous release stays active with the API restarted. The database may be partially migrated. | Follow the restore command printed by the script. |
| Readiness without migrations | Automatic rollback to the previous release and readiness recheck: `rolled back to <id>`. | Inspect the new release; production stays on the previous one. |
| Readiness with migrations | New release stays active because the schema changed, and the script prints the restore command. | Decide whether to restore using the next section. |

Readiness does not depend on MeteoSIX, so an upstream outage never triggers a false rollback. Freshness monitoring and `worker forecast sync` alerts cover that; see [monitor production](monitor-production.md).

## Restore the database after a migration

Restoring discards everything written since the pre-deploy dump, so it never happens automatically. `activate.sh` prints the exact command; an administrator runs it on the server (not `saefora_deploy`). It invokes the root-installed copy of [`rollback.sh`](../../../deploy/scripts/rollback.sh) (`/usr/local/sbin/saefora-rollback`) alongside [`host-release.sh`](../../../deploy/scripts/host-release.sh) in `/usr/local/lib/saefora/`:

```sh
sudo /usr/local/sbin/saefora-rollback \
  --confirm-db-restore \
  --dump /var/backups/saefora/pre-deploy/<timestamp>-<new>.dump \
  --release <previous>
```

Pass an absolute path for the dump. The script stops the API, drops and recreates the database as `postgres`, restores inside one transaction, points `current` back to the given release, and waits for readiness. If restore fails, the database is left empty and the API stopped: restore the latest backup as described in [back up and restore the database](backup-and-restore.md).

## Diagnose migrations

`activate.sh` suppresses `goose status` output to avoid leaking connection details and only prints `cannot read the migration status`. To see the actual reason on the server (without pasting output publicly), run the release's `goose` binary as `saefora`, never as root:

```sh
sudo sh -c 'release=/opt/saefora/releases/<id>
  GOOSE_DRIVER=postgres \
  GOOSE_DBSTRING="$(sed -n "s/^DATABASE_URL=//p" /etc/saefora/saefora.env | tail -n 1)" \
  runuser -u saefora -- "$release/bin/goose" -dir "$release/db/migrations" status'
```

## Return to an earlier release without touching the database

This is safe only when the target release expects the exact same schema version as the active one (the API stays unready on a schema mismatch). When there are no migrations in between, redeploy the previous commit with the normal deploy command: it creates a new release and preserves every cutover check.

## Cleanup

No script deletes old releases, partial uploads, or pre-deploy dumps. Keep them while you might need to roll back, then remove them manually—never remove the release pointed to by `current`:

```sh
readlink /opt/saefora/current
ls -1t /opt/saefora/releases/ /var/backups/saefora/pre-deploy/
```

Back to [how-to guides](README.md).
