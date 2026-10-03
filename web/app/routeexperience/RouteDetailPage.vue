<script setup lang="ts">
/**
 * Route detail of the current URL for one locale: reads the guarded static
 * publication during generation, describes the shown route in the document
 * head and presents it with RouteDetail.
 */
import { shallowRef } from 'vue'

import type { Locale } from '../i18n/messages'
import RouteDetail from './RouteDetail.vue'
import { detailHead, readStaticPublication, routeIdParam } from './detail-page'
import type { RoutePublication } from './route-publication'

const props = defineProps<{
  locale: Locale
}>()

// The id always comes from the browser URL, so a shared loading shell serves
// every route; only generation supplies a static publication.
const routeId = routeIdParam(useRoute().params.id)
const { data: initial } = await useAsyncData(
  `route-publication:${routeId}`,
  () => readStaticPublication(routeId),
)
const shown = shallowRef<RoutePublication | undefined>(initial.value ?? undefined)

// Without a static publication this render is the generic shell shared by
// every route. Nuxt's client router would otherwise resume at the rendered
// placeholder path instead of the requested URL.
if (import.meta.server && !initial.value) {
  useNuxtApp().payload.path = undefined
}

useHead(() => detailHead(props.locale, shown.value))
</script>

<template>
  <RouteDetail
    :locale="locale"
    :route-id="routeId"
    :initial="initial ?? undefined"
    @shown="shown = $event"
  />
</template>
