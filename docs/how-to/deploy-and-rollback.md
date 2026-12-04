# Despregar e reverter unha versión

Un despregamento leva unha versión nova ao servidor de produción cunha soa
orde desde a máquina de operación, onde se compila todo: o servidor non ten
Node.js nin o código do repositorio. Esta guía supón un servidor xa preparado
segundo o [runbook dos servidores](operate-servers.md).

## Requisitos

Na máquina de operación:

- O repositorio no commit que se vai despregar, Go, Node.js coas dependencias
  de `web` (`npm --prefix web ci`) e `rsync`.
- OpenSSH 10 ou posterior, a clave privada da conta `saefora_deploy` e a
  clave de host do servidor xa gardada nun `known_hosts`: unha clave
  descoñecida fai fallar a conexión.

No servidor, o que deixa
[`provision-vps.sh`](../../deploy/bootstrap/provision-vps.sh) segundo o
runbook: `/opt/saefora/releases/` de
`root:saefora_deploy` con modo `1775`, `/usr/local/sbin/saefora-activate` e
a regra de `sudo` que só permite executalo, as unidades `systemd`
instaladas, `/etc/saefora/saefora.env` cun `DATABASE_URL` de nome de base e
usuario simples, `rsync` e PostgreSQL accesible ao superusuario local
`postgres` por autenticación *peer*.

Todas as conexións SSH do despregamento esixen o intercambio de claves
híbrido post-cuántico (`mlkem768x25519-sha256` ou
`sntrup761x25519-sha512@openssh.com`), cifrado autenticado
(`chacha20-poly1305` ou `aes256-gcm`) e MAC *encrypt-then-MAC* SHA-2.

## Configuración privada

O destino e a identidade SSH poden ir nun ficheiro de entorno fóra do
repositorio, que se pasa con `--env-file`. Lese como datos, liña a liña: só
admite liñas baleiras, comentarios `#` e estas claves `CLAVE=valor`, sen
comiñas; calquera outra cousa fai fallar a orde antes de compilar.

| Clave | Uso |
|---|---|
| `SAEFORA_DEPLOY_HOST` | Destino SSH, `saefora_deploy@servidor`. |
| `SAEFORA_DEPLOY_SSH_PORT` | Porto SSH do servidor (por defecto `22`). |
| `SAEFORA_DEPLOY_SSH_KEY` | Ruta absoluta da clave privada de `saefora_deploy`. |
| `SAEFORA_DEPLOY_KNOWN_HOSTS` | Ruta absoluta do `known_hosts` coa clave do servidor. |
| `SAEFORA_DEPLOY_TUNNEL_PORT` | Porto local do túnel de `--auto-web` (por defecto `18080`). |
| `SAEFORA_SITE_ORIGIN` | Orixe pública para `robots.txt` e `sitemap.xml`. |

As rutas non poden levar espazos. `--host` ten prioridade sobre o ficheiro.

## 1. Escoller a orixe da web

Cada despregamento leva unha versión das páxinas das rutas, e a orde acepta
exactamente unha destas orixes:

- `--cold-start`, para o primeiro despregamento, cando aínda non hai API:
  xera unha versión completa co catálogo baleiro
  (`build:routes --empty-catalog`), sen conectarse a ningunha API.
- `--auto-web`, para os despregamentos habituais: abre un túnel SSH
  efémero desde o porto local ao `127.0.0.1:8080` do servidor, o único
  destino que a conta de despregamento pode reenviar, xera as páxinas coa
  API de produción e pecha o túnel ao rematar a xeración, mesmo se falla.
- `--web <directorio>`, unha versión xa xerada a man, por exemplo
  `"$ROUTE_PAGES_DIR/current"` tras
  `npm --prefix web run build:routes -- --api-base <API local> --output "$ROUTE_PAGES_DIR"`.

Con `--cold-start` e `--auto-web` a versión xérase nun directorio temporal
que se borra ao rematar. Os detalles da xeración, as comprobacións de fugas
e o formato da saída están en
[xerar as páxinas das rutas](generate-route-pages.md).

## 2. Despregar

```sh
deploy/scripts/deploy.sh --env-file "$SAEFORA_DEPLOY_ENV" --auto-web
```

`SAEFORA_DEPLOY_ENV` é o ficheiro de entorno privado; sen el, indica
`--host saefora_deploy@servidor`. A orde xera primeiro a web; despois
compila `api`, `worker`, `admin`, `goose` e o Caddy fixado para
`linux/amd64` (`GOARCH` cambia a arquitectura), xunta a configuración de
Caddy, o aviso de fallos, os scripts de copia e restauración, as migracións e
a versión web, e sobe todo unha soa vez con `rsync`, sen `sudo`, a
`/opt/saefora/releases/<id>/`. O identificador por defecto é o instante UTC
máis o commit (`20261203T101500Z-0123456789ab`); `--release-id` fíxao a man.
Un identificador que xa existe no servidor non se sobrescribe.

