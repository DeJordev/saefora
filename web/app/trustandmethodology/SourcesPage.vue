<script setup lang="ts">
import type { Locale } from '../i18n/messages'
import { siteHead } from '../sitechrome/site-head'
import UiCard from '../ui/UiCard.vue'
import { sourceMessages, sourcePaths, sourceReferences } from './source-messages'

/** Renders the source inventory in the language selected by a static page entry. */
const { locale } = defineProps<{ locale: Locale }>()

const text = sourceMessages[locale]

useHead(siteHead({ locale, title: text.title, description: text.description, paths: sourcePaths }))
</script>

<template>
  <main
    id="main-content"
    class="editorial flex flex-col gap-6"
  >
    <h1>{{ text.title }}</h1>

    <div class="grid gap-5">
      <UiCard
        v-for="section in text.sections"
        :key="section.heading"
        as="section"
        variant="default"
        class="gap-3"
      >
        <h2 class="m-0">
          {{ section.heading }}
        </h2>
        <template
          v-for="entry in section.entries"
          :key="entry.description"
        >
          <p class="m-0">
            {{ entry.description }}
          </p>
          <ul
            v-if="entry.links"
            class="m-0 flex flex-col gap-1"
          >
            <li
              v-for="{ reference, label } in entry.links"
              :key="reference"
            >
              <a
                :href="sourceReferences[reference]"
                rel="noreferrer"
              >{{ label }}</a>
            </li>
          </ul>
        </template>
      </UiCard>
    </div>
  </main>
</template>
