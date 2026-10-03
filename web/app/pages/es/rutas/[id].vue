<script setup lang="ts">
import { shallowRef } from 'vue'

import { messages } from '../../../i18n/messages'
import RouteDetail from '../../../routeexperience/RouteDetail.vue'
import { detailHead, readStaticPublication, routeIdParam } from '../../../routeexperience/detail-page'
import type { RoutePublication } from '../../../routeexperience/route-publication'

defineOptions({ name: 'SpanishRouteDetailPage' })

// The id always comes from the browser URL, so a shared loading shell serves
// every route; only generation supplies a static publication.
const routeId = routeIdParam(useRoute().params.id)
const { data: initial } = await useAsyncData(
  `route-publication:${routeId}`,
  () => readStaticPublication(routeId),
)
const shown = shallowRef<RoutePublication | undefined>(initial.value ?? undefined)

useHead(() => detailHead('es', shown.value))
</script>

<template>
  <header>{{ messages.es.brand }}</header>
  <main>
    <RouteDetail
      locale="es"
      :route-id="routeId"
      :initial="initial ?? undefined"
      @shown="shown = $event"
    />
  </main>
  <footer />
</template>
