# Revisións, publicación e recuperación das rutas

[English](../en/explanation/route-lifecycle.md)

Unha ruta ten unha identidade estable e revisións editoriais separadas. Así pódese preparar unha corrección sen tocar o que xa ve o público. O catálogo conserva procedencia, decisións e GPX orixinal, pero só serve a revisión pública vixente mentres sexa elixible.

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

Validar comproba xeometría, textos, dereitos, acceso, duración, puntos e resolucións humanas, pero non aproba. Aprobar volve validar e deixa constancia, pero tampouco publica. Publicar é outra acción explícita; cada decisión garda actor, instante, revisión e resultado.

O GPX debe conter un único track continuo en WGS 84 (os bucles valen; non se inventan unións entre segmentos). A liña completa compróbase contra a edición fixada do límite oficial de Galicia ([procedencia do artefacto](../../internal/galiciaboundary/data/README.md)). Unha saída clara bloquea a publicación; unha traza na banda de incerteza esixe un achado humano documentado (que non pode anular unha saída clara). Os duplicados probables tamén requiren resolución explícita.

A revisión esixe texto galego, dereitos demostrados, atribución, revisión do acceso, desnivel verificable e de 3 a 5 puntos ordenados do trazado. A duración prevista (minutos editoriais positivos) non ten límite de publicación; o teito de 12 horas só se aplica á valoración. A altitude dun punto é opcional. O castelán só aparece coa parella de textos revisada. Nada disto certifica que o percorrido sexa seguro nin que o acceso siga aberto.

## Contido conxelado e substitución

Validar conxela a revisión. Editar unha revisión validada, aprobada ou pública (ou corrixir unha rexeitada) abre un borrador novo ligado á orixinal sen tocar a revisión pública: a anterior segue servindo ata publicar a nova.

Antes de cambiar a revisión pública, o catálogo prepara os obxectivos de predición de todos os puntos. Cada referencia pertence a unha revisión e orde editorial inmutables. O catálogo garda os IDs devoltos polo rexistro sen escribir nas súas táboas. Se hai un fallo parcial, a intención durable e os rexistros feitos consérvanse para retomar sen publicar a medias; a revisión pública e os seus obxectivos cambian xuntos.

Como ambas as capacidades non comparten unha transacción atómica, a preparación e a retirada teñen estado recuperable propio. Substituír retira só as referencias da revisión anterior (outra orixe pode seguir monitorizando a mesma coordenada) e nunca borra o arquivo.

## Retirada, caducidade e recuperación

Unha retirada editorial saca a ruta das lecturas públicas en canto se confirma. A caducidade do permiso exclúea no instante exacto, mesmo antes da reconciliación. Restaurar require unha revisión nova validada, aprobada e publicada.

A preparación privada pode pecharse por cancelación explícita (operación interna) ou caducidade; crear outro borrador non a pecha por si só. Se unha fonte sincronizada volve ao contido público, a revisión publicada mantense e péchase a substituta pendente (se xa se publicou, devólvese un conflito reintentable).

Se falla a retirada de referencias tras un peche ou cambio público, o estado público mantense e a retirada queda pendente. `admin route reconcile` executa unha pasada acoutada para rexistrar caducidades públicas, pechar preparacións privadas caducadas e reintentar retiradas pendentes cunha orde xusta de intentos (sen planificador nin backoff propios).

## Límite público

Listaxe e detalle comproban a elixibilidade no momento da lectura, teñen un prazo de 5 segundos e envían `no-store`. Ruta inexistente, privada, retirada ou caducada devolven o mesmo `404`. A paxinación non é unha instantánea.

Non se expoñen GPX orixinal, probas privadas, auditoría, revisións privadas, referencias de predición nin categorías meteorolóxicas. O detalle non simplifica o trazado, así que un track moi grande pode esgotar o tempo de escritura nun cliente lento.

Consulta a [guía editorial](../how-to/manage-routes.md), a [referencia HTTP](../reference/http-api.md) e o [esquema](../reference/schema.md#catálogo-de-rutas).
