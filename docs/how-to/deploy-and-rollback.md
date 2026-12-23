# Despregar e reverter unha versión

[English](../en/how-to/deploy-and-rollback.md)

Un despregamento compila todo na máquina de operación e leva unha versión nova a produción cunha soa orde: o servidor non compila nada nin accede ao rexistro de npm. Node.js só se usa alí para a [rexeneración nocturna](#rexeneración-nocturna-da-web). Esta guía asume un servidor preparado segundo o [runbook dos servidores](operate-servers.md).

## Requisitos

Na máquina de operación:

- O repositorio no commit que queres despregar, Go, Node.js coas dependencias de `web` (`npm --prefix web ci`) e `rsync`.
- OpenSSH 10 ou posterior, a clave privada de `saefora_deploy` e a clave de host do servidor nun `known_hosts` (unha clave descoñecida curta a conexión).

No servidor, o que deixa [`provision-vps.sh`](../../deploy/bootstrap/provision-vps.sh): `/opt/saefora/releases/` (`root:saefora_deploy`, modo `1775`), `/usr/local/sbin/saefora-activate` e a regra `sudo` que só permite executalo, as unidades `systemd` instaladas, `/etc/saefora/saefora.env` cun `DATABASE_URL` de nome de base e usuario simples, `rsync` e PostgreSQL accesible a `postgres` por autenticación *peer*.

Todas as conexións SSH do despregamento esixen intercambio híbrido post-cuántico (`mlkem768x25519-sha256` ou `sntrup761x25519-sha512@openssh.com`), cifrado autenticado (`chacha20-poly1305` ou `aes256-gcm`) e MAC *encrypt-then-MAC* SHA-2.

## Configuración privada

Podes gardar o destino e a identidade SSH nun ficheiro fóra do repositorio e pasalo con `--env-file`. Lese liña a liña como datos: só acepta liñas baleiras, comentarios `#` e claves `CLAVE=valor` sen comiñas; calquera outra cousa falla antes de compilar.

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

Cada despregamento inclúe unha versión das páxinas de rutas. Escolle exactamente unha destas opcións:

- `--cold-start`: para o primeiro despregamento, cando aínda non hai API. Xera o sitio co catálogo baleiro (`build:routes --empty-catalog`), sen conectarse a ningunha API.
- `--auto-web`: para despregamentos normais. Abre un túnel SSH temporal desde o porto local ao `127.0.0.1:8080` do servidor (o único destino que `saefora_deploy` pode reenviar), xera as páxinas contra a API de produción e pecha o túnel ao rematar, mesmo se falla.
- `--web <directorio>`: unha versión xa xerada á man, por exemplo `"$ROUTE_PAGES_DIR/current"` tras `npm --prefix web run build:routes -- --api-base <API local> --output "$ROUTE_PAGES_DIR"`.

Con `--cold-start` e `--auto-web`, a saída xérase nun directorio temporal que se borra ao acabar. Os detalles da xeración e das comprobacións están en [xerar as páxinas das rutas](generate-route-pages.md).

## 2. Despregar

```sh
deploy/scripts/deploy.sh --env-file "$SAEFORA_DEPLOY_ENV" --auto-web
```

`SAEFORA_DEPLOY_ENV` é o ficheiro privado; sen el, pasa `--host saefora_deploy@servidor`. O script xera primeiro a web; despois compila `api`, `worker`, `admin`, `goose` e o Caddy fixado para `linux/amd64` (`GOARCH` cambia a arquitectura), reúne a configuración de Caddy, o aviso de fallos, os scripts de copia/restauración, as migracións, a web e o xerador (`generator/`: o código da web coas dependencias de produción instaladas para `linux` e a arquitectura escollida), e súbeo todo cun único `rsync` sen `sudo` a `/opt/saefora/releases/<id>/`. O identificador por defecto é a data UTC máis o commit (`20261203T101500Z-0123456789ab`); `--release-id` fíxao á man. Non sobrescribe un identificador existente.

Despois chama no servidor a `sudo -n /usr/local/sbin/saefora-activate <id>`, a copia instalada por root de [`activate.sh`](../../deploy/scripts/activate.sh), que:

1. Rexeita a versión se trae ligazóns simbólicas ou calquera entrada que non sexa ficheiro normal ou directorio. Pásaa a root sen permiso de escritura para terceiros e comproba que non falta nada.
2. Valida Caddy como `saefora-caddy` e consulta as migracións pendentes como `saefora` (ningún binario subido corre como root). Se hai migracións pendentes, garda un volcado en `/var/backups/saefora/pre-deploy/`.
3. Detén a API, aplica as migracións pendentes como `saefora`, move a ligazón `current` á nova versión de forma atómica e arrinca a API e Caddy.
4. Espera ata uns 60 segundos a que `/api/v1/health/ready` responda `ready`.

Se todo vai ben, sae con estado `0` e imprime `activated <id>`. Durante o corte, a API queda inaccesible uns segundos e a monitorización pode rexistralo; se coincide cun temporizador, ese traballo pode avisar por Telegram e reintentarase na seguinte pasada por ser idempotente.

Antes de subir comproba que o `saefora-activate` instalado admite a rexeneración; se non, volve executar [`provision-vps.sh`](../../deploy/bootstrap/provision-vps.sh) no servidor. Ao activar, cada versión recibe o seu estado web en `/var/lib/saefora-web/<id>/`, que comeza na web despregada; só se conservan o da versión activa e o da anterior.

## Rexeneración nocturna da web

`saefora-web-regenerate.timer` (03:00 UTC) executa [`regenerate.sh`](../../deploy/scripts/regenerate.sh) como `saefora-web`, sen segredos, base de datos nin rede fóra do *loopback*. Xera as páxinas desde a API local co código da versión activa e cambia a web de forma atómica; se falla, segue servindo a anterior e avisa por Telegram. Conserva a xeración activa e a anterior, non se executa durante un despregamento e o despregamento detéñao antes do corte.

`provision-vps.sh` instala Node.js 24.19.0 verificado por SHA-256 en `/opt/saefora/node` e xera a clave pública de IndexNow en `/etc/saefora/indexnow/<clave>.txt`. Non definas `SAEFORA_INDEXNOW_DIR` en `caddy.env`: só cambia onde Caddy busca a clave, mentres a provisión e o notificador seguen usando `/etc/saefora/indexnow`. Nun servidor preparado antes de que existisen estes pasos, volve executar `provision-vps.sh`, desprega e activa o temporizador con `sudo systemctl enable --now saefora-web-regenerate.timer`. Tras cada rexeneración correcta, `saefora-indexnow.service` execútase vía `OnSuccess=` como `saefora-web` (sen segredos nin acceso á base, pero con saída HTTPS), calcula unha pegada do HTML público de cada URL do sitemap (ignorando `buildId` e o token de publicación rotado) e envía só as URL engadidas, cambiadas ou eliminadas desde `https://saefora.com`. O estado aceptado (`200` ou `202`) gárdase en `/var/lib/saefora-indexnow/state.json`; calquera outra resposta queda rexistrada e reinténtase a noite seguinte sen afectar á web.

## Que pasa se falla

| Momento do fallo | Estado final | Que facer |
|---|---|---|
| Túnel, xeración web, compilación, comprobación ou subida | A versión activa e os servizos non cambian. Unha subida cortada deixa só un directorio sen ligar en `releases/`. | Corrixe a causa e repite; o seguinte intento usa outro ID. |
| Validación de Caddy ou lectura de migracións | Nada activo cambiou. | Mira [diagnosticar as migracións](#diagnosticar-as-migracións). |
| Migracións fallidas | A versión anterior segue activa coa API rearrincada. A base pode quedar migrada a medias. | Segue a orde de restauración que imprime o script. |
| Dispoñibilidade sen migracións | Volta automática á versión anterior e nova comprobación: `rolled back to <id>`. | Revisa a versión nova; produción segue coa anterior. |
| Dispoñibilidade con migracións | A versión nova queda activa porque o esquema xa cambiou, e imprímese a orde de restauración. | Decide se restaurar segundo a seguinte sección. |

A dispoñibilidade non depende de MeteoSIX, así que unha caída do provedor non dispara unha volta atrás falsa. Avisa o monitor de frescura e `worker forecast sync`; consulta [vixiar a produción](monitor-production.md).

## Restaurar a base despois dunha migración

Restaurar descarta todo o escrito desde o volcado previo, así que nunca é automático. `activate.sh` imprime a orde exacta; execútaa no servidor un administrador, non `saefora_deploy`. Usa a copia instalada por root de [`rollback.sh`](../../deploy/scripts/rollback.sh) (`/usr/local/sbin/saefora-rollback`) xunto con [`host-release.sh`](../../deploy/scripts/host-release.sh) en `/usr/local/lib/saefora/`:

```sh
sudo /usr/local/sbin/saefora-rollback \
  --confirm-db-restore \
  --dump /var/backups/saefora/pre-deploy/<instante>-<nova>.dump \
  --release <anterior>
```

Usa sempre unha ruta absoluta para o volcado. O script detén a API, borra e recrea a base como `postgres`, restaura nunha transacción, volve apuntar `current` á versión indicada e espera a dispoñibilidade. Se a restauración falla, a base queda baleira e a API parada: restaura entón a última copia segundo [copiar e restaurar a base](backup-and-restore.md).

## Diagnosticar as migracións

`activate.sh` oculta a saída de `goose status` para non filtrar datos da conexión e só mostra `cannot read the migration status`. Para ver o erro real no servidor (sen pegar a saída en sitios públicos), executa o `goose` da versión como `saefora`, nunca como root:

```sh
sudo sh -c 'release=/opt/saefora/releases/<id>
  GOOSE_DRIVER=postgres \
  GOOSE_DBSTRING="$(sed -n "s/^DATABASE_URL=//p" /etc/saefora/saefora.env | tail -n 1)" \
  runuser -u saefora -- "$release/bin/goose" -dir "$release/db/migrations" status'
```

## Volver a unha versión anterior sen tocar a base

Só é seguro se a versión de destino espera exactamente o mesmo esquema ca a activa (a API non queda dispoñible cun esquema distinto). Cando non hai migracións polo medio, desprega o commit anterior coa mesma orde: crea unha versión nova e conserva todas as garantías do corte.

## Limpeza

Ningún script borra versións antigas, subidas parciais nin volcados previos. Consérvaos mentres fagan falta para volver atrás e bórraos á man, nunca a versión á que apunta `current`:

```sh
readlink /opt/saefora/current
ls -1t /opt/saefora/releases/ /var/backups/saefora/pre-deploy/
```

Volver ás [guías](README.md).
