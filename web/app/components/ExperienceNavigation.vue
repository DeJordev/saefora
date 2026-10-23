<script lang="ts">
/** A public experience reachable from the section navigation. */
export type Experience = 'routes' | 'locations'

/**
 * How the visited page relates to the current experience, as its
 * aria-current token: its entry page, or a page within it such as a route
 * detail, which the experience link denotes without being that page.
 */
export type ExperiencePosition = 'page' | 'location'
</script>

<script setup lang="ts">
import { messages, type Locale } from '../i18n/messages'

/**
 * Section navigation between the route and location experiences. Plain
 * same-locale links open each experience's entry without carrying any
 * selection, and work without scripting.
 */
defineProps<{
  locale: Locale
  current: Experience
  position: ExperiencePosition
}>()

const entries: Record<Locale, Record<Experience, string>> = {
  gl: { routes: '/rutas/', locations: '/localizacions/' },
  es: { routes: '/es/rutas/', locations: '/es/localizaciones/' },
}
</script>

<!-- Static output is checked against this exact markup; v-for would add fragment markers. -->
<template>
  <nav :aria-label="messages[locale].navigation.label">
    <ul>
      <li>
        <a
          :href="entries[locale].routes"
          :aria-current="current === 'routes' ? position : undefined"
        >{{ messages[locale].navigation.routes }}</a>
      </li>
      <li>
        <a
          :href="entries[locale].locations"
          :aria-current="current === 'locations' ? position : undefined"
        >{{ messages[locale].navigation.locations }}</a>
      </li>
    </ul>
  </nav>
</template>
