<script setup lang="ts">
import { computed } from 'vue'

import ExperienceNavigation, { type Experience, type ExperiencePosition } from './components/ExperienceNavigation.vue'
import type { Locale } from './i18n/messages'

type ExperienceSection = { locale: Locale, current: Experience, position: ExperiencePosition }

const route = useRoute()
const experienceSection = computed(() => experienceSectionOf(route.path))

// Recognizes the catalogue, detail and Galician location entry paths by whole
// segments, with or without a trailing slash; the Spanish location entry
// still carries its own navigation, and any other path gets none.
function experienceSectionOf(path: string): ExperienceSection | undefined {
  const segments = path.replace(/\/$/, '').split('/').slice(1)
  if (segments.length === 1 && segments[0] === 'localizacions') {
    return { locale: 'gl', current: 'locations', position: 'page' }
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
