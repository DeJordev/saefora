<script setup lang="ts">
/**
 * Submitted geographic-name search: the processing disclosure and source
 * attribution before submission, one labelled native search form, announced
 * outcomes and a local, initially empty result choice. Requests, revocation
 * and stale-settlement authority belong solely to useLocationNameSearch;
 * this component only presents them, so typing and choosing request nothing
 * and no settlement moves focus. Source labels are rendered as text in the
 * server's order. A result shows its kind and supplied municipality, then
 * its province, point and source identity only while it would otherwise read
 * exactly like another one. Choosing never resolves, consults or confirms.
 * A change of locale or of the opened-entry identity resets the search, so
 * no pending answer, result or choice outlives the page content it was for.
 */
import { computed, ref, watch } from 'vue'

import type { GeographicNameCandidate } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import { plainDecimal } from './navigation-query'
import { searchAttributions, searchMessages } from './search-messages'
import { useLocationNameSearch, type SettledSearchOutcome } from './useLocationNameSearch'

const props = withDefaults(defineProps<{
  locale?: Locale
  /** Identity of the entry the page opened; each new one resets the search. */
  entry?: number
}>(), { locale: 'gl', entry: 0 })
const text = computed(() => searchMessages[props.locale])
const { draft, view, choice, loading, retryable, submit: submitSearch, retry: retrySearch, choose, reset } = useLocationNameSearch()
// An activated retry stays mounted through settlement to preserve keyboard focus.
const retryStarted = ref(false)
watch(draft, () => {
  retryStarted.value = false
})
watch(() => [props.locale, props.entry], () => {
  retryStarted.value = false
  reset()
})

const response = computed(() => (
  view.value.kind === 'settled' && view.value.outcome.kind === 'found' ? view.value.outcome.response : undefined
))
const results = computed(() => response.value?.results ?? [])
const descriptions = computed(() => describe(results.value))

// A function replacement keeps source text literal, whatever `$` patterns it holds.
function fill(template: string, values: Record<string, string>): string {
  return template.replace(/\{(\w+)\}/g, (placeholder, key: string) => values[key] ?? placeholder)
}

const statusMessage = computed(() => {
  switch (view.value.kind) {
    case 'idle':
      return ''
    case 'loading':
      return text.value.status.loading
    default:
      return outcomeMessage(view.value.outcome)
  }
})

function outcomeMessage(outcome: SettledSearchOutcome): string {
  switch (outcome.kind) {
    case 'found': {
      const count = outcome.response.results.length
      if (count === 0) {
        return text.value.status.empty
      }
      return count === 1 ? text.value.status.foundOne : fill(text.value.status.found, { count: String(count) })
    }
    case 'refused':
      return text.value.status[outcome.code]
    default:
      return text.value.status[outcome.cause]
  }
}

function kindLabel(candidate: GeographicNameCandidate): string {
  if (candidate.kind.code === 'population') {
    return text.value.kinds.population
  }
  // Families of NGBE Annex II named for display only; admission stays on the server.
  const code = candidate.kind.ngbeCode
  const family = code === '2.1' || code.startsWith('2.1.') ? '2.1' : code.split('.')[0]!
  const families: Record<string, string> = text.value.kinds.ngbe
  return fill(families[family] ?? families.other!, { code })
}

/** Detail levels: 0 kind and municipality, 1 province, 2 source point, 3 source identity. */
function label(candidate: GeographicNameCandidate, level: number): string {
  const details = [kindLabel(candidate)]
  if (candidate.municipality !== undefined) {
    details.push(fill(text.value.municipality, { name: candidate.municipality }))
  }
  if (level >= 1 && candidate.province !== undefined) {
    details.push(fill(text.value.province, { name: candidate.province }))
  }
  if (level >= 2 && candidate.source === 'ngbe') {
    const { latitude, longitude } = candidate.coordinate
    details.push(fill(text.value.coordinate, { latitude: plainDecimal(latitude), longitude: plainDecimal(longitude) }))
  }
  if (level >= 3) {
    details.push(fill(text.value.identity, { source: text.value.sourceNames[candidate.source], id: candidate.id }))
  }
  return `${candidate.name} — ${details.join(', ')}`
}

// Raises a result's detail only while its label still equals another result's label.
function describe(candidates: readonly GeographicNameCandidate[]): string[] {
  const levels = candidates.map(() => 0)
  for (let level = 0; level < 3; level += 1) {
    const labels = candidates.map((candidate, index) => label(candidate, levels[index]!))
    labels.forEach((shown, index) => {
      if (levels[index] === level && labels.some((other, otherIndex) => otherIndex !== index && other === shown)) {
        levels[index] = level + 1
      }
    })
  }
  return candidates.map((candidate, index) => label(candidate, levels[index]!))
}

function isChosen(candidate: GeographicNameCandidate): boolean {
  return choice.value?.source === candidate.source && choice.value.id === candidate.id
}

function submit() {
  retryStarted.value = false
  submitSearch()
}

function retry() {
  if (retrySearch()) {
    retryStarted.value = true
  }
}
</script>

<template>
  <section aria-labelledby="location-search-heading">
    <h2 id="location-search-heading">
      {{ text.heading }}
    </h2>
    <p>{{ text.disclosure }}</p>
    <p data-search-attribution>
      {{ text.sources }}
      <template
        v-for="(attribution, index) in searchAttributions"
        :key="attribution.href"
      >
        <template v-if="index > 0">
          ·
        </template>
        <a
          :href="attribution.href"
          rel="noreferrer noopener"
        >{{ attribution.text }}</a>
      </template>
    </p>
    <form
      role="search"
      novalidate
      data-search-form
      @submit.prevent="submit"
    >
      <label for="location-search-text">{{ text.label }}</label>
      <input
        id="location-search-text"
        v-model="draft"
        type="search"
        autocomplete="off"
        spellcheck="false"
        aria-describedby="location-search-hint"
      >
      <p id="location-search-hint">
        {{ text.hint }}
      </p>
      <button type="submit">
        {{ text.submit }}
      </button>
    </form>
    <p>{{ text.coordinateAlternative }}</p>
    <p
      role="status"
      data-search-status
    >
      {{ statusMessage }}
    </p>
    <button
      v-if="retryable || retryStarted"
      type="button"
      data-search-retry
      :aria-disabled="loading || !retryable ? 'true' : undefined"
      @click="retry"
    >
      {{ text.retry }}
    </button>
    <p v-if="response?.mayBeIncomplete">
      {{ text.incomplete }}
    </p>
    <fieldset
      v-if="results.length > 0"
      data-search-results
    >
      <legend>{{ text.results }}</legend>
      <p>{{ text.limited }} {{ text.choiceNotice }}</p>
      <div
        v-for="(candidate, index) in results"
        :key="`${candidate.source}:${candidate.id}`"
      >
        <label>
          <input
            type="radio"
            name="location-search-result"
            :value="`${candidate.source}:${candidate.id}`"
            :checked="isChosen(candidate)"
            @change="choose(candidate)"
          >
          {{ descriptions[index] }}
        </label>
      </div>
    </fieldset>
  </section>
</template>
