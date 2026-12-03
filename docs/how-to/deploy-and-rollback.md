# Despregar e reverter unha versión

Un despregamento leva unha versión nova ao servidor de produción cunha soa
orde desde a máquina de operación, onde se compila todo: o servidor non ten
Node.js nin o código do repositorio. Esta guía supón un servidor xa preparado
segundo o [runbook dos servidores](operate-servers.md).

## Requisitos

Na máquina de operación:

- O repositorio no commit que se vai despregar, Go, Node.js e `rsync`.
- Acceso SSH ao servidor cunha conta que poida executar sen contrasinal
  (`sudo -n`) `rsync` e o `activate.sh` das versións subidas.

No servidor, o que prepara o runbook: `/opt/saefora/releases/`, as unidades
`systemd` instaladas, `/etc/saefora/saefora.env` cun `DATABASE_URL` de
nome de base e usuario simples, `rsync` e PostgreSQL accesible ao superusuario
local `postgres` por autenticación *peer*.

## 1. Xerar as páxinas das rutas

As páxinas das rutas xéranse coa API de produción, a través dun túnel SSH ao
seu porto de loopback. Nunha terminal, abre o túnel e déixao aberto:

```sh
ssh -N -L 18080:127.0.0.1:8080 "$SAEFORA_VPS"
```

`SAEFORA_VPS` é o destino SSH do servidor (`usuario@servidor`). Noutra
terminal, desde a raíz do repositorio:

```sh
npm --prefix web ci
npm --prefix web run build:routes -- --api-base http://127.0.0.1:18080 --output "$ROUTE_PAGES_DIR"
```

`ROUTE_PAGES_DIR` é un directorio absoluto fóra de `web` que se conserva entre
despregamentos. Se a orixe pública non é `https://saefora.com`, define tamén
`SAEFORA_SITE_ORIGIN`. Os detalles, as comprobacións de fugas e o formato da
saída están en [xerar as páxinas das rutas](generate-route-pages.md). Pecha o
túnel cando remate.

## 2. Despregar

```sh
deploy/scripts/deploy.sh --host "$SAEFORA_VPS" --web "$ROUTE_PAGES_DIR/current"
```

O script compila `api`, `worker`, `admin`, `goose` e o Caddy fixado para
`linux/amd64` (`GOARCH` cambia a arquitectura), xunta a configuración de
Caddy, o aviso de fallos, os scripts de copia e restauración, as migracións e
a versión web, e sobe todo unha soa vez a `/opt/saefora/releases/<id>/`. O
identificador por defecto é o instante UTC máis o commit
(`20261203T101500Z-0123456789ab`); `--release-id` fíxao a man. Un
identificador que xa existe no servidor non se sobrescribe.

Despois executa no servidor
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
| Compilación, comprobación ou subida | A versión activa e os servizos seguen igual. Unha subida interrompida deixa só un directorio sen ligar en `releases/`. | Corrixir a causa e repetir; o novo intento usa outro identificador. |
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
