# Vixiar a produción

[English](../en/how-to/monitor-production.md)

Tres fontes avisan ao mesmo bot de Telegram, cada unha sobre o que só ela pode ver:

| Fonte | Onde corre | Que vixía |
|---|---|---|
| Uptime Kuma | Máquina de copias externa | Caída do sitio ou da API e predición desactualizada. |
| `OnFailure=` de `systemd` | Servidor de produción | Fallo da API, de Caddy ou dun traballo periódico. |
| Copia Restic | Máquina de copias externa | Fallo da extracción SSH, da instantánea, da retención ou da verificación. |

Un único bot e chat de Telegram cobren as tres fontes; o token só se garda nos servidores e en Uptime Kuma, nunca no repositorio.

## Uptime Kuma

Uptime Kuma corre na máquina de copias externa e consulta a orixe pública por HTTPS, así que tamén comproba Caddy, o certificado e o cortalumes. Crea primeiro unha notificación **Telegram** co token do bot e o identificador do chat e asígnaa aos dous monitores.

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

A API devolve `503` se a base non responde ou ten un esquema distinto do esperado; consulta [dispoñibilidade](../explanation/readiness.md). Os dous reintentos absorben o corte habitual dun despregamento (menos dun minuto).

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

A expresión é JSONata. Devolve `true` só cando existe unha execución promovida cunha referencia de 36 horas ou menos. Sen execución (`{"promotedRun":null}`) ou cunha antiga devolve `false` e o monitor avisa. O extremo só le o arquivo local, sen chamar a MeteoSIX nin lanzar traballos; o formato está en [API HTTP](../reference/http-api.md#estado-do-arquivo-de-prognósticos).

Se usas outra orixe pública, cambia o host dos dous URL. Unha consulta por minuto queda moi por baixo do límite por cliente do cortalumes.

## Avisos de `systemd`

Cada unidade do servidor ten `OnFailure=saefora-notify-failure@%n.service`. A mensaxe inclúe só o nome da unidade, a etiqueta do host (`SAEFORA_ALERT_HOST`), `Result`, `ExecMainStatus` e `ActiveState`; non le o diario nin outras variables. As credenciais van en `/etc/saefora/telegram.env`, separadas do ambiente da aplicación. Para probar o aviso sen esperar un fallo:

```sh
sudo systemctl start saefora-notify-failure@saefora-forecast-prune.service.service
```

Chegará unha mensaxe co estado real da unidade indicada. Cando recibas un aviso, revisa a unidade:

```sh
systemctl status saefora-forecast-sync.service
journalctl -u saefora-forecast-sync.service -n 100
```

A API non reintenta erros de configuración (estado `2`); os demais fallos reinténtanse ata cinco veces en dez minutos antes de avisar.

## Avisos das copias

O script de copia da máquina externa envía directamente o aviso coa etapa fallida, usando `/etc/saefora/telegram.env` e `SAEFORA_ALERT_HOST=backup-host`. Consulta [copiar e restaurar a base](backup-and-restore.md).

## Que significa cada aviso

| Aviso | Primeira comprobación |
|---|---|
| Dispoñibilidade caída sen aviso de `systemd` | Rede, DNS, certificado ou cortalumes: proba o URL desde fóra e `systemctl status saefora-caddy.service`. |
| Dispoñibilidade caída con aviso de `saefora-api.service` | `journalctl -u saefora-api.service`; se hai un esquema incompatible tras un despregamento, mira [despregar e reverter](deploy-and-rollback.md). |
| Frescura caída con aviso de `saefora-forecast-sync.service` | Fallo de sincronización: consulta [executar unha sincronización](run-sync.md). |
| Frescura caída sen avisos | MeteoSIX non publica ou o temporizador non corre: `systemctl list-timers 'saefora-*'`. |
| Aviso de `saefora-web-regenerate.service` ou `saefora-indexnow.service` | `journalctl -u saefora-web-regenerate.service -u saefora-indexnow.service -n 100`. Se falla a rexeneración, a versión anterior segue activa. En IndexNow só falla a configuración local; as respostas distintas de `200`/`202` reinténtanse a noite seguinte sen avisar. |
| Aviso dunha copia | A etapa indicada sinala se fallou SSH, Restic ou a verificación. |

Volver ás [guías](README.md).
