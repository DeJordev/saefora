# Preparar e manter os servidores

[English](../en/how-to/operate-servers.md)

Este runbook cobre a preparación desde cero do servidor de produción e da máquina de copias externa (que tamén fai a monitorización externa), ademais das revisións periódicas. O servidor de produción prepárase cun script que se executa nel; o resto son pasos manuais. Ningún script do repositorio se conecta a un servidor agás o [despregamento](deploy-and-rollback.md) e a [copia](backup-and-restore.md). Os valores reais (hosts, claves, contrasinais, chats) só existen nos servidores, nunca no repositorio.

| Máquina | Contido |
|---|---|
| Produción | PostgreSQL 18 con PostGIS 3.7, Caddy fixado, binarios Go, versións web estáticas, temporizadores `systemd` e `nftables`. Node.js só para a rexeneración nocturna da web. |
| Copias externa | Restic, extracción diaria da copia e Uptime Kuma. |

## Antes de reprovisionar un servidor existente

Reinstalar ou limpar un servidor que xa dá servizo é destrutivo. Non lances ningunha orde destrutiva ata pechar estes tres pasos:

1. **Inventario.** Garda fóra do servidor a saída de:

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

   Identifica que servizos, bases, directorios de datos e tarefas programadas non pertencen a Sae Fora e decide que fas con cada un.

