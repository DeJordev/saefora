# Copiar e restaurar a base de datos

A copia da base de produción tírase desde a máquina de copias externa: esta abre
unha conexión SSH saínte cara a unha conta restrinxida do servidor, que só
pode emitir un volcado de PostgreSQL, e gárdao cifrado nun repositorio Restic.
O servidor de produción non garda credenciais da máquina de copias externa. A
instalación inicial está no [runbook dos servidores](operate-servers.md).

## Como funciona

| Peza | Onde | Papel |
|---|---|---|
| [`vps-export-backup.sh`](../../deploy/backup/vps-export-backup.sh) | Servidor, instalado por root como `/usr/local/sbin/saefora-vps-export-backup` | Comando forzado da conta `saefora_backup`: escribe `pg_dump --format=custom` da base `saefora` na saída. Rexeita calquera orde pedida ou argumento antes de tocar a base. |
| [`authorized_keys.example`](../../deploy/backup/authorized_keys.example) | Servidor | Limita a clave da máquina de copias externa a ese comando, sen terminal, reenvíos nin ficheiros rc. |
| [`pull-backup.sh`](../../deploy/backup/pull-backup.sh) | Máquina de copias externa | Garda o volcado en Restic, aplica a retención e verifica o repositorio. |
| [`saefora-backup-pull.timer`](../../deploy/backup/saefora-backup-pull.timer) | Máquina de copias externa | Executa a copia cada día ás 04:30 UTC, despois da poda das 03:30; recupera unha execución perdida. |
| [`restore-backup.sh`](../../deploy/backup/restore-backup.sh) | Servidor de destino, na versión activa | Restaura un volcado nunha base nova e comproba a versión do esquema. |

Cada copia pasa por tres etapas e detense na primeira que falla:

1. **Instantánea**: `restic backup --stdin-from-command` coa etiqueta
   `saefora` e o ficheiro `saefora.dump`. Restic só a conserva se a conexión
   SSH remata ben, así que unha transferencia rota nunca queda como copia
   parcial.
2. **Retención**: `restic forget --prune` conserva 7 copias diarias, 5
   semanais e 12 mensuais.
3. **Verificación**: `restic check`.

Restic cifra o repositorio con AES-256 en modo CTR e Poly1305-AES, cunha
clave derivada do contrasinal con `scrypt`: criptografía simétrica de 256
bits, sen clave pública. O resto do inventario está en
[criptografía](operate-servers.md#criptografía).

A conexión SSH só acepta os intercambios de claves híbridos post-cuánticos
`mlkem768x25519-sha256` e `sntrup761x25519-sha512@openssh.com`: se o servidor
non ofrece ningún, a copia falla na etapa `ssh-export` en vez de volver a un
intercambio clásico. O porto SSH do servidor vai en `SAEFORA_BACKUP_SSH_PORT`
(22 por omisión), no ficheiro feito con
[`backup.env.example`](../../deploy/env/backup.env.example).

Un fallo envía un único aviso a Telegram coa etapa: `ssh-export`,
`snapshot`, `retention`, `verification` ou `configuration`. O aviso non
leva o contrasinal do repositorio nin o token do bot.

## Executar e revisar unha copia

Na máquina de copias externa:

```sh
sudo systemctl start saefora-backup-pull.service
journalctl -u saefora-backup-pull.service -n 50
systemctl list-timers saefora-backup-pull.timer
```

Para listar as copias, coas variables de `/etc/saefora/backup.env`
cargadas e como o usuario `saefora_backup`:

```sh
restic snapshots --tag saefora
```

## Recuperar un volcado

Na máquina de copias externa, a última copia ou unha concreta pola súa
identificación:

```sh
restic dump --tag saefora latest saefora.dump > saefora.dump
restic dump <instantánea> saefora.dump > saefora.dump
```

O volcado contén datos de produción: cópiao ao servidor de destino por SSH,
consérvao con permisos `0600` e bórrao ao rematar.

## Restaurar nunha base nova

`restore-backup.sh` nunca sobrescribe: falla se a base de destino xa existe.
Execútase como root no servidor de PostgreSQL de destino, desde a versión
activa:

```sh
sudo /opt/saefora/current/deploy/backup/restore-backup.sh \
  --confirm-restore --dump /ruta/absoluta/saefora.dump \
  --database saefora_restore --owner saefora
```

O script comproba que o arquivo é lexible, crea a base como `postgres` co
propietario indicado, que debe existir, restaura nunha soa transacción e
compara a última migración aplicada coa máis nova de `db/migrations` da
versión (`--migrations` indica outro directorio). Remata con
`schema version <n> matches the release`. Se o esquema non coincide, sae con
estado `1` e conserva a base restaurada para inspeccionala.

## Substituír a base viva

Substituír a base de produción perde todo o escrito despois da copia. É unha
decisión do operador e faise a man, nesta orde:

1. Detén a API e os temporizadores:

   ```sh
   sudo systemctl stop saefora-api.service saefora-forecast-sync.timer \
     saefora-observations-sync.timer saefora-forecast-prune.timer \
     saefora-route-reconcile.timer
   ```

2. Aparta a base actual sen borrala, como `postgres`:

   ```sh
   sudo runuser -u postgres -- psql -c 'ALTER DATABASE saefora RENAME TO saefora_replaced'
   ```

3. Restaura con `--database saefora --owner saefora`, como na sección
   anterior.
4. Arrinca a API, comproba a dispoñibilidade e arrinca os temporizadores:

   ```sh
   sudo systemctl start saefora-api.service
   curl -fsS http://127.0.0.1:8080/api/v1/health/ready
   sudo systemctl start saefora-forecast-sync.timer saefora-observations-sync.timer \
     saefora-forecast-prune.timer saefora-route-reconcile.timer
   ```

5. Cando a produción funcione, borra `saefora_replaced`.

Volver atrás tras un despregamento con migracións usa o volcado previo e
`rollback.sh`; véxase [despregar e reverter](deploy-and-rollback.md#restaurar-a-base-despois-dunha-migración).

Volver ás [guías](README.md).
