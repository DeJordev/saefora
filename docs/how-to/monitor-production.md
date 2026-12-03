# Vixiar a produción

Tres fontes avisan ao mesmo bot de Telegram, cada unha do que só ela pode
ver:

| Fonte | Onde corre | Avisa de |
|---|---|---|
| Uptime Kuma | Máquina de copias externa | Sitio ou API non dispoñibles e predición sen actualizar. |
| `OnFailure=` de `systemd` | Servidor de produción | Fallo da API, de Caddy ou dun traballo periódico. |
| Copia Restic | Máquina de copias externa | Fallo da extracción, da instantánea, da retención ou da verificación. |

Un bot e un chat de Telegram para os avisos chegan para as tres; o token
do bot só se garda nos servidores e en Uptime Kuma, nunca no repositorio.

## Uptime Kuma

Uptime Kuma corre na máquina de copias externa como monitorización externa
e consulta a orixe pública por HTTPS, así que proba tamén Caddy, o
certificado e o cortalumes. Crea primeiro unha notificación de tipo
**Telegram** co token do bot e o identificador do chat, e asígnaa aos dous
monitores.

### Dispoñibilidade

| Campo | Valor |
|---|---|
| Tipo | HTTP(s) - Json Query |
| URL | `https://saefora.com/api/v1/health/ready` |
| Método | `GET` |
| Intervalo | 60 segundos |
| Reintentos | 2, cada 60 segundos |
| Códigos aceptados | `200-299` |
| Expresión JSON | `status` |
| Valor esperado | `ready` |
| Aviso de caducidade do certificado | Activado |

A API responde `503` se a base non está lista ou ten un esquema distinto do
que espera a versión; véxase [dispoñibilidade](../explanation/readiness.md).
Os dous reintentos absorben o corte dun despregamento, que dura menos dun
minuto.

### Frescura da predición

| Campo | Valor |
|---|---|
| Tipo | HTTP(s) - Json Query |
| URL | `https://saefora.com/api/v1/forecast-status` |
| Método | `GET` |
| Intervalo | 900 segundos |
| Reintentos | 1, cada 300 segundos |
| Códigos aceptados | `200-299` |
| Expresión JSON | `promotedRun.stale = false` |
| Valor esperado | `true` |

A expresión é JSONata. Dá `true` só cando hai unha execución promovida e a
súa referencia non ten máis de 36 horas. Sen execución promovida
(`{"promotedRun":null}`) ou cunha antiga dá `false`, e o monitor cae. O
extremo só le o arquivo local, non contacta con MeteoSIX nin inicia traballos;
o formato está na [API HTTP](../reference/http-api.md#estado-do-arquivo-de-prognósticos).

Con outra orixe pública, cambia o host dos dous URL. As consultas cada minuto
quedan moi lonxe do límite por cliente do cortalumes.

## Avisos de `systemd`

Cada unidade do servidor ten
`OnFailure=saefora-notify-failure@%n.service`. O aviso só leva o nome da
unidade, a etiqueta do host (`SAEFORA_ALERT_HOST`) e o `Result`, o
`ExecMainStatus` e o `ActiveState` da unidade; non le o diario nin outras
variables. As credenciais están en `/etc/saefora/telegram.env`, separadas do
ambiente da aplicación. Para probar o envío sen esperar un fallo:

```sh
sudo systemctl start saefora-notify-failure@saefora-forecast-prune.service.service
```

Chega un aviso co estado real da unidade nomeada. Ao recibir un aviso,
revisa a unidade:

```sh
systemctl status saefora-forecast-sync.service
journalctl -u saefora-forecast-sync.service -n 100
```

A API non reintenta un erro de configuración (estado `2`); os demais fallos
reinténtanse ata cinco veces en dez minutos antes de avisar.

## Avisos das copias

O script de copia da máquina de copias externa envía el mesmo o aviso coa etapa que
falla, coas mesmas credenciais de Telegram en `/etc/saefora/telegram.env` e
`SAEFORA_ALERT_HOST=backup-host`. Véxase [copiar e restaurar a base](backup-and-restore.md).

## Que significa cada aviso

| Aviso | Primeira comprobación |
|---|---|
| Dispoñibilidade caída e ningún aviso de `systemd` | Rede, DNS, certificado ou cortalumes: proba o URL desde fóra e `systemctl status saefora-caddy.service`. |
| Dispoñibilidade caída e aviso de `saefora-api.service` | `journalctl -u saefora-api.service`; un esquema incompatible tras un despregamento resólvese segundo [despregar e reverter](deploy-and-rollback.md). |
| Frescura caída e aviso de `saefora-forecast-sync.service` | Fallo da sincronización: véxase [executar unha sincronización](run-sync.md). |
| Frescura caída sen avisos | MeteoSIX non publica ou o temporizador non corre: `systemctl list-timers 'saefora-*'`. |
| Aviso dunha copia | A etapa do aviso indica se fallou SSH, Restic ou a verificación. |

Volver ás [guías](README.md).
