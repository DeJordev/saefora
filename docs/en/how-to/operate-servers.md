# Set up and maintain servers

[Galego](../../how-to/operate-servers.md)

This runbook covers provisioning the production server and the external backup host (which also runs external monitoring) from scratch, plus routine checks. The production server is prepared by a script run locally on it; the remaining steps are manual. No repository script connects to a server except [deploy](deploy-and-rollback.md) and [backup](backup-and-restore.md). Real values (hosts, keys, passwords, chat IDs) live only on the servers, never in the repository.

| Host | Contents |
|---|---|
| Production | PostgreSQL 18 with PostGIS 3.7, pinned Caddy, Go binaries, static web releases, `systemd` timers, and `nftables`. Node.js only for the nightly web regeneration. |
| External backup | Restic, daily backup pull, and Uptime Kuma. |

## Before reprovisioning an existing server

Reinstalling or wiping a live server is destructive. Do not run any destructive command until you complete these three steps:

1. **Inventory.** Save the output of these commands off the server:

   ```sh
   systemctl list-units --type=service --state=running
   systemctl list-timers --all
   sudo ss -tlnp
   sudo crontab -l; ls /etc/cron.d
   getent passwd | awk -F: '$3 >= 1000'
   sudo runuser -u postgres -- psql -l
   sudo nft list ruleset
   df -h
   ```

   Note which services, databases, data directories, and scheduled jobs do not belong to Sae Fora and decide how to handle each one.

