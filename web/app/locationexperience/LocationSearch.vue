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
 * exactly like another one. A change of locale or of the opened-entry
 * identity resets the search, so no pending answer, result or choice
 * outlives the page content it was for.
 *
 * A consumer may follow the choice through two events, while membership in
 * the current results stays with the search owner. `choose` publishes the
 * exact source and identifier of an admitted choice and nothing else; this
 * component never resolves, consults or confirms it. `invalidate` is emitted
 * synchronously inside the event that edits the text, submits a search or
 * starts a retry, so a consumer can withdraw work tied to an earlier choice
 * before any obsolete answer settles; the reset after a change of locale or
 * opened entry emits it too, though a consumer owns those changes itself.
 * Without a consumer the search behaves the same.
 */
import { computed, ref, watch } from 'vue'
import { Search } from 'lucide-vue-next'

import type { GeographicNameCandidate } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import { plainDecimal } from './navigation-query'
import { searchAttributions, searchMessages } from './search-messages'
import { useLocationNameSearch, type NameSearchChoice, type SettledSearchOutcome } from './useLocationNameSearch'

const props = withDefaults(defineProps<{
  locale?: Locale
  /** Identity of the entry the page opened; each new one resets the search. */
  entry?: number
}>(), { locale: 'gl', entry: 0 })
const emit = defineEmits<{
  /** An admitted choice among the current results, exact to its source. */
  choose: [choice: NameSearchChoice]
  /** Any earlier choice no longer stands; emitted before the change can settle. */
  invalidate: []
}>()
const text = computed(() => searchMessages[props.locale])
const { draft, view, choice, loading, retryable, submit: submitSearch, retry: retrySearch, choose, reset } = useLocationNameSearch()
// Every write of the text, even of the same value, withdraws the choice synchronously.
const searchText = computed({
  get: () => draft.value,
  set: (next: string) => {
    draft.value = next
    emit('invalidate')
  },
})
// An activated retry stays mounted through settlement to preserve keyboard focus.
const retryStarted = ref(false)
watch(draft, () => {
  retryStarted.value = false
})
watch(() => [props.locale, props.entry], () => {
  retryStarted.value = false
  reset()
  emit('invalidate')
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

function select(candidate: GeographicNameCandidate) {
  if (choose(candidate) && choice.value !== undefined) {
    emit('choose', choice.value)
  }
}

function submit() {
  retryStarted.value = false
  submitSearch()
  emit('invalidate')
}

function retry() {
  if (retrySearch()) {
    retryStarted.value = true
    emit('invalidate')
  }
}
</script>

<template>
  <section
    aria-labelledby="location-search-heading"
    data-location-search
    class="space-y-4 rounded-2xl border border-border bg-surface p-5 shadow-[var(--shadow-card)] sm:p-6"
  >
    <h2
      id="location-search-heading"
      class="m-0 font-heading text-xl font-bold text-ink"
    >
      {{ text.heading }}
    </h2>
    <p class="m-0 text-xs leading-relaxed text-ink-muted">
      {{ text.disclosure }}
    </p>
    <p
      data-search-attribution
      class="m-0 text-xs text-ink-muted"
    >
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
          class="font-medium text-secondary"
        >{{ attribution.text }}</a>
      </template>
    </p>
    <form
      role="search"
      novalidate
      data-search-form
      class="flex flex-col gap-3 sm:flex-row sm:items-start"
      @submit.prevent="submit"
    >
      <div class="field m-0 flex-1 gap-1.5">
        <label
          for="location-search-text"
          class="text-sm font-semibold text-ink"
        >{{ text.label }}</label>
        <input
          id="location-search-text"
          v-model="searchText"
          type="search"
          autocomplete="off"
          spellcheck="false"
          aria-describedby="location-search-hint"
          class="min-h-11 w-full rounded-xl border border-border-strong bg-surface px-3.5 py-2 text-base text-ink placeholder:text-ink-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
        >
        <p
          id="location-search-hint"
          class="m-0 text-xs text-ink-muted"
        >
          {{ text.hint }}
        </p>
      </div>
      <button
        type="submit"
        class="inline-flex min-h-11 shrink-0 cursor-pointer items-center justify-center gap-2 rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus sm:mt-6"
      >
        <Search
          class="size-4 shrink-0"
          :stroke-width="1.75"
          aria-hidden="true"
        />{{ text.submit }}
      </button>
    </form>
    <p class="m-0 text-xs text-ink-muted">
      {{ text.coordinateAlternative }}
    </p>
    <p
      role="status"
      data-search-status
      class="m-0 text-sm text-ink-muted"
    >
      {{ statusMessage }}
    </p>
    <button
      v-if="retryable || retryStarted"
      type="button"
      data-search-retry
      :aria-disabled="loading || !retryable ? 'true' : undefined"
      class="inline-flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-disabled:cursor-not-allowed aria-disabled:opacity-70"
      @click="retry"
    >
      {{ text.retry }}
    </button>
    <p
      v-if="response?.mayBeIncomplete"
      class="m-0 max-w-none rounded-xl border border-eval-mixed-border bg-eval-mixed-bg px-3.5 py-2.5 text-xs font-medium text-eval-mixed-fg"
    >
      {{ text.incomplete }}
    </p>
    <fieldset
      v-if="results.length > 0"
      data-search-results
      class="m-0 space-y-2.5 rounded-xl border border-border bg-surface-subtle p-4"
    >
      <legend class="px-1 text-sm font-semibold text-ink">
        {{ text.results }}
      </legend>
      <p class="m-0 text-xs text-ink-muted">
        {{ text.limited }} {{ text.choiceNotice }}
      </p>
      <div
        v-for="(candidate, index) in results"
        :key="`${candidate.source}:${candidate.id}`"
      >
        <label class="flex min-h-11 max-w-none cursor-pointer items-center gap-3 rounded-xl border border-border bg-surface px-3.5 py-2.5 text-sm text-ink transition-colors hover:border-border-strong has-[:checked]:border-primary has-[:checked]:bg-surface-subtle">
          <input
            type="radio"
            name="location-search-result"
            :value="`${candidate.source}:${candidate.id}`"
            :checked="isChosen(candidate)"
            class="size-4 shrink-0 accent-primary"
            @change="select(candidate)"
          >
          {{ descriptions[index] }}
        </label>
      </div>
    </fieldset>
  </section>
</template>
