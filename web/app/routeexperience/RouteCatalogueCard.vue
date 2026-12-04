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
    class="route-card group flex max-w-none flex-col justify-between gap-4 rounded-2xl border bg-surface p-5 shadow-[var(--shadow-card)] transition-colors duration-150 sm:p-6"
    :class="selected ? 'border-primary border-s-4' : 'border-border hover:border-border-strong'"
    :data-selected="selected ? 'true' : undefined"
  >
    <div class="space-y-2">
      <div
        v-if="route.origin === 'synced' || selected"
        class="flex flex-wrap items-center gap-2"
      >
        <p
          v-if="route.origin === 'synced'"
          class="m-0 inline-flex items-center rounded-full border border-border bg-surface-subtle px-2.5 py-0.5 text-xs font-medium text-ink-muted"
        >
          {{ messages[locale].catalogue.syncedRoute }}
        </p>
        <p
          v-if="selected"
          class="m-0 inline-flex items-center rounded-full border border-eval-favorable-border bg-eval-favorable-bg px-2.5 py-0.5 text-xs font-semibold text-eval-favorable-fg"
        >
          {{ messages[locale].catalogueMap.selected }}
        </p>
      </div>
      <h2 class="m-0 font-heading text-xl font-semibold leading-snug text-ink">
        <a
          :href="detailPath(locale, route.id)"
          :lang="name.lang"
          class="inline-flex min-h-11 items-center text-ink no-underline underline-offset-4 transition-colors group-hover:text-secondary hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
          @click="emit('open', $event)"
        >{{ name.text }}</a>
      </h2>
    </div>
    <dl class="route-card-facts fact-list m-0 rounded-xl border border-border bg-surface-subtle px-4 py-3 tabular-nums">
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
  @media (min-width: 40rem) {
    .route-card-facts {
      grid-template-columns: repeat(3, minmax(0, 1fr));
      gap: 0.25rem 1rem;
    }

    .route-card-facts > dt {
      grid-row: 1;
      font-size: 0.75rem;
    }

    .route-card-facts > dd {
      grid-row: 2;
      font-size: 0.9375rem;
    }
  }
}
</style>
