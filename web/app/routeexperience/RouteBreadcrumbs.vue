<!--
  Breadcrumbs of a route detail. The last one is the shown page; until a route
  is shown, only the catalogue link is there.
-->
<script setup lang="ts">
import { computed } from 'vue'

import { messages, type Locale } from '../i18n/messages'
import BreadcrumbTrail from './BreadcrumbTrail.vue'
import { detailBreadcrumbs } from './detail-page'
import type { DetailTerritory } from './detail-territory'
import type { RoutePublication } from './route-publication'

const props = defineProps<{
  locale: Locale
  /** The shown publication, or undefined while there is none. */
  publication?: RoutePublication
  /** The generated territory pages around the route. */
  territory?: DetailTerritory
}>()

const crumbs = computed(() => detailBreadcrumbs(props.locale, props.publication, props.territory))
const ancestors = computed(() => (props.publication ? crumbs.value.slice(0, -1) : crumbs.value))
const current = computed(() => (props.publication ? crumbs.value.at(-1) : undefined))
</script>

<template>
  <BreadcrumbTrail
    :label="messages[locale].detail.breadcrumbs"
    :ancestors="ancestors"
    :current="current"
  />
</template>
