<script setup lang="ts">
/**
 * Condition evidence of one candidate window behind an independent native
 * disclosure, initially closed. It presents the supplied evidence as is: the
 * four indicators in contract order with textual categories, worst known
 * category and observation, every absence with its cause, the principal
 * limit only when the server supplies one, and a separate informational snow
 * block that never changes a category. It never evaluates, ranks evidence,
 * rounds or converts values, or turns missing data into weather.
 *
 * Opening performs no request. The owner decides when a disclosure starts
 * over by remounting it; native details semantics expose its state.
 */
import { computed, h, type FunctionalComponent } from 'vue'

import type {
  AbsenceCause, CandidateWindow, ConditionAbsence, ConditionObservation, PointOrder,
} from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { localDateLabel, localInstant } from './candidate-time'
import { routeFactFormat } from './route-facts'

const props = defineProps<{
  locale: Locale
  candidate: CandidateWindow
  /** Local start and end of the candidate, naming the control among its siblings. */
  windowLabel: string
}>()

/** Inline text, or a date or instant rendered as a machine-readable time element. */
type Segment = { text: string } | { datetime: string, label: string }

// Spanish shares Galician numeric conventions for browsers without Galician
// ICU data, as in route-facts.ts. Supplied values keep all their digits.
const numberLocales: Record<Locale, string[]> = { gl: ['gl', 'es'], es: ['es'] }

const text = computed(() => messages[props.locale].evaluation)
const evidence = computed(() => text.value.evidence)
const numbers = computed(() => new Intl.NumberFormat(numberLocales[props.locale], {
  maximumFractionDigits: 20, useGrouping: 'min2',
}))
const principal = computed(() => props.candidate.limitingCondition)
const hasSnowInformation = computed(() => (
  props.candidate.snowReadings.length + props.candidate.snowAbsences.length + props.candidate.warnings.length > 0
))

const fill = (template: string, value: number) => template.replace('{value}', numbers.value.format(value))
const point = (order: PointOrder) => evidence.value.point.replace('{order}', String(order))

function instant(value: string): Segment {
  const local = localInstant(value)
  return { datetime: value, label: `${localDateLabel(value, props.locale)}, ${local.time} (UTC${local.utcOffset})` }
}

function measurement(observation: Exclude<ConditionObservation, { indicator: 'daylight' }>): string {
  switch (observation.indicator) {
    case 'precipitation':
      return fill(evidence.value.precipitation, observation.value)
    case 'temperature':
      return fill(evidence.value.temperature, observation.value)
    case 'wind': {
      const speed = fill(evidence.value.wind, observation.value)
      const direction = observation.windDirectionDegrees
      return direction === undefined ? speed : `${speed}, ${fill(evidence.value.windDirection, direction)}`
    }
    default:
      return observation satisfies never
  }
}

function observationSegments(observation: ConditionObservation): Segment[] {
  if (observation.indicator === 'daylight') {
    return [
      { text: `${point(observation.pointOrder)}, ${evidence.value.evaluatedInstant} ` }, instant(observation.instant),
      { text: `; ${evidence.value.sunrise} ` }, instant(observation.sunrise),
      { text: `; ${evidence.value.sunset} ` }, instant(observation.sunset),
    ]
  }
  return [{ text: `${measurement(observation)}, ${point(observation.pointOrder)}, ` }, instant(observation.instant)]
}

// A daylight absence names a UTC solar date as supplied, never a local day or instant.
function absenceSegments(absence: ConditionAbsence): Segment[] {
  const cause: Segment = { text: `: ${causeText(absence.cause)}` }
  if (absence.indicator === 'daylight') {
    const date = { datetime: absence.solarDate, label: routeFactFormat(props.locale).calendarDay(absence.solarDate) }
    return [{ text: `${point(absence.pointOrder)}, ${evidence.value.solarDate} ` }, date, cause]
  }
  return [{ text: `${point(absence.pointOrder)}, ` }, instant(absence.instant), cause]
}

function findingSegments(finding: { pointOrder: PointOrder, instant: string }, description: string): Segment[] {
  return [{ text: `${point(finding.pointOrder)}, ` }, instant(finding.instant), { text: `: ${description}` }]
}

const causeText = (cause: AbsenceCause) => evidence.value.causes[cause]

const Segments: FunctionalComponent<{ segments: Segment[] }> = ({ segments }) => segments.map((segment) => (
  'datetime' in segment ? h('time', { datetime: segment.datetime }, segment.label) : segment.text
))
</script>

<template>
  <details>
    <summary :aria-label="evidence.showFor.replace('{window}', windowLabel)">
      {{ evidence.show }}
    </summary>
    <p
      v-if="principal"
      data-principal
    >
      {{ text.limitingCondition }}: {{ text.conditions[principal.indicator] }}, <Segments :segments="observationSegments(principal)" />
    </p>
    <ul :aria-label="evidence.indicatorList">
      <li
        v-for="item in candidate.indicators"
        :key="item.indicator"
        :data-indicator="item.indicator"
      >
        <p><strong>{{ evidence.indicators[item.indicator] }}</strong>: {{ text.categories[item.category] }}</p>
        <p v-if="item.worstKnown">
          {{ evidence.worstKnown }}: {{ text.categories[item.worstKnown] }}
        </p>
        <p v-if="item.worstObservation">
          {{ evidence.worstObservation }}: <Segments :segments="observationSegments(item.worstObservation)" />
        </p>
        <p v-else>
          {{ evidence.noWorstObservation }}
        </p>
        <template v-if="item.absences.length > 0">
          <p>{{ evidence.absences }}</p>
          <ul>
            <li
              v-for="(absence, index) in item.absences"
              :key="index"
            >
              <Segments :segments="absenceSegments(absence)" />
            </li>
          </ul>
        </template>
      </li>
    </ul>
    <div data-snow>
      <p><strong>{{ evidence.snow.title }}</strong></p>
      <p>{{ evidence.snow.note }}</p>
      <p v-if="!hasSnowInformation">
        {{ evidence.snow.none }}
      </p>
      <template v-if="candidate.snowReadings.length > 0">
        <p>{{ evidence.snow.readings }}</p>
        <ul>
          <li
            v-for="(reading, index) in candidate.snowReadings"
            :key="index"
          >
            <Segments :segments="findingSegments(reading, fill(evidence.snow.reading, reading.levelMeters))" />
          </li>
        </ul>
      </template>
      <template v-if="candidate.snowAbsences.length > 0">
        <p>{{ evidence.snow.absences }}</p>
        <ul>
          <li
            v-for="(absence, index) in candidate.snowAbsences"
            :key="index"
          >
            <Segments :segments="findingSegments(absence, causeText(absence.cause))" />
          </li>
        </ul>
      </template>
      <template v-if="candidate.warnings.length > 0">
        <p>{{ evidence.snow.warnings }}</p>
        <ul>
          <li
            v-for="(warning, index) in candidate.warnings"
            :key="index"
          >
            <Segments :segments="findingSegments(warning, fill(evidence.snow.nearPoint, warning.lowestLevelMeters))" />
          </li>
        </ul>
      </template>
    </div>
  </details>
</template>
