<script setup lang="ts">
import { computed } from 'vue'

import ExperienceNavigation, { type Experience, type ExperiencePosition } from './components/ExperienceNavigation.vue'
import type { Locale } from './i18n/messages'
import { methodologyPaths } from './trustandmethodology/messages'
import { privacyPaths } from './trustandmethodology/privacy-messages'
import { sourcePaths } from './trustandmethodology/source-messages'
import { serviceStatusPaths } from './trustandmethodology/status-messages'

type ExperienceSection = { locale: Locale, current: Experience, position: ExperiencePosition }

const sectionEntries = new Map<string, ExperienceSection>([
  ['localizacions', { locale: 'gl', current: 'locations', position: 'page' }],
  ['es/localizaciones', { locale: 'es', current: 'locations', position: 'page' }],
  [methodologyPaths.gl.slice(1, -1), { locale: 'gl', current: 'methodology', position: 'page' }],
  [methodologyPaths.es.slice(1, -1), { locale: 'es', current: 'methodology', position: 'page' }],
  [sourcePaths.gl.slice(1, -1), { locale: 'gl', current: 'sources', position: 'page' }],
  [sourcePaths.es.slice(1, -1), { locale: 'es', current: 'sources', position: 'page' }],
  [privacyPaths.gl.slice(1, -1), { locale: 'gl', current: 'privacy', position: 'page' }],
  [privacyPaths.es.slice(1, -1), { locale: 'es', current: 'privacy', position: 'page' }],
  [serviceStatusPaths.gl.slice(1, -1), { locale: 'gl', current: 'status', position: 'page' }],
  [serviceStatusPaths.es.slice(1, -1), { locale: 'es', current: 'status', position: 'page' }],
])

const route = useRoute()
const experienceSection = computed(() => experienceSectionOf(route.path))

// Recognizes public section entries and route detail paths by whole segments,
// with or without a trailing slash; any other path gets no navigation.
function experienceSectionOf(path: string): ExperienceSection | undefined {
  const segments = path.replace(/\/$/, '').split('/').slice(1)
  const entry = sectionEntries.get(segments.join('/'))
  if (entry) return entry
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
