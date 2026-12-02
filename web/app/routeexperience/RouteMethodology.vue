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
    @toggle="onToggle"
  >
    <summary>{{ text.summary }}</summary>
    <p>{{ identity }}</p>
    <dl class="fact-list">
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
    <p v-if="!run">
      {{ text.noRun }}
    </p>
    <template v-if="criteria">
      <div
        class="methodology-limits"
        role="region"
        tabindex="0"
        :aria-labelledby="captionId"
      >
        <table>
          <caption :id="captionId">
            {{ fill(text.caption, { version: policy.version }) }}
          </caption>
          <thead>
            <tr>
              <th scope="col">
                {{ text.indicator }}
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
                {{ text.limits[indicator].label }}
              </th>
              <td
                v-for="category in CATEGORIES"
                :key="category"
              >
                {{ fill(text.limits[indicator][category], limitValues(criteria, indicator)) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p>
        {{ fill(text.wind, {
          factor: criteria.windKilometresPerHour.metresPerSecondFactor,
          step: criteria.windKilometresPerHour.roundingStep,
        }) }}
      </p>
      <p>{{ text.daylight }}</p>
      <p>{{ text.window }}</p>
      <p>{{ text.precedence }}</p>
      <p>{{ text.notices }}</p>
    </template>
    <p>{{ text.uncertainty }}</p>
    <p>{{ origin === 'synced' ? messages[locale].routeSource.accessNote : text.access }}</p>
  </details>
</template>

<style scoped>
.methodology-limits {
  overflow-x: auto;
}
</style>
