# Preparar e manter os servidores

Este runbook prepara desde cero o servidor de produción e a máquina de copias
externa, que tamén fai a monitorización externa, e describe as comprobacións
periódicas. Todos os pasos son manuais: ningún script do repositorio se
conecta a un servidor salvo o
[despregamento](deploy-and-rollback.md) e a [copia](backup-and-restore.md).
Os valores reais (hosts, claves, contrasinais, chats) só existen nos
servidores; nunca se gardan no repositorio.

| Máquina | Contido |
|---|---|
| Produción | PostgreSQL 18 con PostGIS 3.6, Caddy fixado, binarios Go, versións web estáticas, temporizadores `systemd` e `nftables`. Sen Node.js nin código fonte. |
| Copias externa | Restic, a extracción diaria da copia e Uptime Kuma. |

## Antes de reprovisionar un servidor existente

Reinstalar ou limpar un servidor que xa dá servizo é destrutivo. Non se
executa ningunha orde destrutiva ata completar estes tres pasos.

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

   Revisa que servizos, bases, directorios de datos e tarefas programadas
   non pertencen a Sae Fora e decide que se fai con cada un.

2. **Copia verificada.** Toma unha copia recente de cada dato que se vai
   conservar e restáurao noutro sitio. Para a base de Sae Fora, executa a
   copia da máquina de copias externa e o
   [ensaio de restauración](#ensaio-trimestral-de-restauración). Unha copia
   que non se restaurou non conta.

3. **Confirmación expresa.** Escribe a lista do que se vai borrar e a
   identificación da copia que o protexe, e só continúa cando o operador
   responsable a confirma explicitamente. Sen esa confirmación, ningún paso
   destrutivo.

## Preparar o servidor de produción

### Paquetes, usuarios e directorios

Instala PostgreSQL 18, PostGIS 3.6, `rsync`, `curl` e `nftables`. Crea os
usuarios do sistema:

```sh
sudo useradd --system --home-dir /nonexistent --shell /usr/sbin/nologin saefora
sudo useradd --system --home-dir /nonexistent --shell /usr/sbin/nologin saefora-caddy
sudo useradd --system --create-home --shell /bin/sh saefora_backup
sudo useradd --create-home --shell /bin/sh saefora_deploy
sudo install -d -m 0755 /opt/saefora /etc/saefora
sudo install -d -o root -g saefora_deploy -m 1775 /opt/saefora/releases
```

`saefora_backup` precisa un intérprete porque `sshd` executa con el o comando
forzado; a súa clave non pode pedir outra orde.

A conta SSH de despregamento, `saefora_deploy`, sobe cada versión sen `sudo`
a un directorio novo de `/opt/saefora/releases`. O bit *sticky* impide que
borre ou renomee as versións que xa pasaron a root. O seu único comando con
`sudo` é `/usr/local/sbin/saefora-activate`; os despregamentos de
[despregar e reverter](deploy-and-rollback.md) non precisan outro.

### Base de datos

Como `postgres`, crea o rol da aplicación cun contrasinal novo, a base e a
extensión, que a primeira migración non pode crear sen superusuario:

```sh
sudo runuser -u postgres -- createuser --pwprompt saefora
sudo runuser -u postgres -- createdb --owner=saefora saefora
sudo runuser -u postgres -- psql -d saefora -c 'CREATE EXTENSION postgis'
```

Para a conta de copias, cun rol do mesmo nome e autenticación *peer* local:

```sh
sudo runuser -u postgres -- psql -d saefora -c 'CREATE ROLE saefora_backup LOGIN'
sudo runuser -u postgres -- psql -d saefora -c 'GRANT CONNECT ON DATABASE saefora TO saefora_backup'
sudo runuser -u postgres -- psql -d saefora -c 'GRANT pg_read_all_data TO saefora_backup'
```

### Ambiente

Desde as plantillas de [`deploy/env`](../../deploy/env), copiadas ao servidor
e completadas alí:

| Ficheiro | Plantilla | Propietario e modo |
|---|---|---|
| `/etc/saefora/saefora.env` | `production.env.example` | `root:saefora`, `0640` |
| `/etc/saefora/telegram.env` | `telegram.env.example`, con `SAEFORA_ALERT_HOST=vps` | `root:root`, `0600` |
| `/etc/saefora/caddy.env` | Opcional: variables do [`Caddyfile`](../../deploy/caddy/Caddyfile) para outra orixe | `root:root`, `0644` |

Cada variable da aplicación está en [variables de ambiente](../reference/environment.md).
`ROUTE_PUBLICATION_TOKEN_KEY` xérase con `openssl rand -base64 32`; cambiala
cambia todos os tokens públicos de publicación.

### Unidades e cortalumes

Desde a raíz do repositorio na máquina de operación, sobe a configuración
a un directorio temporal:

```sh
rsync -r deploy/ "$SAEFORA_VPS:saefora-deploy/"
```

No servidor, instala as unidades e habilita os dous servizos sen
arrincalos, porque aínda non hai versión:

```sh
sudo install -m 0644 ~/saefora-deploy/systemd/*.service ~/saefora-deploy/systemd/*.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable saefora-api.service saefora-caddy.service
```

Instala tamén, como root e fóra das versións subidas, os scripts de
activación e de restauración e a biblioteca que comparten:

```sh
sudo install -d -o root -g root -m 0755 /usr/local/lib/saefora
sudo install -o root -g root -m 0644 ~/saefora-deploy/scripts/host-release.sh /usr/local/lib/saefora/host-release.sh
sudo install -o root -g root -m 0755 ~/saefora-deploy/scripts/activate.sh /usr/local/sbin/saefora-activate
sudo install -o root -g root -m 0755 ~/saefora-deploy/scripts/rollback.sh /usr/local/sbin/saefora-rollback
sudo visudo -cf ~/saefora-deploy/sudoers/saefora-deploy
sudo install -o root -g root -m 0440 ~/saefora-deploy/sudoers/saefora-deploy /etc/sudoers.d/saefora-deploy
```

A última orde instala a regra de
[`deploy/sudoers/saefora-deploy`](../../deploy/sudoers/saefora-deploy), que
permite a `saefora_deploy` executar só `saefora-activate` como root.

`saefora-activate` nunca executa como root un ficheiro dunha versión subida:
valida Caddy como `saefora-caddy` e aplica as migracións como `saefora`.
Repite esta instalación cando cambien eses scripts.

Para o cortalumes, garda unha segunda sesión SSH aberta, comproba e carga a
política e inclúea na configuración de arranque de `nftables`:

```sh
sudo install -m 0644 ~/saefora-deploy/nftables/saefora.nft /etc/saefora/saefora.nft
sudo nft -c -f /etc/saefora/saefora.nft
sudo nft -f /etc/saefora/saefora.nft
echo 'include "/etc/saefora/saefora.nft"' | sudo tee -a /etc/nftables.conf
sudo systemctl enable nftables.service
```

Se o SSH non escoita no porto 22, cambia `ssh_port` no ficheiro antes de
cargalo. A política limita por cliente as conexións SSH novas (6 por minuto,
ráfaga de 10) e as HTTP(S), e non garda enderezos en disco.

### Conta de copias

Instala o comando forzado fóra das versións subidas, para que ningunha
versión poida cambialo:

```sh
sudo install -o root -g root -m 0755 ~/saefora-deploy/backup/vps-export-backup.sh /usr/local/sbin/saefora-vps-export-backup
```

Instala despois a clave pública da máquina de copias externa, coa forma de
[`authorized_keys.example`](../../deploy/backup/authorized_keys.example), como
`~saefora_backup/.ssh/authorized_keys`, propiedade de root e modo `0644`, e o
directorio `.ssh` propiedade de root e modo `0755`. Así a conta non pode
cambiar as súas propias restricións.

### Primeira versión e temporizadores

Fai o primeiro [despregamento](deploy-and-rollback.md). A xeración das páxinas
precisa a API; nunha instalación nova sen versión anterior, xera a primeira
cun catálogo baleiro desde unha API local e volve despregar despois de
publicar rutas. Coa versión activa e dispoñible:

```sh
sudo systemctl enable --now saefora-forecast-sync.timer saefora-observations-sync.timer \
  saefora-forecast-prune.timer saefora-route-reconcile.timer
systemctl list-timers 'saefora-*'
```

A sincronización da predición só traballa cos obxectivos rexistrados; véxase
[xestionar obxectivos de predición](manage-forecast-targets.md).

### Comprobar a configuración no servidor

Coa versión instalada, valida as unidades e a política co propio Linux do
servidor:

```sh
sudo SAEFORA_HOST_VERIFY=1 sh ~/saefora-deploy/host-config.test.sh
```

Debe rematar con `host-config: all checks passed`. Repíteo despois de cada
cambio nas unidades ou no cortalumes, e borra `~/saefora-deploy` ao rematar.

## Preparar a máquina de copias externa

1. Instala Restic 0.17 ou posterior, crea o usuario `saefora_backup` e o
   directorio de configuración:

   ```sh
   sudo useradd --system --create-home --shell /usr/sbin/nologin saefora_backup
   sudo install -d -m 0755 /etc/saefora /usr/local/lib/saefora
   ```

2. Xera a clave dedicada e instala a súa parte pública na conta de copias do
   servidor de produción:

   ```sh
   sudo ssh-keygen -t ed25519 -N '' -C saefora-backup-machine -f /etc/saefora/backup-ssh-key
   sudo chown saefora_backup: /etc/saefora/backup-ssh-key
   ```

3. Engade a clave de host do servidor ao `known_hosts` de `saefora_backup`,
   comparando a súa pegada coa que mostra o propio servidor con
   `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`. Unha clave descoñecida
   fai fallar a copia.
4. Crea `/etc/saefora/restic-password` cun contrasinal longo, modo `0600` e
   propiedade de `saefora_backup`, e garda unha copia fóra das dúas
   máquinas: sen el a copia non se pode ler.
5. Crea `/etc/saefora/backup.env` desde
   [`backup.env.example`](../../deploy/env/backup.env.example) e
   `/etc/saefora/telegram.env` (propietario `root:root` e modo `0600`) con
   `SAEFORA_ALERT_HOST=backup-host`. Crea o
   directorio de `RESTIC_REPOSITORY` propiedade de `saefora_backup` e
   inicializa alí o repositorio como ese usuario, coas variables de
   `backup.env` cargadas:

   ```sh
   restic init
   ```

6. Desde unha copia do repositorio, instala o script e as unidades e fai a
   primeira copia a man:

   ```sh
   sudo install -m 0755 deploy/backup/pull-backup.sh /usr/local/lib/saefora/
   sudo install -m 0644 deploy/backup/saefora-backup-pull.service deploy/backup/saefora-backup-pull.timer /etc/systemd/system/
   sudo systemctl daemon-reload
   sudo systemctl start saefora-backup-pull.service
   sudo systemctl enable --now saefora-backup-pull.timer
   ```

7. Configura os monitores segundo [vixiar a produción](monitor-production.md).

## Ensaio trimestral de restauración

Cada tres meses, e antes de reprovisionar, restaura a última copia nunha base
apartada do servidor de produción, sen tocar a viva:

1. Na máquina de copias externa, extrae a última copia e anota a súa identificación:

   ```sh
   restic snapshots --tag saefora --latest 1
   restic dump --tag saefora latest saefora.dump > saefora.dump
   ```

2. Cópiaa ao servidor de produción e restáuraa:

   ```sh
   sudo /opt/saefora/current/deploy/backup/restore-backup.sh \
     --confirm-restore --dump /ruta/absoluta/saefora.dump \
     --database saefora_drill --owner saefora
   ```

3. Comproba que remata con `schema version <n> matches the release`. Un
   esquema distinto é normal só se houbo migracións despois da copia.
4. Borra a base de proba e as copias do volcado:

   ```sh
   sudo runuser -u postgres -- dropdb saefora_drill
   ```

5. Anota a data, a instantánea, a duración e o resultado. Un ensaio fallido
   trátase coma unha copia fallida.

Unha vez ao ano, comproba tamén os datos do repositorio, non só a súa
estrutura, con `restic check --read-data-subset=10%`.

## Revisións periódicas

- Os límites do cortalumes (20 conexións novas por segundo e 64 simultáneas
  por enderezo) e os tempos máximos dos traballos son valores iniciais:
  revísaos co uso real.
- Borra a man as versións e os volcados previos que xa non fagan falta;
  véxase [despregar e reverter](deploy-and-rollback.md#limpeza).

Volver ás [guías](README.md).
