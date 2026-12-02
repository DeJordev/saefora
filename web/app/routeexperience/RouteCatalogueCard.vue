<script setup lang="ts">
/**
 * One catalogue list item: the route's linked name, its synced origin and map
 * selection when they apply, and its duration, distance and ascent. The link
 * keeps its real href; the owner decides what a click does through `open`.
 * Selection is shown by a thick border and text, never by colour alone.
 */
import { computed } from 'vue'

import type { RouteSummary } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { detailPath } from './navigation-query'
import { displayText, routeFactFormat } from './route-facts'

const props = defineProps<{
  locale: Locale
  route: RouteSummary
  selected: boolean
}>()

const emit = defineEmits<{ open: [event: MouseEvent] }>()

const name = computed(() => displayText(props.route.name, props.locale))
const labels = computed(() => messages[props.locale].routeFacts)
const facts = computed(() => routeFactFormat(props.locale))
</script>

<template>
  <li
    class="route-card"
    :data-selected="selected ? 'true' : undefined"
  >
    <h2>
      <a
        :href="detailPath(locale, route.id)"
        :lang="name.lang"
        @click="emit('open', $event)"
      >{{ name.text }}</a>
    </h2>
    <p v-if="route.origin === 'synced'">
      {{ messages[locale].catalogue.syncedRoute }}
    </p>
    <p v-if="selected">
      {{ messages[locale].catalogueMap.selected }}
    </p>
    <dl class="fact-list">
      <dt>{{ labels.duration }}</dt>
      <dd>{{ facts.duration(route.intendedDurationMinutes) }}</dd>
      <dt>{{ labels.distance }}</dt>
      <dd>{{ facts.distance(route.distanceMeters) }}</dd>
      <dt>{{ labels.ascent }}</dt>
      <dd>{{ facts.ascent(route.ascentMeters) }}</dd>
    </dl>
  </li>
</template>

<style>
@layer components {
  .route-card {
    padding-block: var(--space-m);
    padding-inline-start: var(--space-m);
    border-block-start: var(--border-thin) solid var(--color-rule);
    border-inline-start: 0.375rem solid transparent;
  }

  .route-card[data-selected='true'] {
    border-inline-start-color: currentcolor;
  }

  .route-card > h2 {
    margin-block: 0 var(--space-xs);
    font-size: var(--font-size-h3);
  }

  .route-card > h2 > a {
    display: inline-flex;
    align-items: center;
    min-block-size: var(--target-min);
  }

  .route-card > dl {
    margin-block-end: 0;
  }
}
</style>
