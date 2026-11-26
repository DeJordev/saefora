# Revisións, publicación e recuperación das rutas

Unha ruta ten unha identidade estable e revisións editoriais distintas. Separar
ambas permite preparar unha corrección sen cambiar o que xa consulta o público.
O catálogo conserva procedencia, decisións e orixinal GPX, pero só expón a
revisión pública vixente que segue sendo elixible.

## Da entrada privada á publicación

```mermaid
flowchart LR
    import[Importación] --> draft[Borrador]
    draft --> validated[Validada]
    validated --> approved[Aprobada]
    approved --> published[Publicada]
    draft --> rejected[Rexeitada]
    validated --> rejected
    rejected --> correction[Novo borrador]
    published --> withdrawn[Retirada]
    withdrawn --> correction
```

A validación comproba xeometría, datos editoriais, dereitos, acceso, duración,
puntos e resolucións humanas necesarias. Non aproba. A aprobación revalida os
requisitos e rexistra unha decisión, pero segue sen publicar. Un mesmo actor
pode realizar varias decisións; cada unha conserva actor, instante, revisión e
resultado. A publicación é outra acción explícita.

O GPX debe conter un track continuo e usable en WGS 84; non se inventan
conexións entre segmentos separados. Os bucles son válidos. A liña completa
compróbase contra unha edición identificada do límite oficial de Galicia,
coa [procedencia do artefacto](../../internal/galiciaboundary/data/README.md).
Unha saída clara bloquea a publicación; unha liña na banda de incerteza precisa
un achado humano documentado que non pode anular unha saída clara. Os duplicados
probables tamén necesitan resolución explícita, sen fusionar identidades en
silencio.

A revisión require texto galego, dereitos de publicación demostrados,
atribución, revisión do acceso, desnivel verificable e tres a cinco puntos
ordenados do trazado. A duración prevista conserva os minutos editoriais e
debe ser positiva,
sen límite de publicación por duración. O límite de 12 horas pertence á
valoración de condicións; non impide publicar nin consultar a ruta. A altitude
dun punto é opcional.
O castelán aparece só coa parella de textos revisada, sen tradución automática.
Nada disto certifica que o percorrido sexa seguro nin que o acceso siga permitido.

## Contido conxelado e substitución

Validar conxela o contido. Editar unha revisión validada, aprobada ou pública
crea outro borrador ligado á orixinal. Corrixir unha revisión rexeitada tamén
comeza outro borrador; a decisión e o contido rexeitados permanecen intactos.
Editar non substitúe a revisión pública: a anterior continúa dispoñible ata
validar, aprobar e publicar expresamente a nova.

Antes do cambio público, o catálogo prepara os obxectivos de predición de todos
os puntos. Cada referencia pertence a unha revisión e unha orde editorial
inmutables. O catálogo garda os identificadores devoltos polo rexistro, pero
non modifica directamente as súas táboas. Un fallo parcial conserva a intención
durable e os rexistros xa feitos para poder continuar sen publicar a medias.
A revisión pública e os seus obxectivos cambian xuntos; un fallo previo ao
cambio conserva a revisión anterior e as súas referencias utilizables.

As dúas capacidades non comparten unha transacción atómica para todos os efectos.
Por iso a preparación e a retirada teñen estado recuperable propio. Unha
substitución retira só as referencias da revisión anterior; outra procedencia
pode manter monitorizada a mesma coordenada. O arquivo non se elimina.

## Retirada, caducidade e recuperación

Unha retirada editorial deixa a ruta fóra das lecturas públicas ao confirmar
a transacción. A caducidade do permiso exclúea desde o instante exacto, mesmo
antes de executar a reconciliación. Restaurar require outro borrador validado,
aprobado e publicado; non se reactiva a revisión retirada.

A preparación privada pode pecharse por cancelación explícita ou caducidade;
unha revisión pechada non pode publicarse. A cancelación é unha operación
interna, sen orde administrativa propia. Crear outro borrador non cancela por
si só a preparación anterior.

Se unha fonte sincronizada volve ao contido público, a revisión publicada
mantense e péchase a substituta pendente, incluso antes de preparar os seus
obxectivos. Se a substituta xa se publicou, a sincronización informa dun
conflito que se pode reintentar. Se máis adiante reaparece o contido da
revisión pechada, valídase como unha revisión nova.

A retirada de referencias ocorre despois do peche ou cambio público. Se falla,
o estado público correcto mantense e a retirada queda pendente. `admin route
reconcile` executa unha pasada limitada que rexistra caducidades públicas,
pecha preparacións privadas caducadas e reintenta retiradas pendentes. Todas
comparten un orzamento de revisións e unha orde durable de intentos; un fallo
anterior á confirmación non debe monopolizar as seguintes pasadas. Non hai
planificador nin backoff: a execución periódica aínda require operación externa.

## Límite público

A listaxe serve resumos paginados e unha extensión espacial; o detalle serve a
xeometría completa e atribución pública. Ambos comproban a elixibilidade no
instante da lectura, teñen un prazo de cinco segundos e usan `no-store`.
Unha ruta inexistente, privada, retirada ou caducada produce o mesmo 404 no
detalle. A continuación do listado non é unha instantánea do catálogo.

Non se expoñen o GPX orixinal, probas privadas de permisos, auditoría,
revisións privadas nin referencias de predición. Tampouco hai categorías
meteorolóxicas ou descarga pública do GPX. O detalle non simplifica o trazado;
un track grande pode esgotar o tempo de escritura nun cliente lento.

Consulta a [guía editorial](../how-to/manage-routes.md), a
[referencia HTTP](../reference/http-api.md) e o
[esquema](../reference/schema.md#catálogo-de-rutas) para os contratos exactos.
