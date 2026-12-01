<script lang="ts">
/** A public section reachable from the section navigation. */
export type Experience = 'routes' | 'locations' | 'methodology' | 'sources' | 'privacy' | 'status'

/**
 * How the visited page relates to the current experience, as its
 * aria-current token: its entry page, or a page within it such as a route
 * detail, which the experience link denotes without being that page.
 */
export type ExperiencePosition = 'page' | 'location'
</script>

<script setup lang="ts">
import { messages, type Locale } from '../i18n/messages'
import { methodologyMessages, methodologyPaths } from '../trustandmethodology/messages'
import { privacyMessages, privacyPaths } from '../trustandmethodology/privacy-messages'
import { sourceMessages, sourcePaths } from '../trustandmethodology/source-messages'
import { serviceStatusMessages, serviceStatusPaths } from '../trustandmethodology/status-messages'

/**
 * Section navigation for the public experiences and editorial pages. Plain
 * same-locale links open each section's entry without carrying any
 * selection, and work without scripting.
 */
defineProps<{
  locale: Locale
  current: Experience
  position: ExperiencePosition
}>()

const entries = {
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
      <li>
        <a
          :href="methodologyPaths[locale]"
          :aria-current="current === 'methodology' ? position : undefined"
        >{{ methodologyMessages[locale].title }}</a>
      </li>
      <li>
        <a
          :href="sourcePaths[locale]"
          :aria-current="current === 'sources' ? position : undefined"
        >{{ sourceMessages[locale].title }}</a>
      </li>
      <li>
        <a
          :href="privacyPaths[locale]"
          :aria-current="current === 'privacy' ? position : undefined"
        >{{ privacyMessages[locale].title }}</a>
      </li>
      <li>
        <a
          :href="serviceStatusPaths[locale]"
          :aria-current="current === 'status' ? position : undefined"
        >{{ serviceStatusMessages[locale].title }}</a>
      </li>
    </ul>
  </nav>
</template>

<!--
  Unscoped on purpose: a scope attribute would change the verbatim navigation
  markup the static checks compare. The selector reaches only this component,
  the one <nav> the application renders. Each link is a target of at least
  24×24 CSS px (WCAG 2.2 SC 2.5.8) that grows with the text size.
-->
<style>
nav > ul > li > a {
  display: inline-block;
  min-block-size: 1.5rem;
  min-inline-size: 1.5rem;
  line-height: 1.5rem;
}

nav > ul > li > a[aria-current="page"] {
  font-weight: bold;
}
</style>