2. **Copia verificada.** Fai unha copia recente de cada dato que queiras conservar e restáuraa noutro sitio. Para a base de Sae Fora, executa a copia da máquina externa e o [ensaio de restauración](#ensaio-trimestral-de-restauración). Unha copia sen restaurar non conta.

3. **Confirmación expresa.** Lista o que se vai borrar e que copia o protexe. Non avances ata que a persoa responsable confirme esa lista.

## Preparar o servidor de produción

O servidor parte dun Debian 13 (`trixie`) limpo, cun administrador que entra por SSH con clave `ed25519` e usa `sudo`. [`provision-vps.sh`](../../deploy/bootstrap/provision-vps.sh) prepárao e enduréceo; é idempotente, polo que unha segunda pasada non cambia nada.

### Antes de executalo

Na máquina de operación, xera fóra do repositorio a clave da conta de despregamento e sobe a configuración e a clave pública:

```sh
ssh-keygen -t ed25519 -C saefora-deploy -f ~/.ssh/saefora_deploy_ed25519
rsync -r deploy/ "$SAEFORA_ADMIN:saefora-deploy/"
scp ~/.ssh/saefora_deploy_ed25519.pub "$SAEFORA_ADMIN:saefora-deploy/deploy.pub"
```

Sube do mesmo xeito como `backup.pub` a clave pública da [máquina de copias externa](#preparar-a-máquina-de-copias-externa). Se aínda non a tes, omite `--backup-key` e repite o script cando exista. Se SSH non vai escoitar no porto 22, cambia antes `Port` en [`10-saefora-hardening.conf`](../../deploy/sshd/10-saefora-hardening.conf) e `ssh_port` en [`saefora.nft`](../../deploy/nftables/saefora.nft).

### Executar

Mantén unha segunda sesión SSH aberta e lanza no servidor:

```sh
sudo sh ~/saefora-deploy/bootstrap/provision-vps.sh --admin "$USER" \
  --deploy-key ~/saefora-deploy/deploy.pub --backup-key ~/saefora-deploy/backup.pub
```

Antes de tocar nada, o script comproba que é Debian 13, que corre como root, que a CPU é `x86_64` ou `arm64`, que o administrador xa ten unha clave `ed25519` autorizada e que cada ficheiro leva exactamente unha clave `ed25519` (o único tipo aceptado por `sshd` despois). Se algo falla, sae co estado `2` sen cambios. Despois:

1. Instala de Debian `rsync`, `curl`, `sudo`, `nftables`, `unattended-upgrades`, `systemd-timesyncd` e `xz-utils`, e PostgreSQL 18 con PostGIS desde o repositorio oficial PGDG.
2. Configura o reloxo en UTC sincronizado e aplica o endurecemento do núcleo ([`sysctl`](../../deploy/sysctl/90-saefora-hardening.conf)) e as [actualizacións automáticas de seguridade](../../deploy/apt/50unattended-upgrades-saefora), sen reinicios automáticos.
3. Crea as contas `saefora`, `saefora-caddy`, `saefora-web`, `saefora_backup` e `saefora_deploy`, `/var/lib/saefora-web` (`root:root`, `0755`), `/etc/saefora/indexnow` (`root:root`, `0755`) e `/opt/saefora/releases` (`root:saefora_deploy`, modo `1775`).
4. Descarga Node.js 24.19.0 (`linux-x64` ou `linux-arm64`) por HTTPS, verifica o seu SHA-256 fixado e instálao en `/opt/saefora/node` (`root:root`, sen permiso de escritura fóra de root), para uso exclusivo de `saefora-web` na rexeneración nocturna e en IndexNow. Se esa versión xa está instalada, non a volve descargar.
5. Crea os roles `saefora` (sen superusuario) e `saefora_backup` (lectura con `pg_read_all_data` por autenticación *peer* local), a base `saefora` e a extensión PostGIS (que a primeira migración non pode crear sen superusuario).
6. Crea `/etc/saefora/saefora.env` (`root:saefora`, `0640`) cun contrasinal novo e unha `ROUTE_PUBLICATION_TOKEN_KEY` que non imprime, `/etc/saefora/telegram.env` (`root:root`, `0600`) e a clave pública de IndexNow `/etc/saefora/indexnow/<clave>.txt` (`root:root`, `0644`, 32 caracteres hexadecimais). Nunca sobrescribe un ficheiro existente: o contrasinal do seu `DATABASE_URL` é o que se asigna ao rol `saefora`, e se hai máis dun `*.txt` en `/etc/saefora/indexnow` detense sen tocar as claves.
7. Instala como root, fóra das versións subidas, `saefora-activate`, `saefora-rollback`, o comando forzado `saefora-vps-export-backup`, a biblioteca compartida e as unidades `systemd`; habilita a API e Caddy sen arrincalos (aínda non hai versión).
8. Valida con `nft -c`, carga o cortalumes e inclúeo en `/etc/nftables.conf` para o arranque.
9. Instala as claves autorizadas de `saefora_deploy` e `saefora_backup` (propiedade de root para que non poidan editalas; a de copias co formato de [`authorized_keys.example`](../../deploy/backup/authorized_keys.example)). Despois valida con `visudo -cf` e instala a regra [`sudoers`](../../deploy/sudoers/saefora-deploy), que só deixa a `saefora_deploy` executar `saefora-activate` como root.
10. Instala o endurecemento de `sshd` e `05-saefora-admin.conf` (mantendo o administrador en `AllowUsers`) só se `sshd -t` os acepta, e recarga `sshd`.
11. Executa `SAEFORA_HOST_VERIFY=1 host-config.test.sh` e imprime `provisioned`. Mentres non haxa versión, as unidades non se validan porque os seus binarios chegan con ela.

Antes de pechar a sesión aberta, comproba desde a máquina de operación que o administrador abre unha sesión nova e que a conta de despregamento só ten o seu comando:

```sh
ssh -i ~/.ssh/saefora_deploy_ed25519 saefora_deploy@servidor sudo -n -l
```

`saefora_deploy` sobe cada versión sen `sudo` a un directorio novo en `/opt/saefora/releases`. O bit *sticky* impide borrar ou renomear versións que xa pasaron a root. `saefora-activate` nunca executa como root un ficheiro dunha versión subida: valida Caddy como `saefora-caddy` e migra como `saefora`. Repite `provision-vps.sh` cada vez que cambien os scripts, as unidades ou a configuración de `deploy/`.

O cortalumes limita por cliente as conexións SSH novas (6 por minuto, ráfaga de 10) e as HTTP(S), sen gardar enderezos en disco.

### Ambiente

Cubre no servidor os valores baleiros dos ficheiros creados, como mínimo `METEOSIX_API_KEY`:

| Ficheiro | Plantilla | Propietario e modo |
|---|---|---|
| `/etc/saefora/saefora.env` | `production.env.example` | `root:saefora`, `0640` |
| `/etc/saefora/telegram.env` | `telegram.env.example`, con `SAEFORA_ALERT_HOST=vps` | `root:root`, `0600` |
| `/etc/saefora/caddy.env` | Opcional, creado a man: variables do [`Caddyfile`](../../deploy/caddy/Caddyfile) para outra orixe | `root:root`, `0644` |
| `/etc/saefora/indexnow/<clave>.txt` | Xerado por `provision-vps.sh` (non é un segredo; Caddy sírveo en `/<clave>.txt`) | `root:root`, `0644` |

As plantillas viven en [`deploy/env`](../../deploy/env) e cada variable da aplicación documéntase en [variables de ambiente](../reference/environment.md). Rotar `ROUTE_PUBLICATION_TOKEN_KEY` cambia todos os tokens públicos de publicación.

### Primeira versión e temporizadores

Fai o primeiro [despregamento](deploy-and-rollback.md) con `--cold-start` (xera a web co catálogo baleiro sen precisar a API) e volve executar `provision-vps.sh` coas mesmas opcións para validar tamén as unidades. Coa versión activa e lista:

```sh
sudo systemctl enable --now saefora-forecast-sync.timer saefora-observations-sync.timer \
  saefora-forecast-prune.timer saefora-route-reconcile.timer \
  saefora-web-regenerate.timer
systemctl list-timers 'saefora-*'
```

`saefora-indexnow.service` non se habilita directamente: execútase só tras unha rexeneración correcta mediante `OnSuccess=`. A partir de aí, desprega con `--auto-web`. A sincronización de predición só descarga obxectivos rexistrados; consulta [xestionar obxectivos de predición](manage-forecast-targets.md).

### Comprobar a configuración no servidor

Cada pasada de `provision-vps.sh` valida as unidades, a política e o endurecemento co Linux do propio servidor. Para facer só esa comprobación sen instalar nada:

```sh
sudo SAEFORA_HOST_VERIFY=1 sh ~/saefora-deploy/host-config.test.sh
```

Debe rematar con `host-config: all checks passed`. Borra `~/saefora-deploy` ao rematar.

### Criptografía

| Canle | Protección | Estado post-cuántico |
|---|---|---|
| HTTPS ([`Caddyfile`](../../deploy/caddy/Caddyfile)) | Só TLS 1.3; intercambio `X25519MLKEM768`, con `X25519` para clientes que non o soportan | Intercambio híbrido; certificado ACME clásico |
| SSH (administración, despregamento e copias) | Intercambio `mlkem768x25519-sha256` ou `sntrup761x25519-sha512@openssh.com`, cifrado `chacha20-poly1305` ou `aes256-gcm`, MAC SHA-2 *encrypt-then-MAC*; só claves `ed25519` | Intercambio híbrido; claves de host e de usuario clásicas |
| Copias en repouso (Restic) | AES-256 en modo CTR con Poly1305-AES e clave derivada con `scrypt` | Simétrico de 256 bits, sen clave pública |

O intercambio híbrido protexe a confidencialidade do tráfico gravado fronte a un descifrado cuántico futuro. As sinaturas seguen sendo clásicas: OpenSSH aínda non ten claves de host nin de usuario post-cuánticas estables, e Let's Encrypt non emite en produción certificados con sinaturas post-cuánticas (*Merkle Tree Certificates*). Mentres tanto, a autenticación depende de `ed25519` e da clave do certificado.

## Preparar a máquina de copias externa

1. Instala Restic 0.17 ou posterior, crea `saefora_backup` e prepara os directorios de configuración:

   ```sh
   sudo useradd --system --create-home --shell /usr/sbin/nologin saefora_backup
   sudo install -d -m 0755 /etc/saefora /usr/local/lib/saefora
   ```

2. Xera a clave dedicada e instala a súa parte pública na conta de copias de produción:

   ```sh
   sudo ssh-keygen -t ed25519 -N '' -C saefora-backup-machine -f /etc/saefora/backup-ssh-key
   sudo chown saefora_backup: /etc/saefora/backup-ssh-key
   ```

3. Engade a clave de host do servidor ao `known_hosts` de `saefora_backup`, verificando a pegada contra `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` no propio servidor. Unha clave descoñecida fai fallar a copia.
4. Crea `/etc/saefora/restic-password` cun contrasinal longo (`saefora_backup`, modo `0600`) e garda unha copia fóra das dúas máquinas: sen el, o repositorio é ilexible.
5. Crea `/etc/saefora/backup.env` desde [`backup.env.example`](../../deploy/env/backup.env.example) e `/etc/saefora/telegram.env` (`root:root`, `0600`) con `SAEFORA_ALERT_HOST=backup-host`. Crea o directorio de `RESTIC_REPOSITORY` propiedade de `saefora_backup` e inicialízao como ese usuario coas variables de `backup.env` cargadas:

   ```sh
   restic init
   ```

6. Desde unha copia do repositorio, instala o script e as unidades e lanza a primeira copia a man:

   ```sh
   sudo install -m 0755 deploy/backup/pull-backup.sh /usr/local/lib/saefora/
   sudo install -m 0644 deploy/backup/saefora-backup-pull.service deploy/backup/saefora-backup-pull.timer /etc/systemd/system/
   sudo systemctl daemon-reload
   sudo systemctl start saefora-backup-pull.service
   sudo systemctl enable --now saefora-backup-pull.timer
   ```

7. Configura os monitores segundo [vixiar a produción](monitor-production.md).

## Ensaio trimestral de restauración

Cada tres meses, e antes de reprovisionar, restaura a última copia nunha base aparte en produción sen tocar a viva:

1. Na máquina de copias externa, anota a instantánea e extrae o volcado:

   ```sh
   restic snapshots --tag saefora --latest 1
   restic dump --tag saefora latest saefora.dump > saefora.dump
   ```

2. Cópiao ao servidor de produción e restáurao:

   ```sh
   sudo /opt/saefora/current/deploy/backup/restore-backup.sh \
     --confirm-restore --dump /ruta/absoluta/saefora.dump \
     --database saefora_drill --owner saefora
   ```

3. Comproba que imprime `schema version <n> matches the release`. Só é normal unha diferenza se houbo migracións posteriores á copia.
4. Borra a base de proba e todas as copias do volcado:

   ```sh
   sudo runuser -u postgres -- dropdb saefora_drill
   ```

5. Rexistra a data, a instantánea, a duración e o resultado. Un ensaio fallido trátase coma unha copia fallida.

Unha vez ao ano, revisa tamén os datos do repositorio (non só a estrutura) con `restic check --read-data-subset=10%`.

## Revisións periódicas

- Os límites do cortalumes (20 conexións novas por segundo e 64 simultáneas por enderezo) e os tempos máximos dos traballos son valores iniciais: axústaos segundo o uso real.
- Borra a man versións antigas e volcados previos que xa non necesites; mira [despregar e reverter](deploy-and-rollback.md#limpeza).

Volver ás [guías](README.md).
