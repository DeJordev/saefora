<!--
  The ways on from a generated route detail: its territory pages and the
  nearest routes. They are ordinary links, complete without JavaScript.
-->
<script setup lang="ts">
import { computed } from 'vue'

import type { Locale } from '../i18n/messages'
import type { DetailTerritory } from './detail-territory'
import { detailPath } from './navigation-query'
import { displayRouteName, routeFactFormat } from './route-facts'
import { territoryPath } from './territory'
import { territoryMessages } from './territory-messages'
import { territoryTitle } from './territory-page'

const props = defineProps<{ locale: Locale, territory: DetailTerritory }>()

const text = computed(() => territoryMessages[props.locale])
const places = computed(() => {
  const { province, concellos } = props.territory
  const title = (concello?: string) => territoryTitle(props.locale, { province: province.name, concello })
  return [{ ...province, title: title() }, ...concellos.map((concello) => ({ ...concello, title: title(concello.name) }))]
})
const nearby = computed(() => props.territory.nearby.map((route) => ({
  id: route.id,
  name: displayRouteName(route, props.locale),
  distance: routeFactFormat(props.locale).distance(route.distanceMeters),
})))
</script>

<template>
  <section aria-labelledby="route-territory">
    <h2 id="route-territory">
      {{ text.around }}
    </h2>
    <ul>
      <li
        v-for="place in places"
        :key="place.segments.join('/')"
      >
        <a
          class="standalone-link"
          :href="territoryPath(locale, place.segments)"
        >{{ place.title }}</a>
      </li>
    </ul>
    <template v-if="nearby.length">
      <h3>{{ text.nearby }}</h3>
      <ul>
        <li
          v-for="route in nearby"
          :key="route.id"
        >
          <a
            class="standalone-link"
            :href="detailPath(locale, route.id)"
            :lang="route.name.lang"
          >{{ route.name.text }}</a> ({{ route.distance }})
        </li>
      </ul>
    </template>
  </section>
</template>
