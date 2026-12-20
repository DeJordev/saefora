<script setup lang="ts">
/**
 * A native disclosure explaining the criteria and limits behind the shown
 * evaluation. Known criteria come from the shared version-bound presentation
 * data (hikingevaluation/methodology-policy.ts); an unknown applied version
 * keeps its identity and the universal caveats but none of hiking-v1's rules,
 * and a consultation without an applied policy describes the documented one
 * without claiming it was used. Provenance is the run of the shown
 * evaluation, never another one.
 *
 * The owner holds the open state through `v-model:open`, so it can close the
 * same element for a new evaluation without remounting it or moving focus.
 * Opening performs no request and announces nothing: the content is read on
 * demand. Supplied strings are rendered as text. The limits table scrolls
 * inside its own labelled, focusable region so narrow screens keep every
 * cell without scrolling the page.
 */
import { computed, useId } from 'vue'
import { ChevronDown } from 'lucide-vue-next'

import type { HikingCriteria, MethodologyPolicy } from '../hikingevaluation/methodology-policy'
import type { RouteDetail } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { contextInstant, type RunContext } from './forecast-context'
import { numberLocales } from './route-facts'

const props = defineProps<{
  locale: Locale
  policy: MethodologyPolicy
  run: RunContext | undefined
  /** Origin of the shown route; nobody reviewed the access of a synced one. */
  origin?: RouteDetail['origin']
}>()

const open = defineModel<boolean>('open', { default: false })

const captionId = useId()

const INDICATORS = ['precipitation', 'wind', 'temperature', 'daylight'] as const
const CATEGORIES = ['favorable', 'mixed', 'unfavorable'] as const

const text = computed(() => messages[props.locale].methodology)
const runText = computed(() => messages[props.locale].forecastContext)
const categoryText = computed(() => messages[props.locale].evaluation.categories)
const numbers = computed(() => new Intl.NumberFormat(numberLocales[props.locale], { maximumFractionDigits: 3 }))
const criteria = computed(() => props.policy.kind === 'unknown' ? undefined : props.policy.criteria)
const reference = computed(() => props.run && contextInstant(props.run.referenceTime, props.locale))
const identity = computed(() => fill(text.value[props.policy.kind], { version: props.policy.version }))

// A function replacer keeps supplied text free of `$` replacement patterns.
function fill(template: string, values: Record<string, string | number>): string {
  return template.replace(/\{(\w+)\}/g, (placeholder, name: string) => {
    const value = values[name]
    if (value === undefined) {
      return placeholder
    }
    return typeof value === 'number' ? numbers.value.format(value) : value
  })
}

function limitValues(limits: HikingCriteria, indicator: (typeof INDICATORS)[number]): Record<string, number> {
  switch (indicator) {
    case 'precipitation':
      return limits.precipitationMillimetres
    case 'wind':
      return limits.windKilometresPerHour
    case 'temperature':
      return limits.temperatureCelsius
    case 'daylight':
      return { margin: limits.daylightMarginMinutes }
  }
}

function onToggle(event: Event): void {
  open.value = (event.target as HTMLDetailsElement).open
}
</script>

<template>
  <details
    :open="open"
    class="group rounded-2xl border border-border bg-surface-subtle"
    @toggle="onToggle"
  >
    <summary class="m-0 flex min-h-11 cursor-pointer list-none items-center justify-between gap-3 px-5 py-3.5 font-heading text-base font-semibold text-secondary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus group-open:border-b group-open:border-border sm:px-6 [&::-webkit-details-marker]:hidden">
      <span>{{ text.summary }}</span>
      <ChevronDown
        class="size-4 shrink-0 transition-transform duration-150 group-open:rotate-180"
        :stroke-width="1.75"
        aria-hidden="true"
      />
    </summary>
    <div class="flex flex-col gap-4 px-5 pb-5 pt-4 sm:px-6 sm:pb-6">
      <p class="m-0 text-sm leading-relaxed text-ink">
        {{ identity }}
      </p>
      <dl class="fact-list m-0 rounded-xl border border-border bg-surface px-4 py-3 text-sm tabular-nums">
        <dt>{{ text.source }}</dt>
        <dd>{{ text.sourceName }}</dd>
        <template v-if="run && reference">
          <dt>{{ runText.model }}</dt>
          <dd>{{ run.model }}</dd>
          <dt>{{ runText.grid }}</dt>
          <dd>{{ run.grid }}</dd>
          <dt>{{ runText.referenceTime }}</dt>
          <dd>
            <time :datetime="reference.datetime">{{ reference.label }}</time>
          </dd>
        </template>
      </dl>
      <p
        v-if="!run"
        class="m-0 text-sm text-ink-muted"
      >
        {{ text.noRun }}
      </p>
      <template v-if="criteria">
        <div
          class="methodology-limits overflow-x-auto rounded-xl border border-border bg-surface"
          role="region"
          tabindex="0"
          :aria-labelledby="captionId"
        >
          <table class="w-full border-collapse text-left text-sm">
            <caption
              :id="captionId"
              class="px-4 py-3 text-left font-heading font-semibold text-ink"
            >
              {{ fill(text.caption, { version: policy.version }) }}
            </caption>
            <thead class="bg-surface-subtle text-xs font-semibold uppercase tracking-wide text-ink-muted">
              <tr>
                <th
                  scope="col"
                  class="border-y border-border px-4 py-2.5"
                >
                  {{ text.indicator }}
                </th>
                <th
                  v-for="category in CATEGORIES"
                  :key="category"
                  scope="col"
                  class="border-y border-border px-4 py-2.5"
                >
                  {{ categoryText[category] }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="indicator in INDICATORS"
                :key="indicator"
                class="border-b border-border last:border-b-0"
              >
                <th
                  scope="row"
                  class="px-4 py-2.5 font-semibold text-ink"
                >
                  {{ text.limits[indicator].label }}
                </th>
                <td
                  v-for="category in CATEGORIES"
                  :key="category"
                  class="px-4 py-2.5 text-ink-muted tabular-nums"
                >
                  {{ fill(text.limits[indicator][category], limitValues(criteria, indicator)) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p class="m-0 text-sm leading-relaxed text-ink-muted">
          {{ fill(text.wind, {
            factor: criteria.windKilometresPerHour.metresPerSecondFactor,
            step: criteria.windKilometresPerHour.roundingStep,
          }) }}
        </p>
        <p class="m-0 text-sm leading-relaxed text-ink-muted">
          {{ text.daylight }}
        </p>
        <p class="m-0 text-sm leading-relaxed text-ink-muted">
          {{ text.window }}
        </p>
        <p class="m-0 text-sm leading-relaxed text-ink-muted">
          {{ text.precedence }}
        </p>
        <p class="m-0 text-sm leading-relaxed text-ink-muted">
          {{ text.notices }}
        </p>
      </template>
      <p class="m-0 text-sm leading-relaxed text-ink-muted">
        {{ text.uncertainty }}
      </p>
      <p class="m-0 text-sm leading-relaxed text-ink-muted">
        {{ origin === 'synced' ? messages[locale].routeSource.accessNote : text.access }}
      </p>
    </div>
  </details>
</template>
