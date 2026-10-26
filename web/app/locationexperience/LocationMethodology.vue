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
  >
    <h3 id="applied-policy-heading">
      {{ text.heading }}
    </h3>
    <p data-methodology-identity>
      {{ identity }}
    </p>
    <details v-if="criteria">
      <summary>{{ shared.summary }}</summary>
      <div
        class="methodology-limits"
        role="region"
        tabindex="0"
        :aria-labelledby="captionId"
      >
        <table>
          <caption :id="captionId">
            {{ fill(shared.caption, { version: policy.version }) }}
          </caption>
          <thead>
            <tr>
              <th scope="col">
                {{ shared.indicator }}
              </th>
              <th
                v-for="category in CATEGORIES"
                :key="category"
                scope="col"
              >
                {{ categoryText[category] }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="indicator in INDICATORS"
              :key="indicator"
            >
              <th scope="row">
                {{ shared.limits[indicator].label }}
              </th>
              <td
                v-for="category in CATEGORIES"
                :key="category"
              >
                {{ fill(shared.limits[indicator][category], limitValues(criteria, indicator)) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p>
        {{ fill(shared.wind, {
          factor: criteria.windKilometresPerHour.metresPerSecondFactor,
          step: criteria.windKilometresPerHour.roundingStep,
        }) }}
      </p>
      <p>{{ shared.daylight }}</p>
      <p>{{ text.window }}</p>
      <p>{{ shared.precedence }}</p>
      <p>{{ text.notices }}</p>
    </details>
  </section>
</template>

<style scoped>
/* The table follows the summary directly; this gap keeps either focus ring off its neighbour. */
.methodology-limits {
  overflow-x: auto;
  margin-block-start: 0.5rem;
}
</style>
