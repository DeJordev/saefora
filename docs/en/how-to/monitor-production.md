# Monitor production

[Galego](../../how-to/monitor-production.md)

Three sources alert the same Telegram bot, each watching what only it can see:

| Source | Where it runs | What it checks |
|---|---|---|
| Uptime Kuma | External backup host | Site or API outages and stale forecast runs. |
| `systemd` `OnFailure=` | Production server | Failures in the API, Caddy, or periodic jobs. |
| Restic backup job | External backup host | Failures during SSH export, snapshot, retention, or verification. |

One Telegram bot and chat cover all three; store the bot token only on the servers and in Uptime Kuma, never in the repository.

## Uptime Kuma

Uptime Kuma runs on the external backup host and probes the public origin over HTTPS, so it also exercises Caddy, the TLS certificate, and the firewall. Create a **Telegram** notification with the bot token and chat ID first, then attach it to both monitors.

### Readiness

| Field | Value |
|---|---|
| Type | HTTP(s) - Json Query |
| URL | `https://saefora.com/api/v1/health/ready` |
| Method | `GET` |
| Interval | 60 seconds |
| Retries | 2, every 60 seconds |
| Accepted status codes | `200-299` |
| JSON query | `status` |
| Expected value | `ready` |
| Certificate expiry alert | Enabled |

The API returns `503` if the database is unreachable or its schema version does not match the release; see [readiness](../explanation/readiness.md). Two retries ride out the brief cutover window during a deploy (under one minute).

### Forecast freshness

| Field | Value |
|---|---|
| Type | HTTP(s) - Json Query |
| URL | `https://saefora.com/api/v1/forecast-status` |
| Method | `GET` |
| Interval | 900 seconds |
| Retries | 1, every 300 seconds |
| Accepted status codes | `200-299` |
| JSON query | `promotedRun.stale = false` |
| Expected value | `true` |

The expression is JSONata. It evaluates to `true` only when a promoted run exists and its reference time is 36 hours old or newer. With no promoted run (`{"promotedRun":null}`) or an older one, it returns `false` and fires an alert. This endpoint reads only the local archive—it never calls MeteoSIX or starts a job; see [HTTP API](../reference/http-api.md#forecast-archive-status).

If you deploy under another public origin, update the host in both URLs. One request per minute stays well below the firewall's per-client limit.

## `systemd` alerts

Every server unit sets `OnFailure=saefora-notify-failure@%n.service`. The alert includes only the unit name, host label (`SAEFORA_ALERT_HOST`), `Result`, `ExecMainStatus`, and `ActiveState`—it never reads the journal or other environment variables. Credentials live in `/etc/saefora/telegram.env`, separate from application config. To test delivery without waiting for a real failure:

```sh
sudo systemctl start saefora-notify-failure@saefora-forecast-prune.service.service
```

This sends a message with the current state of that unit. When an alert arrives, inspect the unit:

```sh
systemctl status saefora-forecast-sync.service
journalctl -u saefora-forecast-sync.service -n 100
```

The API does not retry configuration errors (exit status `2`); other failures retry up to five times within ten minutes before alerting.

## Backup alerts

The backup script on the external host sends its own alert naming the failed stage, using `/etc/saefora/telegram.env` and `SAEFORA_ALERT_HOST=backup-host`. See [back up and restore the database](backup-and-restore.md).

## Triage guide

| Alert | First check |
|---|---|
| Readiness down, no `systemd` alert | Network, DNS, certificate, or firewall: probe the URL externally and check `systemctl status saefora-caddy.service`. |
| Readiness down with `saefora-api.service` alert | `journalctl -u saefora-api.service`; for a schema mismatch after deploy, follow [deploy and rollback](deploy-and-rollback.md). |
| Freshness down with `saefora-forecast-sync.service` alert | Sync failure: see [run and read a forecast sync](run-sync.md). |
| Freshness down, no alerts | MeteoSIX is not publishing or the timer stopped: `systemctl list-timers 'saefora-*'`. |
| `saefora-web-regenerate.service` or `saefora-indexnow.service` alert | `journalctl -u saefora-web-regenerate.service -u saefora-indexnow.service -n 100`. A failed regeneration leaves the previous pages live. IndexNow only fails on local configuration errors; non-`200`/`202` responses retry the next night without alerting. |
| Backup alert | The stage in the message tells you whether SSH, Restic, or verification failed. |

Back to [how-to guides](README.md).
