<script setup lang="ts">
/**
 * The hiking policy an accepted location evaluation applied. Its identity
 * stays visible; a version whose criteria are known here adds a native,
 * initially closed disclosure with the shared limits (from
 * hikingevaluation/methodology-policy.ts) and the one-point, whole-window
 * interpretation. An unknown version keeps its literal identity and the
 * unavailable-criteria notice, never another version's rules. Universal
 * caveats belong to the page prose, visible in every state.
 *
 * The owner mounts it only for an outcome that carries a policy version, so
 * every newly accepted evaluation starts closed. Opening keeps native state:
 * it performs no request, announces nothing and moves no focus. Supplied
 * strings are rendered as text. The limits table scrolls inside its own
 * labelled, focusable region so narrow screens keep every cell.
 */
import { computed, useId } from 'vue'
import { ChevronDown } from 'lucide-vue-next'

import { methodologyPolicy, type HikingCriteria } from '../hikingevaluation/methodology-policy'
import { messages, type Locale } from '../i18n/messages'
import { numberLocales } from '../i18n/numeric-format'
import { locationMessages } from './messages'

const props = defineProps<{ locale: Locale, policyVersion: string }>()

const captionId = useId()

const INDICATORS = ['precipitation', 'wind', 'temperature', 'daylight'] as const
const CATEGORIES = ['favorable', 'mixed', 'unfavorable'] as const

const text = computed(() => locationMessages[props.locale].consultation.methodology)
const shared = computed(() => messages[props.locale].methodology)
const categoryText = computed(() => messages[props.locale].evaluation.categories)
const numbers = computed(() => new Intl.NumberFormat(numberLocales[props.locale], { maximumFractionDigits: 3 }))
const policy = computed(() => methodologyPolicy(props.policyVersion))
const criteria = computed(() => (policy.value.kind === 'unknown' ? undefined : policy.value.criteria))
const identity = computed(() => fill(shared.value[policy.value.kind], { version: policy.value.version }))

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
</script>

<template>
  <section
    aria-labelledby="applied-policy-heading"
    data-methodology
    class="flex flex-col gap-3"
  >
    <h3
      id="applied-policy-heading"
      class="m-0 font-heading text-base font-semibold text-ink"
    >
      {{ text.heading }}
    </h3>
    <p
      data-methodology-identity
      class="m-0 text-sm text-ink"
    >
      {{ identity }}
    </p>
    <details
      v-if="criteria"
      class="group flex flex-col gap-3 rounded-xl border border-border bg-surface-subtle open:pb-4"
    >
      <summary class="m-0 flex min-h-11 cursor-pointer list-none items-center justify-between gap-3 px-4 py-2.5 text-sm font-semibold text-secondary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus group-open:border-b group-open:border-border [&::-webkit-details-marker]:hidden">
        <span>{{ shared.summary }}</span>
        <ChevronDown
          class="size-4 shrink-0 transition-transform duration-150 group-open:rotate-180"
          :stroke-width="1.75"
          aria-hidden="true"
        />
      </summary>
      <div
        class="methodology-limits mx-4 overflow-x-auto rounded-xl border border-border bg-surface"
        role="region"
        tabindex="0"
        :aria-labelledby="captionId"
      >
        <table class="w-full border-collapse text-left text-sm">
          <caption
            :id="captionId"
            class="px-4 py-3 text-left font-heading font-semibold text-ink"
          >
            {{ fill(shared.caption, { version: policy.version }) }}
          </caption>
          <thead class="bg-surface-subtle text-xs font-semibold uppercase tracking-wide text-ink-muted">
            <tr>
              <th
                scope="col"
                class="border-y border-border px-4 py-2.5"
              >
                {{ shared.indicator }}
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
                {{ shared.limits[indicator].label }}
              </th>
              <td
                v-for="category in CATEGORIES"
                :key="category"
                class="px-4 py-2.5 text-ink-muted tabular-nums"
              >
                {{ fill(shared.limits[indicator][category], limitValues(criteria, indicator)) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="mx-4 my-0 text-xs leading-relaxed text-ink-muted">
        {{ fill(shared.wind, {
          factor: criteria.windKilometresPerHour.metresPerSecondFactor,
          step: criteria.windKilometresPerHour.roundingStep,
        }) }}
      </p>
      <p class="mx-4 my-0 text-xs leading-relaxed text-ink-muted">
        {{ shared.daylight }}
      </p>
      <p class="mx-4 my-0 text-xs leading-relaxed text-ink-muted">
        {{ text.window }}
      </p>
      <p class="mx-4 my-0 text-xs leading-relaxed text-ink-muted">
        {{ shared.precedence }}
      </p>
      <p class="mx-4 my-0 text-xs leading-relaxed text-ink-muted">
        {{ text.notices }}
      </p>
    </details>
  </section>
</template>
