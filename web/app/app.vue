<script setup lang="ts">
import { computed } from 'vue'

import ExperienceNavigation, { type ExperiencePosition } from './components/ExperienceNavigation.vue'
import type { Locale } from './i18n/messages'

type RouteSection = { locale: Locale, position: ExperiencePosition }

const route = useRoute()
const routeSection = computed(() => routeSectionOf(route.path))

// Recognizes the catalogue and detail paths by whole segments, with or
// without a trailing slash; the location entries still carry their own
// navigation, and any other path gets none.
function routeSectionOf(path: string): RouteSection | undefined {
  const segments = path.replace(/\/$/, '').split('/').slice(1)
  const locale: Locale = segments[0] === 'es' ? 'es' : 'gl'
  const [section, routeId, ...rest] = locale === 'es' ? segments.slice(1) : segments
  if (section !== 'rutas' || rest.length > 0) {
    return undefined
  }
  if (routeId === undefined) {
    return { locale, position: 'page' }
  }
  return routeId === '' ? undefined : { locale, position: 'location' }
}
</script>

<template>
  <ExperienceNavigation
    v-if="routeSection"
    :locale="routeSection.locale"
    current="routes"
    :position="routeSection.position"
  />
  <NuxtPage />
</template>

<style>
:focus-visible {
  outline: 0.1875rem solid currentColor;
  outline-offset: 0.1875rem;
}
</style>
