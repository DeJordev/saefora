<script setup lang="ts">
/**
 * The published facts of one route. A manual route shows its editorial
 * description, recorded access-review date and public attribution. A synced
 * route shows instead its source, licences, dates and whether its duration is
 * declared or estimated, and states that nobody reviewed its access; it has a
 * description only when its source gives one. Supplied strings are rendered
 * as text.
 */
import { computed, ref, useId } from 'vue'

import type { RouteDetail } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { displayText, routeFactFormat } from './route-facts'

const props = defineProps<{
  locale: Locale
  route: RouteDetail
}>()

const sourceSection = ref<HTMLElement>()
defineExpose({ containsFocus: () => sourceSection.value?.contains(document.activeElement) === true })

const sourceHeadingId = useId()

const text = computed(() => messages[props.locale].detail)
const sourceText = computed(() => messages[props.locale].routeSource)
const labels = computed(() => messages[props.locale].routeFacts)
const facts = computed(() => routeFactFormat(props.locale))
const description = computed(() => (
  props.route.shortDescription && displayText(props.route.shortDescription, props.locale)
))
const duration = computed(() => {
  const exact = facts.value.duration(props.route.intendedDurationMinutes)
  return props.route.origin === 'synced'
    ? `${exact} (${sourceText.value.durationKinds[props.route.source.durationKind]})`
    : exact
})
// Without a date of its own the source is dated only by its extraction.
const updatedLabel = computed(() => {
  if (props.route.origin !== 'synced' || props.route.source.updatedOnKind === 'extraction') {
    return undefined
  }
  return sourceText.value.updatedOn[props.route.source.updatedOnKind]
})
</script>

<template>
  <p
    v-if="description"
    data-description
    :lang="description.lang"
    class="m-0 max-w-2xl text-base leading-relaxed text-ink-muted"
  >
    {{ description.text }}
  </p>
  <dl class="fact-list m-0 max-w-none rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-card)] tabular-nums sm:p-6">
    <dt>{{ labels.duration }}</dt>
    <dd>{{ duration }}</dd>
    <dt>{{ labels.distance }}</dt>
    <dd>{{ facts.distance(route.distanceMeters) }}</dd>
    <dt>{{ labels.ascent }}</dt>
    <dd>{{ facts.ascent(route.ascentMeters) }}</dd>
    <template v-if="route.origin !== 'synced'">
      <dt>{{ text.accessReviewed }}</dt>
      <dd>
        <time :datetime="route.accessReviewedOn">{{ facts.calendarDay(route.accessReviewedOn) }}</time>
      </dd>
      <dt>{{ text.attribution }}</dt>
      <dd>{{ route.rights.publicAttribution }}</dd>
    </template>
  </dl>
  <p
    v-if="route.origin !== 'synced'"
    class="m-0 text-sm text-ink-muted"
  >
    {{ text.accessNote }}
  </p>
  <section
    v-else
    ref="sourceSection"
    :aria-labelledby="sourceHeadingId"
    data-route-source
    class="space-y-4 rounded-2xl border border-border bg-surface-subtle p-5 sm:p-6"
  >
    <h2
      :id="sourceHeadingId"
      class="m-0 font-heading text-lg font-semibold text-ink"
    >
      {{ sourceText.title }}
    </h2>
    <dl class="fact-list m-0 max-w-none tabular-nums">
      <dt>{{ sourceText.provider }}</dt>
      <dd>
        <a
          :href="route.source.url"
          class="text-secondary"
        >{{ sourceText.providers[route.source.provider] }}</a>
      </dd>
      <dt>{{ sourceText.author }}</dt>
      <dd>{{ route.rights.author }}</dd>
      <dt>{{ sourceText.attribution }}</dt>
      <dd>
        <a
          :href="route.source.attributionUrl"
          class="text-secondary"
        >{{ route.source.attribution }}</a>
      </dd>
      <dt>{{ sourceText.license }}</dt>
      <dd>
        <a
          :href="route.source.licenseUrl"
          class="text-secondary"
        >{{ route.source.license }}</a>
      </dd>
      <template v-if="updatedLabel">
        <dt>{{ updatedLabel }}</dt>
        <dd>
          <time :datetime="route.source.updatedOn">{{ facts.calendarDay(route.source.updatedOn) }}</time>
        </dd>
      </template>
      <dt>{{ sourceText.extractedOn }}</dt>
      <dd>
        <time :datetime="route.source.extractedOn">{{ facts.calendarDay(route.source.extractedOn) }}</time>
      </dd>
      <dt>{{ sourceText.elevation }}</dt>
      <dd>
        {{ route.source.elevationSource.model }}: {{ route.source.elevationSource.attribution }},
        <a
          :href="route.source.elevationSource.licenseUrl"
          class="text-secondary"
        >{{ route.source.elevationSource.license }}</a>
      </dd>
    </dl>
    <p
      v-if="route.source.provider === 'osm'"
      class="m-0 text-sm text-ink-muted"
    >
      {{ sourceText.communityNote }}
    </p>
    <p
      v-if="route.source.character === 'tourist_route'"
      class="m-0 text-sm text-ink-muted"
    >
      {{ sourceText.touristNote }}
    </p>
    <p class="m-0 text-sm text-ink-muted">
      {{ sourceText.accessNote }}
    </p>
  </section>
</template>
