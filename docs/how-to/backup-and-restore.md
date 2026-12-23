# Copiar e restaurar a base de datos

[English](../en/how-to/backup-and-restore.md)

A copia de produción faise desde a máquina de copias externa: conéctase por SSH a unha conta restrinxida do servidor que só pode emitir un volcado de PostgreSQL e gárdao cifrado en Restic. Produción non garda credenciais da máquina de copias. A posta en marcha inicial está no [runbook dos servidores](operate-servers.md).

## Como funciona

| Peza | Onde | Papel |
|---|---|---|
| [`vps-export-backup.sh`](../../deploy/backup/vps-export-backup.sh) | Servidor, instalado por root como `/usr/local/sbin/saefora-vps-export-backup` | Comando forzado de `saefora_backup`: escribe `pg_dump --format=custom` da base `saefora` na saída. Rexeita calquera orde pedida ou argumento antes de tocar a base. |
| [`authorized_keys.example`](../../deploy/backup/authorized_keys.example) | Servidor | Restrinxe a clave da máquina de copias a ese comando, sen terminal, reenvíos nin ficheiros rc. |
| [`pull-backup.sh`](../../deploy/backup/pull-backup.sh) | Máquina de copias externa | Garda o volcado en Restic, aplica a retención e verifica o repositorio. |
| [`saefora-backup-pull.timer`](../../deploy/backup/saefora-backup-pull.timer) | Máquina de copias externa | Lanza a copia cada día ás 04:30 UTC (tras a poda das 03:30); recupera unha execución perdida. |
| [`restore-backup.sh`](../../deploy/backup/restore-backup.sh) | Servidor de destino, na versión activa | Restaura un volcado nunha base nova e valida a versión do esquema. |

Cada copia executa tres etapas e detense na primeira que falla:

1. **Instantánea**: `restic backup --stdin-from-command` coa etiqueta `saefora` e nome `saefora.dump`. Restic só garda a instantánea se SSH remata ben, así que un corte nunca deixa unha copia a medias.
2. **Retención**: `restic forget --prune` conserva 7 copias diarias, 5 semanais e 12 mensuais.
3. **Verificación**: `restic check`.

Restic cifra o repositorio con AES-256 en modo CTR e Poly1305-AES, cunha clave derivada con `scrypt` (simétrica de 256 bits, sen clave pública). Consulta o resto en [criptografía](operate-servers.md#criptografía).

A conexión SSH só admite os intercambios híbridos post-cuánticos `mlkem768x25519-sha256` e `sntrup761x25519-sha512@openssh.com`: se o servidor non ofrece ningún, a copia falla en `ssh-export` en vez de baixar a un intercambio clásico. O porto SSH defínese en `SAEFORA_BACKUP_SSH_PORT` (22 por defecto), no ficheiro creado desde [`backup.env.example`](../../deploy/env/backup.env.example).

Se algo falla, envíase un único aviso a Telegram coa etapa (`ssh-export`, `snapshot`, `retention`, `verification` ou `configuration`), sen o contrasinal do repositorio nin o token do bot.

## Executar e revisar unha copia

Na máquina de copias externa:

```sh
sudo systemctl start saefora-backup-pull.service
journalctl -u saefora-backup-pull.service -n 50
systemctl list-timers saefora-backup-pull.timer
```

Para listar as copias, coas variables de `/etc/saefora/backup.env` cargadas e como `saefora_backup`:

```sh
restic snapshots --tag saefora
```

## Recuperar un volcado

Na máquina de copias externa, saca a última copia ou unha concreta:

```sh
restic dump --tag saefora latest saefora.dump > saefora.dump
restic dump <instantánea> saefora.dump > saefora.dump
```

O volcado leva datos de produción: pásao por SSH ao servidor de destino, déixao con permisos `0600` e bórrao ao rematar.

## Restaurar nunha base nova

`restore-backup.sh` nunca sobrescribe: falla se a base xa existe. Lánzao como root no servidor PostgreSQL de destino desde a versión activa:

```sh
sudo /opt/saefora/current/deploy/backup/restore-backup.sh \
  --confirm-restore --dump /ruta/absoluta/saefora.dump \
  --database saefora_restore --owner saefora
```

Comproba que o arquivo é lexible, crea a base como `postgres` co propietario indicado (debe existir), restaura nunha transacción e compara a última migración aplicada coa máis recente de `db/migrations` (`--migrations` indica outro directorio). Se coincide, imprime `schema version <n> matches the release`. Se non, sae con estado `1` e deixa a base restaurada para que a inspecciones.

## Substituír a base viva

Substituír a base de produción perde todo o escrito desde a copia. É unha decisión manual e faise nesta orde:

1. Detén a API e os temporizadores:

   ```sh
   sudo systemctl stop saefora-api.service saefora-forecast-sync.timer \
     saefora-observations-sync.timer saefora-forecast-prune.timer \
     saefora-route-reconcile.timer saefora-web-regenerate.timer
   ```

2. Aparta a base actual sen borrala, como `postgres`:

   ```sh
   sudo runuser -u postgres -- psql -c 'ALTER DATABASE saefora RENAME TO saefora_replaced'
   ```

3. Restaura con `--database saefora --owner saefora` coma na sección anterior.
4. Arrinca a API, comproba a dispoñibilidade e reactiva os temporizadores:

   ```sh
   sudo systemctl start saefora-api.service
   curl -fsS http://127.0.0.1:8080/api/v1/health/ready
   sudo systemctl start saefora-forecast-sync.timer saefora-observations-sync.timer \
     saefora-forecast-prune.timer saefora-route-reconcile.timer \
     saefora-web-regenerate.timer
   ```

5. Cando confirmes que produción vai ben, borra `saefora_replaced`.

Para volver atrás tras un despregamento con migracións, usa o volcado previo e `rollback.sh`; mira [despregar e reverter](deploy-and-rollback.md#restaurar-a-base-despois-dunha-migración).

Volver ás [guías](README.md).
