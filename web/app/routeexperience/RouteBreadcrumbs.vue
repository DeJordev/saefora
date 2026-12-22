<!--
  Breadcrumbs of a route detail. The last one is the shown page; until a route
  is shown, only the catalogue link is there.
-->
<script setup lang="ts">
import { computed } from 'vue'

import { messages, type Locale } from '../i18n/messages'
import { detailBreadcrumbs } from './detail-page'
import type { RoutePublication } from './route-publication'

const props = defineProps<{
  locale: Locale
  /** The shown publication, or undefined while there is none. */
  publication?: RoutePublication
}>()

const crumbs = computed(() => detailBreadcrumbs(props.locale, props.publication))
const ancestors = computed(() => (props.publication ? crumbs.value.slice(0, -1) : crumbs.value))
const current = computed(() => (props.publication ? crumbs.value.at(-1) : undefined))
</script>

<template>
  <nav :aria-label="messages[locale].detail.breadcrumbs">
    <ol class="m-0 flex list-none flex-wrap items-center gap-x-2 p-0 text-sm text-ink-muted">
      <li
        v-for="(crumb, index) in ancestors"
        :key="crumb.name"
        class="flex items-center gap-x-2"
      >
        <span
          v-if="index > 0"
          aria-hidden="true"
        >›</span>
        <a
          v-if="crumb.path"
          data-crumb
          class="inline-flex min-h-11 items-center text-secondary"
          :href="crumb.path"
        >{{ crumb.name }}</a>
        <span
          v-else
          data-crumb
          :lang="crumb.lang"
        >{{ crumb.name }}</span>
      </li>
      <li
        v-if="current"
        class="flex min-w-0 items-center gap-x-2"
      >
        <span aria-hidden="true">›</span>
        <span
          data-crumb
          aria-current="page"
          class="min-w-0 [overflow-wrap:anywhere]"
          :lang="current.lang"
        >{{ current.name }}</span>
      </li>
    </ol>
  </nav>
</template>
