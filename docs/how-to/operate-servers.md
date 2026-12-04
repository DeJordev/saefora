# Preparar e manter os servidores

Este runbook prepara desde cero o servidor de produción e a máquina de copias
externa, que tamén fai a monitorización externa, e describe as comprobacións
periódicas. O servidor de produción prepárase cun script que se executa nel;
o resto dos pasos son manuais. Ningún script do repositorio se conecta a un
servidor salvo o [despregamento](deploy-and-rollback.md) e a
[copia](backup-and-restore.md).
Os valores reais (hosts, claves, contrasinais, chats) só existen nos
servidores; nunca se gardan no repositorio.

| Máquina | Contido |
|---|---|
| Produción | PostgreSQL 18 con PostGIS 3.7, Caddy fixado, binarios Go, versións web estáticas, temporizadores `systemd` e `nftables`. Sen Node.js nin código fonte. |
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

O servidor parte dun Debian 13 (`trixie`) recén instalado, cun administrador
que entra por SSH cunha clave `ed25519` e usa `sudo`.
[`provision-vps.sh`](../../deploy/bootstrap/provision-vps.sh) prepárao e
endurece; pódese repetir, e unha segunda execución non cambia nada.

### Antes de executalo

Na máquina de operación, xera fóra do repositorio a clave da conta de
despregamento e sobe ao administrador a configuración e a clave pública:

```sh
ssh-keygen -t ed25519 -C saefora-deploy -f ~/.ssh/saefora_deploy_ed25519
rsync -r deploy/ "$SAEFORA_ADMIN:saefora-deploy/"
scp ~/.ssh/saefora_deploy_ed25519.pub "$SAEFORA_ADMIN:saefora-deploy/deploy.pub"
```