Despois executa no servidor `sudo -n /usr/local/sbin/saefora-activate <id>`,
a copia instalada por root de
[`activate.sh`](../../deploy/scripts/activate.sh), que:

1. Rexeita a versión se contén ligazóns simbólicas ou calquera cousa que non
   sexa un ficheiro normal ou un directorio. Despois pásaa a root, sen
   permiso de escritura para ninguén máis, e comproba que está completa.
2. Valida a configuración de Caddy como `saefora-caddy` e le as migracións
   pendentes como `saefora`: ningún binario subido se executa como root. Se
   hai migracións pendentes, garda un volcado da base en
   `/var/backups/saefora/pre-deploy/`.
3. Detén a API, aplica as migracións pendentes como `saefora`, cambia a
   ligazón `current` á versión nova nunha operación atómica e arrinca a API e
   Caddy.
4. Agarda ata uns 60 segundos a que `/api/v1/health/ready` responda `ready`.

A orde remata con estado `0` e a mensaxe `activated <id>`. Durante o corte, a
API non responde uns segundos e a monitorización pode notalo; un temporizador
que coincida co corte pode fallar e avisar por Telegram. Os traballos son
idempotentes e a seguinte execución repíteo.

## Que pasa se falla

| Momento do fallo | Estado final | Que facer |
|---|---|---|
| Túnel, xeración da web, compilación, comprobación ou subida | A versión activa e os servizos seguen igual. Unha subida interrompida deixa só un directorio sen ligar en `releases/`. | Corrixir a causa e repetir; o novo intento usa outro identificador. |
| Validación de Caddy ou lectura das migracións | Igual: nada activo cambiou. | Ver [diagnosticar as migracións](#diagnosticar-as-migracións). |
| Migracións fallidas | A versión anterior segue activa, coa API arrincada de novo. A base pode quedar migrada en parte. | Seguir a orde de restauración que imprime o script. |
| Dispoñibilidade sen migracións | O script volve á versión anterior e comproba de novo a dispoñibilidade: `rolled back to <id>`. | Investigar a versión nova; a produción segue coa anterior. |
| Dispoñibilidade con migracións | A versión nova queda activa porque o esquema xa cambiou, e o script imprime a orde de restauración. | Decidir se restaurar; ver a seguinte sección. |

Unha dispoñibilidade correcta non depende de MeteoSIX: un fallo do provedor
non provoca unha volta atrás falsa. Avisa o monitor de frescura e o fallo de
`worker forecast sync`; véxase [vixiar a produción](monitor-production.md).

## Restaurar a base despois dunha migración

Restaurar descarta todo o escrito na base desde o volcado previo, por iso
nunca ocorre só. A orde exacta imprímea `activate.sh`; ten esta forma e
execútaa no servidor unha persoa administradora, non a conta de
despregamento. Usa a copia de
[`rollback.sh`](../../deploy/scripts/rollback.sh) instalada por root como
`/usr/local/sbin/saefora-rollback`, xunto con
[`host-release.sh`](../../deploy/scripts/host-release.sh) en
`/usr/local/lib/saefora/`:

```sh
sudo /usr/local/sbin/saefora-rollback \
  --confirm-db-restore \
  --dump /var/backups/saefora/pre-deploy/<instante>-<nova>.dump \
  --release <anterior>
```

O volcado debe indicarse con ruta absoluta. O script detén a API, borra e
crea de novo a base como `postgres`, restaura o volcado nunha transacción,
volve ligar `current` á versión indicada e agarda a dispoñibilidade. Se a
restauración falla, a base queda baleira e a API detida: restaura entón a
última copia segundo [copiar e restaurar a base](backup-and-restore.md).

## Diagnosticar as migracións

`activate.sh` non mostra a saída de `goose status` para non expor datos da
conexión e só di `cannot read the migration status`. Para ver o motivo, no
servidor e sen pegar a saída en sitios públicos, executa o `goose` da versión
como `saefora`, nunca como root:

```sh
sudo sh -c 'release=/opt/saefora/releases/<id>
  GOOSE_DRIVER=postgres \
  GOOSE_DBSTRING="$(sed -n "s/^DATABASE_URL=//p" /etc/saefora/saefora.env | tail -n 1)" \
  runuser -u saefora -- "$release/bin/goose" -dir "$release/db/migrations" status'
```

## Volver a unha versión anterior sen tocar a base

Só é seguro cando a versión de destino espera o mesmo esquema ca a activa,
porque a API non está dispoñible cun esquema distinto. Se non hai
migracións entre as dúas, desprega de novo o commit anterior coa mesma orde
de despregamento: produce unha versión nova e conserva todas as garantías do
corte.

## Limpeza

Ningún script borra versións antigas, subidas parciais nin volcados previos.
Consérvaos mentres poidan facer falta para volver atrás e bórraos a man,
nunca a versión á que apunta `current`:

```sh
readlink /opt/saefora/current
ls -1t /opt/saefora/releases/ /var/backups/saefora/pre-deploy/
```

Volver ás [guías](README.md).
