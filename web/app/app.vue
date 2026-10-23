<script setup lang="ts">
import { computed } from 'vue'

import ExperienceNavigation, { type Experience, type ExperiencePosition } from './components/ExperienceNavigation.vue'
import type { Locale } from './i18n/messages'

type ExperienceSection = { locale: Locale, current: Experience, position: ExperiencePosition }

const locationEntries = new Map<string, Locale>([['localizacions', 'gl'], ['es/localizaciones', 'es']])

const route = useRoute()
const experienceSection = computed(() => experienceSectionOf(route.path))

// Recognizes the catalogue, detail and location entry paths by whole segments,
// with or without a trailing slash; any other path gets no navigation.
function experienceSectionOf(path: string): ExperienceSection | undefined {
  const segments = path.replace(/\/$/, '').split('/').slice(1)
  const locationLocale = locationEntries.get(segments.join('/'))
  if (locationLocale) {
    return { locale: locationLocale, current: 'locations', position: 'page' }
  }
  const locale: Locale = segments[0] === 'es' ? 'es' : 'gl'
  const [section, routeId, ...rest] = locale === 'es' ? segments.slice(1) : segments
  if (section !== 'rutas' || routeId === '' || rest.length > 0) {
    return undefined
  }
  return { locale, current: 'routes', position: routeId === undefined ? 'page' : 'location' }
}
</script>

<template>
  <ExperienceNavigation
    v-if="experienceSection"
    :locale="experienceSection.locale"
    :current="experienceSection.current"
    :position="experienceSection.position"
  />
  <NuxtPage />
</template>

<style>
:focus-visible {
  outline: 0.1875rem solid currentColor;
  outline-offset: 0.1875rem;
}
</style>
