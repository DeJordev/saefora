# Back up and restore the database

[Galego](../../how-to/backup-and-restore.md)

Production backups are pulled from the external backup host: it opens an outbound SSH connection to a restricted account on the server that can only emit a PostgreSQL dump, then stores it encrypted in Restic. Production holds no credentials for the backup host. Initial setup lives in the [server runbook](operate-servers.md).

## How it works

| Piece | Location | Role |
|---|---|---|
| [`vps-export-backup.sh`](../../../deploy/backup/vps-export-backup.sh) | Server, installed by root at `/usr/local/sbin/saefora-vps-export-backup` | Forced command for `saefora_backup`: streams `pg_dump --format=custom` of `saefora`. Rejects any requested command or argument before touching the database. |
| [`authorized_keys.example`](../../../deploy/backup/authorized_keys.example) | Server | Restricts the backup host's key to that command, with no PTY, forwarding, or rc files. |
| [`pull-backup.sh`](../../../deploy/backup/pull-backup.sh) | External backup host | Stores the dump in Restic, applies retention, and verifies the repository. |
| [`saefora-backup-pull.timer`](../../../deploy/backup/saefora-backup-pull.timer) | External backup host | Runs daily at 04:30 UTC (after the 03:30 prune); catches up on a missed run. |
| [`restore-backup.sh`](../../../deploy/backup/restore-backup.sh) | Target server, inside active release | Restores a dump into a new database and verifies the schema version. |

Each run has three stages and stops at the first failure:

1. **Snapshot**: `restic backup --stdin-from-command` tagged `saefora` with filename `saefora.dump`. Restic saves a snapshot only if SSH succeeds, so an interrupted transfer never leaves a partial backup.
2. **Retention**: `restic forget --prune` keeps 7 daily, 5 weekly, and 12 monthly snapshots.
3. **Verification**: `restic check`.

Restic encrypts the repository with AES-256-CTR and Poly1305-AES using a key derived with `scrypt` (256-bit symmetric, no public key). See the full inventory under [cryptography](operate-servers.md#cryptography).

SSH accepts only the hybrid post-quantum key exchanges `mlkem768x25519-sha256` and `sntrup761x25519-sha512@openssh.com`: if the server offers neither, the backup fails at `ssh-export` rather than falling back to a classic exchange. Set the server's SSH port via `SAEFORA_BACKUP_SSH_PORT` (default `22`) in the env file copied from [`backup.env.example`](../../../deploy/env/backup.env.example).

Any failure sends one Telegram alert naming the stage (`ssh-export`, `snapshot`, `retention`, `verification`, or `configuration`), without the repository password or bot token.

## Run and inspect a backup

On the external backup host:

```sh
sudo systemctl start saefora-backup-pull.service
journalctl -u saefora-backup-pull.service -n 50
systemctl list-timers saefora-backup-pull.timer
```

To list snapshots with `/etc/saefora/backup.env` loaded as `saefora_backup`:

```sh
restic snapshots --tag saefora
```

## Extract a dump

On the external backup host, dump the latest snapshot or a specific snapshot ID:

```sh
restic dump --tag saefora latest saefora.dump > saefora.dump
restic dump <snapshot> saefora.dump > saefora.dump
```

The dump contains production data: transfer it over SSH, keep permissions at `0600`, and delete it when finished.

## Restore into a new database

`restore-backup.sh` never overwrites: it fails if the target database already exists. Run it as root on the target PostgreSQL server from the active release:

```sh
sudo /opt/saefora/current/deploy/backup/restore-backup.sh \
  --confirm-restore --dump /absolute/path/to/saefora.dump \
  --database saefora_restore --owner saefora
```

It checks that the dump is readable, creates the database as `postgres` with the given owner (which must exist), restores inside a single transaction, and compares the latest applied migration against `db/migrations` in the release (override with `--migrations`). Success prints `schema version <n> matches the release`. On a mismatch, it exits `1` and keeps the restored database for inspection.

## Replace the live database

Replacing the production database loses everything written after the backup. It is a manual operator decision performed in this order:

1. Stop the API and timers:

   ```sh
   sudo systemctl stop saefora-api.service saefora-forecast-sync.timer \
     saefora-observations-sync.timer saefora-forecast-prune.timer \
     saefora-route-reconcile.timer saefora-web-regenerate.timer
   ```

2. Set the current database aside without dropping it, as `postgres`:

   ```sh
   sudo runuser -u postgres -- psql -c 'ALTER DATABASE saefora RENAME TO saefora_replaced'
   ```

3. Restore with `--database saefora --owner saefora` as shown above.
4. Start the API, check readiness, and restart the timers:

   ```sh
   sudo systemctl start saefora-api.service
   curl -fsS http://127.0.0.1:8080/api/v1/health/ready
   sudo systemctl start saefora-forecast-sync.timer saefora-observations-sync.timer \
     saefora-forecast-prune.timer saefora-route-reconcile.timer \
     saefora-web-regenerate.timer
   ```

5. Once production is healthy, drop `saefora_replaced`.

To roll back after a deploy that ran migrations, use the pre-deploy dump and `rollback.sh`; see [deploy and rollback](deploy-and-rollback.md#restore-the-database-after-a-migration).

Back to [how-to guides](README.md).
