<script setup lang="ts">
/**
 * Route detail of the current URL for one locale: reads the guarded static
 * publication and its territory links during generation, describes the shown route in the document
 * head and presents it with RouteDetail. The URL's `date` is handed over as
 * the linked day, and each accepted day replaces it in the current history
 * entry, so Back leaves the route instead of walking through days. The
 * router's history also gives the catalogue link its same-tab return.
 */
import { onMounted, shallowRef } from 'vue'

import type { Locale } from '../i18n/messages'
import RouteDetail from './RouteDetail.vue'
import { detailHead, readStaticPublication, routeIdParam } from './detail-page'
import { readDetailTerritory } from './detail-territory'
import { detailLocationQuery, recognizeDetailDate, type DateRecognition } from './navigation-query'
import { useRouterReturnNavigation } from './useCatalogueNavigation'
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
const { data: territory } = await useAsyncData(
  `route-territory:${routeId}`,
  () => readDetailTerritory(routeId),
)

// Without a static publication this render is the generic shell shared by
// every route. Nuxt's client router would otherwise resume at the rendered
// placeholder path instead of the requested URL.
if (import.meta.server && !initial.value) {
  useNuxtApp().payload.path = undefined
}

useHead(() => detailHead(props.locale, shown.value, territory.value ?? undefined))

// The query is read once mounted: while a generated page hydrates neither the
// page route nor the router reflects it yet. The first evaluation, which the
// summary waits for, always settles later. Replacing with the exact path
// keeps the trailing slash.
const router = useRouter()
const linkedDate = shallowRef<DateRecognition>()
const navigation = useRouterReturnNavigation()
const mapStyleUrl = useRuntimeConfig().public.routeMapStyleUrl

onMounted(() => {
  linkedDate.value = recognizeDetailDate(router.currentRoute.value.query)
})

function shareDay(date: string | undefined): void {
  const { path, query, hash } = router.currentRoute.value
  if (query.date !== date) {
    void router.replace({ path, query: detailLocationQuery(query, date), hash })
  }
}
</script>

<template>
  <RouteDetail
    :locale="locale"
    :route-id="routeId"
    :initial="initial ?? undefined"
    :territory="territory ?? undefined"
    :linked-date="linkedDate"
    :navigation="navigation"
    :map-style-url="mapStyleUrl"
    @shown="shown = $event"
    @day="shareDay"
  />
</template>