2. **Verified backup.** Take a fresh backup of everything you plan to keep and restore it somewhere else. For the Sae Fora database, run the backup pull and the [restore drill](#quarterly-restore-drill). An untested backup does not count.

3. **Explicit confirmation.** Write down what will be erased and which backup protects it. Wait for the responsible operator to confirm that list before running any destructive step.

## Set up the production server

Start from a clean Debian 13 (`trixie`) host with an admin user who signs in over SSH with an `ed25519` key and has `sudo`. [`provision-vps.sh`](../../../deploy/bootstrap/provision-vps.sh) configures and hardens it; running it a second time changes nothing.

### Before running it

On your workstation, generate the deploy key outside the repository and upload the config tree and public key:

```sh
ssh-keygen -t ed25519 -C saefora-deploy -f ~/.ssh/saefora_deploy_ed25519
rsync -r deploy/ "$SAEFORA_ADMIN:saefora-deploy/"
scp ~/.ssh/saefora_deploy_ed25519.pub "$SAEFORA_ADMIN:saefora-deploy/deploy.pub"
```

Upload the public key from the [external backup host](#set-up-the-external-backup-host) as `backup.pub` the same way. If you do not have it yet, omit `--backup-key` and rerun the script once you do. If SSH will not listen on port 22, update `Port` in [`10-saefora-hardening.conf`](../../../deploy/sshd/10-saefora-hardening.conf) and `ssh_port` in [`saefora.nft`](../../../deploy/nftables/saefora.nft) first.

### Run the script

Keep a second SSH session open and run on the server:

```sh
sudo sh ~/saefora-deploy/bootstrap/provision-vps.sh --admin "$USER" \
  --deploy-key ~/saefora-deploy/deploy.pub --backup-key ~/saefora-deploy/backup.pub
```

Before changing anything, the script checks that the host runs Debian 13, that you are root, that the CPU is `x86_64` or `arm64`, that the admin already has an authorized `ed25519` key, and that each key file holds exactly one `ed25519` key (the only type `sshd` accepts afterward). If any check fails, it exits `2` without touching the host. It then:

1. Installs `rsync`, `curl`, `sudo`, `nftables`, `unattended-upgrades`, `systemd-timesyncd`, and `xz-utils` from Debian, plus PostgreSQL 18 and PostGIS from the official PGDG repository.
2. Synchronizes the clock in UTC and applies kernel hardening ([`sysctl`](../../../deploy/sysctl/90-saefora-hardening.conf)) and [unattended security upgrades](../../../deploy/apt/50unattended-upgrades-saefora), without automatic reboots.
3. Creates accounts `saefora`, `saefora-caddy`, `saefora-web`, `saefora_backup`, and `saefora_deploy`, `/var/lib/saefora-web` (`root:root`, `0755`), `/etc/saefora/indexnow` (`root:root`, `0755`), and `/opt/saefora/releases` (`root:saefora_deploy`, mode `1775`).
4. Downloads Node.js 24.19.0 (`linux-x64` or `linux-arm64`) over HTTPS, verifies its pinned SHA-256 checksum, and installs it at `/opt/saefora/node` (`root:root`, non-writable by non-root) solely for `saefora-web` during nightly regeneration and IndexNow. Rerunning does not re-download when that version is already installed.
5. Creates roles `saefora` (non-superuser) and `saefora_backup` (read-only via `pg_read_all_data` over local *peer* auth), the `saefora` database, and the PostGIS extension (which the first migration cannot create without superuser privileges).
6. Creates `/etc/saefora/saefora.env` (`root:saefora`, `0640`) with a new database password and `ROUTE_PUBLICATION_TOKEN_KEY` (never printed), `/etc/saefora/telegram.env` (`root:root`, `0600`), and the public IndexNow verification file `/etc/saefora/indexnow/<key>.txt` (`root:root`, `0644`, 32 lowercase hex characters). It never overwrites an existing file: the password in `DATABASE_URL` is assigned to the `saefora` role, and provisioning stops without touching the keys if `/etc/saefora/indexnow` holds more than one `*.txt` file.
7. Installs as root, outside uploaded releases, `saefora-activate`, `saefora-rollback`, the forced command `saefora-vps-export-backup`, their shared library, and the `systemd` units; enables the API and Caddy without starting them (no release exists yet).
8. Validates the firewall with `nft -c`, loads it, and includes it from `/etc/nftables.conf` on boot.
9. Installs authorized keys for `saefora_deploy` and `saefora_backup` owned by root so neither account can alter them (using the shape in [`authorized_keys.example`](../../../deploy/backup/authorized_keys.example) for backup). Then validates with `visudo -cf` and installs [`sudoers`](../../../deploy/sudoers/saefora-deploy), allowing `saefora_deploy` to run only `saefora-activate` as root.
10. Installs `sshd` hardening and `05-saefora-admin.conf` (keeping the admin in `AllowUsers`) only if `sshd -t` passes, then reloads `sshd`.
11. Finishes by running `SAEFORA_HOST_VERIFY=1 host-config.test.sh` and printing `provisioned`. Units cannot be verified until a release supplies their binaries.

Before closing your open session, verify from your workstation that the admin can open a new session and that the deploy account can run only its single sudo command:

```sh
ssh -i ~/.ssh/saefora_deploy_ed25519 saefora_deploy@server sudo -n -l
```

`saefora_deploy` uploads each release without `sudo` into a new directory under `/opt/saefora/releases`. The *sticky* bit prevents deleting or renaming releases already handed over to root. `saefora-activate` never runs uploaded files as root: it validates Caddy as `saefora-caddy` and runs migrations as `saefora`. Rerun `provision-vps.sh` whenever scripts, units, or config under `deploy/` change.

The firewall rate-limits new SSH connections per client (6 per minute, burst 10) and HTTP(S) connections, without logging IP addresses to disk.

### Environment files

Fill in the empty values in the files created on the server, starting with `METEOSIX_API_KEY`:

| File | Template | Owner and mode |
|---|---|---|
| `/etc/saefora/saefora.env` | `production.env.example` | `root:saefora`, `0640` |
| `/etc/saefora/telegram.env` | `telegram.env.example`, with `SAEFORA_ALERT_HOST=vps` | `root:root`, `0600` |
| `/etc/saefora/caddy.env` | Optional, created manually: [`Caddyfile`](../../../deploy/caddy/Caddyfile) variables for another origin | `root:root`, `0644` |
| `/etc/saefora/indexnow/<key>.txt` | Generated by `provision-vps.sh` (not a secret; Caddy serves it at `/<key>.txt`) | `root:root`, `0644` |

Templates live in [`deploy/env`](../../../deploy/env) and every application variable is listed in [environment variables](../reference/environment.md). Rotating `ROUTE_PUBLICATION_TOKEN_KEY` changes all public publication tokens.

### First release and timers

Run the first [deploy](deploy-and-rollback.md) with `--cold-start` (builds the web site with an empty catalog without needing the API), then rerun `provision-vps.sh` with the same flags so it verifies the units too. Once the release is active and ready:

```sh
sudo systemctl enable --now saefora-forecast-sync.timer saefora-observations-sync.timer \
  saefora-forecast-prune.timer saefora-route-reconcile.timer \
  saefora-web-regenerate.timer
systemctl list-timers 'saefora-*'
```

`saefora-indexnow.service` is never enabled directly: it runs automatically via `OnSuccess=` after a successful regeneration. Subsequent deploys use `--auto-web`. Forecast sync only fetches registered targets; see [manage forecast targets](manage-forecast-targets.md).

### Verify the host configuration

Every `provision-vps.sh` run validates units, policies, and hardening using the server's own Linux tooling. To run that check alone without installing anything:

```sh
sudo SAEFORA_HOST_VERIFY=1 sh ~/saefora-deploy/host-config.test.sh
```

It must end with `host-config: all checks passed`. Remove `~/saefora-deploy` when done.

### Cryptography

| Channel | Protection | Post-quantum status |
|---|---|---|
| HTTPS ([`Caddyfile`](../../../deploy/caddy/Caddyfile)) | TLS 1.3 only; `X25519MLKEM768` key exchange, falling back to `X25519` for clients without support | Hybrid key exchange; classic ACME certificate |
| SSH (admin, deploy, and backup) | `mlkem768x25519-sha256` or `sntrup761x25519-sha512@openssh.com` key exchange, `chacha20-poly1305` or `aes256-gcm` cipher, SHA-2 *encrypt-then-MAC*; `ed25519` keys only | Hybrid key exchange; classic host and user keys |
| Backups at rest (Restic) | AES-256-CTR with Poly1305-AES and `scrypt` key derivation | 256-bit symmetric, no public-key cryptography |

Hybrid key exchange protects confidentiality of recorded traffic against future quantum decryption. Signatures remain classic: OpenSSH does not yet offer stable post-quantum host or user keys, and Let's Encrypt does not yet issue production post-quantum certificates (*Merkle Tree Certificates*). Until they do, authentication relies on `ed25519` and the certificate key.

## Set up the external backup host

1. Install Restic 0.17 or newer, create `saefora_backup`, and create the configuration directories:

   ```sh
   sudo useradd --system --create-home --shell /usr/sbin/nologin saefora_backup
   sudo install -d -m 0755 /etc/saefora /usr/local/lib/saefora
   ```

2. Generate the dedicated SSH key and install its public half on the production backup account:

   ```sh
   sudo ssh-keygen -t ed25519 -N '' -C saefora-backup-machine -f /etc/saefora/backup-ssh-key
   sudo chown saefora_backup: /etc/saefora/backup-ssh-key
   ```

3. Add the production server's host key to `saefora_backup`'s `known_hosts`, comparing its fingerprint against `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` on the server. An unknown host key aborts the backup.
4. Create `/etc/saefora/restic-password` with a long passphrase (owned by `saefora_backup`, mode `0600`) and store a copy off both hosts: without it the repository cannot be read.
5. Create `/etc/saefora/backup.env` from [`backup.env.example`](../../../deploy/env/backup.env.example) and `/etc/saefora/telegram.env` (`root:root`, `0600`) with `SAEFORA_ALERT_HOST=backup-host`. Create the `RESTIC_REPOSITORY` directory owned by `saefora_backup` and initialize it as that user with `backup.env` loaded:

   ```sh
   restic init
   ```

6. From a checkout of the repository, install the script and units and trigger the first backup manually:

   ```sh
   sudo install -m 0755 deploy/backup/pull-backup.sh /usr/local/lib/saefora/
   sudo install -m 0644 deploy/backup/saefora-backup-pull.service deploy/backup/saefora-backup-pull.timer /etc/systemd/system/
   sudo systemctl daemon-reload
   sudo systemctl start saefora-backup-pull.service
   sudo systemctl enable --now saefora-backup-pull.timer
   ```

7. Set up monitors as described in [monitor production](monitor-production.md).

## Quarterly restore drill

Every three months, and before reprovisioning, restore the latest backup into a separate database on the production host without touching the live one:

1. On the external backup host, note the snapshot ID and extract the dump:

   ```sh
   restic snapshots --tag saefora --latest 1
   restic dump --tag saefora latest saefora.dump > saefora.dump
   ```

2. Copy it to the production server and restore it:

   ```sh
   sudo /opt/saefora/current/deploy/backup/restore-backup.sh \
     --confirm-restore --dump /absolute/path/to/saefora.dump \
     --database saefora_drill --owner saefora
   ```

3. Verify it prints `schema version <n> matches the release`. A mismatch is expected only if migrations ran after the backup.
4. Drop the drill database and remove all copies of the dump:

   ```sh
   sudo runuser -u postgres -- dropdb saefora_drill
   ```

5. Record the date, snapshot ID, duration, and result. Treat a failed drill like a failed backup.

Once a year, also verify repository data (not just metadata) with `restic check --read-data-subset=10%`.

## Periodic checks

- Firewall limits (20 new connections per second and 64 concurrent per address) and job timeouts are starting values: tune them against real traffic.
- Remove old releases and pre-deploy dumps manually once they are no longer needed; see [deploy and rollback](deploy-and-rollback.md#cleanup).

Back to [how-to guides](README.md).
