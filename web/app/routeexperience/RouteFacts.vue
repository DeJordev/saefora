<script setup lang="ts">
/**
 * The published facts of one route. A manual route shows its editorial
 * description, recorded access-review date and public attribution. A synced
 * route shows instead its source, licences, dates and whether its duration is
 * declared or estimated, and states that nobody reviewed its access; it has a
 * description only when its source gives one. A stage names its Camiño, and
 * the source section keeps the original name when the shown one differs.
 * Supplied strings are rendered as text.
 */
import { computed, ref, useId } from 'vue'

import type { RouteDetail } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { displayText, routeFactFormat, stageText } from './route-facts'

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
const stage = computed(() => stageText(props.route, props.locale))
// Official toponyms, the main concello first.
const territory = computed(() => {
  const crossed = props.route.municipalities
  if (!crossed) {
    return undefined
  }
  const provinces = [...new Set(crossed.map(({ province }) => province))]
  return [
    { label: labels.value.municipality[crossed.length > 1 ? 1 : 0], names: crossed.map(({ name }) => name) },
    { label: labels.value.province[provinces.length > 1 ? 1 : 0], names: provinces },
  ]
})
const updatedLabel = computed(() => {
  if (props.route.origin !== 'synced' || props.route.source.updatedOnKind === 'extraction') {
    return undefined
  }
  return sourceText.value.updatedOn[props.route.source.updatedOnKind]
})
</script>

<template>
  <p
    v-if="stage"
    data-camino
    class="m-0 text-base font-semibold text-ink"
  >
    {{ stage }}
  </p>
  <p
    v-if="description"
    data-description
    :lang="description.lang"
    class="m-0 text-base leading-relaxed text-ink-muted"
  >
    {{ description.text }}
  </p>
  <dl
    data-route-metrics
    class="m-0 grid grid-cols-1 gap-3 tabular-nums sm:grid-cols-3"
  >
    <div class="flex flex-col gap-1 rounded-2xl border border-border bg-surface p-4 shadow-[var(--shadow-card)]">
      <dt class="text-xs font-semibold uppercase tracking-wide text-ink-muted">
        {{ labels.duration }}
      </dt>
      <dd class="m-0 font-heading text-xl font-bold text-ink">
        {{ facts.duration(route.intendedDurationMinutes) }}<template v-if="route.origin === 'synced'">
          {{ ' ' }}<span class="block font-body text-xs font-normal text-ink-muted">({{ sourceText.durationKinds[route.source.durationKind] }})</span>
        </template>
      </dd>
    </div>
    <div class="flex flex-col gap-1 rounded-2xl border border-border bg-surface p-4 shadow-[var(--shadow-card)]">
      <dt class="text-xs font-semibold uppercase tracking-wide text-ink-muted">
        {{ labels.distance }}
      </dt>
      <dd class="m-0 font-heading text-xl font-bold text-ink">
        {{ facts.distance(route.distanceMeters) }}
      </dd>
    </div>
    <div class="flex flex-col gap-1 rounded-2xl border border-border bg-surface p-4 shadow-[var(--shadow-card)]">
      <dt class="text-xs font-semibold uppercase tracking-wide text-ink-muted">
        {{ labels.ascent }}
      </dt>
      <dd class="m-0 font-heading text-xl font-bold text-ink">
        {{ facts.ascent(route.ascentMeters) }}
      </dd>
    </div>
  </dl>
  <dl
    v-if="territory"
    data-route-territory
    class="fact-list m-0"
  >
    <template
      v-for="fact in territory"
      :key="fact.label"
    >
      <dt>{{ fact.label }}</dt>
      <dd lang="gl">
        {{ fact.names.join(', ') }}
      </dd>
    </template>
  </dl>
  <div
    v-if="route.origin !== 'synced'"
    data-route-manual-meta
    class="flex flex-col gap-3 rounded-2xl border border-border bg-surface-subtle p-5"
  >
    <dl class="fact-list m-0 tabular-nums">
      <dt>{{ text.accessReviewed }}</dt>
      <dd>
        <time :datetime="route.accessReviewedOn">{{ facts.calendarDay(route.accessReviewedOn) }}</time>
      </dd>
      <dt>{{ text.attribution }}</dt>
      <dd>{{ route.rights.publicAttribution }}</dd>
    </dl>
    <p class="m-0 text-sm text-ink-muted">
      {{ text.accessNote }}
    </p>
  </div>
  <section
    v-else
    ref="sourceSection"
    :aria-labelledby="sourceHeadingId"
    data-route-source
    class="flex flex-col gap-4 rounded-2xl border border-border bg-surface-subtle p-5 sm:p-6"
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
      <template v-if="route.name.text !== route.displayName">
        <dt>{{ sourceText.originalName }}</dt>
        <dd :lang="displayText(route.name, locale).lang">
          {{ route.name.text }}
        </dd>
      </template>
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
