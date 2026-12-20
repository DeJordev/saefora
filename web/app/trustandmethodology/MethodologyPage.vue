<script setup lang="ts">
import { methodologyPolicy } from '../hikingevaluation/methodology-policy'
import { messages, type Locale } from '../i18n/messages'
import { observationPaths } from '../observationhistory/messages'
import { siteHead } from '../sitechrome/site-head'
import UiCard from '../ui/UiCard.vue'
import UiStatusBadge from '../ui/UiStatusBadge.vue'
import { methodologyMessages, methodologyPaths } from './messages'

/** Static editorial explanation for a fixed, localized page entry. */
const { locale } = defineProps<{ locale: Locale }>()

const text = methodologyMessages[locale]
const version = methodologyPolicy(undefined).version
const categories = messages[locale].evaluation.categories
const precedence = [
  { tone: 'unfavorable', label: categories.unfavorable },
  { tone: 'incomplete', label: categories.incomplete.split(':')[0] ?? categories.incomplete },
  { tone: 'mixed', label: categories.mixed },
  { tone: 'favorable', label: categories.favorable },
] as const

useHead(siteHead({ locale, title: text.title, description: text.description, paths: methodologyPaths }))
</script>

<template>
  <main
    id="main-content"
    class="editorial flex flex-col gap-6"
  >
    <div class="flex flex-col gap-3">
      <h1>{{ text.title }}</h1>
      <p class="m-0 text-lg text-ink-muted">
        {{ text.introduction }}
      </p>
    </div>

    <UiCard
      as="section"
      variant="default"
      class="gap-4"
    >
      <template #header>
        <h2 class="mt-0 mb-0">
          {{ text.evaluation }}
        </h2>
        <p class="mb-0 text-sm text-ink-muted">
          {{ text.policy }} <code class="rounded bg-surface-subtle px-2 py-0.5 font-mono text-xs text-ink">{{ version }}</code>
        </p>
      </template>

      <ul class="m-0 flex list-none flex-wrap items-center gap-2 p-0">
        <li
          v-for="item in precedence"
          :key="item.tone"
          class="max-w-none"
        >
          <UiStatusBadge
            :tone="item.tone"
            :label="item.label"
          />
        </li>
      </ul>

      <p class="m-0">
        {{ text.indicators }}
      </p>

      <div class="grid gap-4 md:grid-cols-2">
        <UiCard
          as="div"
          variant="subtle"
          class="gap-2"
        >
          <h3 class="m-0">
            {{ text.limitingHeading }}
          </h3>
          <p class="m-0">
            {{ text.limitingExample }}
          </p>
        </UiCard>

        <UiCard
          as="div"
          variant="subtle"
          class="gap-2"
        >
          <h3 class="m-0">
            {{ text.missingHeading }}
          </h3>
          <p class="m-0">
            {{ text.missingExample }}
          </p>
        </UiCard>
      </div>

      <p class="mb-0 text-sm text-ink-muted">
        {{ text.notices }}
      </p>
    </UiCard>

    <UiCard
      as="section"
      variant="default"
      class="gap-3"
    >
      <h2 class="m-0">
        {{ text.observations }}
      </h2>
      <p class="m-0">
        {{ text.source }}
      </p>
      <p class="m-0">
        {{ text.coverage }}
      </p>
      <p class="m-0">
        <a :href="observationPaths[locale]">{{ text.archive }}</a>
      </p>
    </UiCard>
  </main>
</template>