A clave pública da [máquina de copias externa](#preparar-a-máquina-de-copias-externa)
súbese igual como `backup.pub`; se aínda non existe, omite `--backup-key` e
volve executar o script cando a teñas. Se o SSH non vai escoitar no porto 22,
cambia `Port` en [`10-saefora-hardening.conf`](../../deploy/sshd/10-saefora-hardening.conf)
e `ssh_port` en [`saefora.nft`](../../deploy/nftables/saefora.nft) antes de
executalo.

### Executar

Garda unha segunda sesión SSH aberta e, no servidor:

```sh
sudo sh ~/saefora-deploy/bootstrap/provision-vps.sh --admin "$USER" \
  --deploy-key ~/saefora-deploy/deploy.pub --backup-key ~/saefora-deploy/backup.pub
```

Antes de cambiar nada comproba que o servidor é Debian 13, que se executa
como root e que o administrador xa ten unha clave `ed25519` autorizada e cada
ficheiro de clave leva exactamente unha `ed25519`, o único tipo que `sshd`
acepta despois. Se algo falla, remata con estado 2 sen tocar o servidor. Logo:

1. Instala de Debian `rsync`, `curl`, `sudo`, `nftables`,
   `unattended-upgrades` e `systemd-timesyncd`, e PostgreSQL 18 con PostGIS
   desde o repositorio oficial PGDG.
2. Pon o reloxo en UTC sincronizado e aplica o endurecemento do núcleo
   ([`sysctl`](../../deploy/sysctl/90-saefora-hardening.conf)) e as
   [actualizacións de seguridade automáticas](../../deploy/apt/50unattended-upgrades-saefora),
   que nunca reinician o servidor.
3. Crea as contas `saefora`, `saefora-caddy`, `saefora_backup` e
   `saefora_deploy`, e `/opt/saefora/releases` de `root:saefora_deploy` con
   modo `1775`.
4. Crea os roles `saefora`, sen superusuario, e `saefora_backup`, que le con
   `pg_read_all_data` e entra por autenticación *peer* local, a base `saefora`
   e a extensión PostGIS, que a primeira migración non pode crear sen
   superusuario.
5. Crea `/etc/saefora/saefora.env` (`root:saefora`, `0640`) cun contrasinal da
   base e unha `ROUTE_PUBLICATION_TOKEN_KEY` novos, que non mostra, e
   `/etc/saefora/telegram.env` (`root:root`, `0600`). Nunca reescribe un
   ficheiro que xa existe: o contrasinal do seu `DATABASE_URL` pasa a ser o do
   rol `saefora`.
6. Instala como root, fóra das versións subidas, `saefora-activate`,
   `saefora-rollback`, o comando forzado `saefora-vps-export-backup` e a
   biblioteca que comparten, e as unidades `systemd`; habilita a API e Caddy
   sen arrincalos, porque aínda non hai versión.
7. Comproba con `nft -c` e carga o cortalumes, e inclúeo en
   `/etc/nftables.conf` para o arranque.
8. Instala as claves autorizadas de `saefora_deploy` e `saefora_backup`,
   propiedade de root para que as contas non poidan cambialas; a de copias
   coa forma de [`authorized_keys.example`](../../deploy/backup/authorized_keys.example).
   Despois instala a regra [`sudoers`](../../deploy/sudoers/saefora-deploy),
   validada con `visudo -cf`, que só permite a `saefora_deploy` executar
   `saefora-activate` como root.
9. Por último instala o endurecemento de `sshd` e `05-saefora-admin.conf`, que
   mantén o administrador en `AllowUsers`, só se `sshd -t` os acepta, e recarga
   `sshd`.
10. Remata con `SAEFORA_HOST_VERIFY=1 host-config.test.sh` e
    `provisioned`. Mentres non hai versión as unidades non se poden verificar,
    porque os seus comandos chegan con ela.

Antes de pechar a sesión aberta, comproba desde a máquina de operación que o
administrador entra nunha sesión nova e que a conta de despregamento só ten
o seu comando:

```sh
ssh -i ~/.ssh/saefora_deploy_ed25519 saefora_deploy@servidor sudo -n -l
```

A conta `saefora_deploy` sobe cada versión sen `sudo` a un directorio novo de
`/opt/saefora/releases`. O bit *sticky* impide que borre ou renomee as
versións que xa pasaron a root. `saefora-activate` nunca executa como root un
ficheiro dunha versión subida: valida Caddy como `saefora-caddy` e aplica as
migracións como `saefora`. Volve executar o script cando cambien os scripts,
as unidades ou a configuración de `deploy/`.

A política do cortalumes limita por cliente as conexións SSH novas (6 por
minuto, ráfaga de 10) e as HTTP(S), e non garda enderezos en disco.

### Ambiente

Completa no servidor os valores baleiros dos ficheiros que creou o script,
como mínimo `METEOSIX_API_KEY`:

| Ficheiro | Plantilla | Propietario e modo |
|---|---|---|
| `/etc/saefora/saefora.env` | `production.env.example` | `root:saefora`, `0640` |
| `/etc/saefora/telegram.env` | `telegram.env.example`, con `SAEFORA_ALERT_HOST=vps` | `root:root`, `0600` |
| `/etc/saefora/caddy.env` | Opcional, creado a man: variables do [`Caddyfile`](../../deploy/caddy/Caddyfile) para outra orixe | `root:root`, `0644` |

As plantillas están en [`deploy/env`](../../deploy/env) e cada variable da
aplicación en [variables de ambiente](../reference/environment.md). Cambiar
`ROUTE_PUBLICATION_TOKEN_KEY` cambia todos os tokens públicos de publicación.

### Primeira versión e temporizadores

Fai o primeiro [despregamento](deploy-and-rollback.md) con `--cold-start`, que
xera a web co catálogo baleiro sen precisar a API, e volve executar
`provision-vps.sh` coas mesmas opcións: agora verifica tamén as unidades.
Coa versión activa e dispoñible:

```sh
sudo systemctl enable --now saefora-forecast-sync.timer saefora-observations-sync.timer \
  saefora-forecast-prune.timer saefora-route-reconcile.timer
systemctl list-timers 'saefora-*'
```

Os despregamentos seguintes usan `--auto-web`. A sincronización da predición
só traballa cos obxectivos rexistrados; véxase
[xestionar obxectivos de predición](manage-forecast-targets.md).

### Comprobar a configuración no servidor

Cada execución de `provision-vps.sh` remata validando as unidades, a política
e o endurecemento co propio Linux do servidor. Para comprobalo sen instalar
nada:

```sh
sudo SAEFORA_HOST_VERIFY=1 sh ~/saefora-deploy/host-config.test.sh
```

Debe rematar con `host-config: all checks passed`. Borra `~/saefora-deploy`
ao rematar.

### Criptografía

| Canle | Protección | Estado post-cuántico |
|---|---|---|
| HTTPS ([`Caddyfile`](../../deploy/caddy/Caddyfile)) | Só TLS 1.3; intercambio `X25519MLKEM768`, con `X25519` para clientes que non o teñen | Intercambio híbrido; certificado ACME clásico |
| SSH (administración, despregamento e copias) | Intercambio `mlkem768x25519-sha256` ou `sntrup761x25519-sha512@openssh.com`, cifrado `chacha20-poly1305` ou `aes256-gcm`, MAC SHA-2 *encrypt-then-MAC*; só claves `ed25519` | Intercambio híbrido; claves de host e de usuario clásicas |
| Copias en repouso (Restic) | AES-256 en modo CTR con Poly1305-AES e clave derivada con `scrypt` | Simétrico de 256 bits, sen criptografía de clave pública |

O intercambio híbrido protexe xa a confidencialidade do tráfico gravado
fronte a un descifrado cuántico futuro. As sinaturas seguen sendo clásicas:
OpenSSH aínda non ofrece claves de host nin de usuario post-cuánticas
estables, e Let's Encrypt non emite en produción certificados con sinaturas
post-cuánticas (*Merkle Tree Certificates*). A autenticación depende de
`ed25519` e da clave do certificado ata que existan.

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
