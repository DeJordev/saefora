<!--
  One territory page: the routes of Galicia, a province or a concello. It exists
  only in a route page generation and is complete without JavaScript.
-->
<script setup lang="ts">
import { computed } from 'vue'

import { messages, type Locale } from '../i18n/messages'
import BreadcrumbTrail from './BreadcrumbTrail.vue'
import RouteStaticListing from './RouteStaticListing.vue'
import { readPlacedRoutes } from './static-listing'
import { territoryPath, territoryTree, territoryView } from './territory'
import { territoryMessages } from './territory-messages'
import { territoryBreadcrumbs, territoryFacts, territoryHead, territoryTitle } from './territory-page'

const props = defineProps<{ locale: Locale }>()

const param = useRoute().params.territory
const segments = (Array.isArray(param) ? param : [param ?? '']).filter(Boolean) as string[]
// The payload keeps only what this page shows.
const { data: view } = await useAsyncData(`territory:${props.locale}:${segments.join('/')}`, async () =>
  territoryView(territoryTree(await readPlacedRoutes() ?? []), segments) ?? null)
if (!view.value) {
  throw createError({ statusCode: 404, fatal: true })
}
const page = view.value
useHead(territoryHead(props.locale, page))

const text = computed(() => territoryMessages[props.locale])
const facts = territoryFacts(props.locale, page)
const crumbs = territoryBreadcrumbs(props.locale, page)
</script>

<template>
  <main id="main-content">
    <BreadcrumbTrail
      :label="messages[locale].detail.breadcrumbs"
      :ancestors="crumbs.slice(0, -1)"
      :current="crumbs.at(-1)"
    />
    <h1>{{ territoryTitle(locale, page) }}</h1>
    <dl class="fact-list">
      <template
        v-for="key in (['routes', 'distance', 'duration'] as const)"
        :key="key"
      >
        <dt>{{ text.facts[key] }}</dt>
        <dd>{{ facts[key] }}</dd>
      </template>
    </dl>
    <section
      v-if="page.places.length"
      aria-labelledby="territory-places"
    >
      <h2 id="territory-places">
        {{ page.province ? text.concellos : text.provinces }}
      </h2>
      <ul>
        <li
          v-for="place in page.places"
          :key="place.name"
        >
          <a
            class="standalone-link"
            :href="territoryPath(locale, place.segments)"
            lang="gl"
          >{{ place.name }}</a> ({{ place.count }})
        </li>
      </ul>
    </section>
    <section
      v-if="page.routes.length"
      aria-labelledby="territory-routes"
    >
      <h2 id="territory-routes">
        {{ text.routes }}
      </h2>
      <RouteStaticListing
        :locale="locale"
        :listing="page.routes"
      />
    </section>
  </main>
</template>
