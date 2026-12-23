<script setup lang="ts">
/**
 * Static home page: presents the service, offers the two experiences and the
 * observation archive, and points to the methodology. It never calls the API.
 */
import { ChartLine, Compass, Footprints, Info } from 'lucide-vue-next'

import { messages, type Locale } from '../i18n/messages'
import { territoryPath } from '../routeexperience/territory'
import { territoryMessages } from '../routeexperience/territory-messages'
import { siteHead } from '../sitechrome/site-head'
import { sectionPaths } from '../sitechrome/site-pages'
import UiCard from '../ui/UiCard.vue'
import { homeMessages } from './messages'

const { locale } = defineProps<{ locale: Locale }>()

const text = homeMessages[locale]
// Territory pages exist only in a route page generation with placed routes.
const { hasTerritoryPages } = useRuntimeConfig().public

useHead(siteHead({
  locale,
  title: text.title,
  description: text.description,
  paths: sectionPaths.home,
  website: true,
}))
</script>

<template>
  <main
    id="main-content"
    class="home flex flex-col gap-8"
  >
    <section class="home-hero relative overflow-hidden rounded-2xl border border-border bg-surface px-6 py-8 sm:px-10 sm:py-12">
      <svg
        viewBox="0 0 800 220"
        fill="none"
        class="pointer-events-none absolute inset-0 size-full text-border opacity-45"
        aria-hidden="true"
        focusable="false"
        preserveAspectRatio="none"
      >
        <path
          d="M-40 190 C160 120 340 210 540 120 C660 66 740 85 840 40"
          stroke="currentColor"
          stroke-width="1.25"
        />
        <path
          d="M-40 145 C180 80 350 165 560 85 C680 40 750 55 840 10"
          stroke="currentColor"
          stroke-width="1"
        />
      </svg>
      <div class="relative z-10 flex flex-col gap-3">
        <p class="mb-0 text-sm font-semibold uppercase tracking-wide text-primary">
          {{ text.title }}
        </p>
        <h1 class="mb-0">
          {{ messages[locale].brand }}
        </h1>
        <p class="home-presentation mb-0 text-ink-muted">
          {{ text.presentation }}
        </p>
      </div>
    </section>

    <section
      aria-labelledby="home-entries"
      class="flex flex-col gap-5"
    >
      <h2
        id="home-entries"
        class="m-0"
      >
        {{ text.entries }}
      </h2>
      <ul class="home-entries m-0 grid list-none gap-5 p-0 md:grid-cols-2">
        <li>
          <UiCard
            variant="interactive"
            class="flex h-full flex-col justify-between gap-5"
          >
            <div class="flex flex-col gap-3">
              <span class="inline-flex size-11 items-center justify-center rounded-xl bg-surface-subtle text-primary">
                <Footprints
                  class="size-5"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
              </span>
              <p class="mb-0 text-ink">
                {{ text.routesDescription }}
              </p>
            </div>
            <p class="mb-0">
              <a :href="sectionPaths.routes[locale]">{{ text.routes }}</a>
            </p>
          </UiCard>
        </li>
        <li>
          <UiCard
            variant="interactive"
            class="flex h-full flex-col justify-between gap-5"
          >
            <div class="flex flex-col gap-3">
              <span class="inline-flex size-11 items-center justify-center rounded-xl bg-surface-subtle text-secondary">
                <Compass
                  class="size-5"
                  :stroke-width="1.75"
                  aria-hidden="true"
                />
              </span>
              <p class="mb-0 text-ink">
                {{ text.locationsDescription }}
              </p>
            </div>
            <p class="mb-0">
              <a :href="sectionPaths.locations[locale]">{{ text.locations }}</a>
            </p>
          </UiCard>
        </li>
      </ul>

      <UiCard
        variant="default"
        class="home-observations flex flex-col justify-between gap-4 sm:flex-row sm:items-center"
      >
        <div class="flex items-start gap-4">
          <span class="inline-flex size-11 shrink-0 items-center justify-center rounded-xl bg-surface-subtle text-ink">
            <ChartLine
              class="size-5"
              :stroke-width="1.75"
              aria-hidden="true"
            />
          </span>
          <p class="mb-0 text-ink">
            {{ text.observationsDescription }}
          </p>
        </div>
        <p class="mb-0 shrink-0">
          <a :href="sectionPaths.observations[locale]">{{ text.observations }}</a>
        </p>
      </UiCard>
      <p
        v-if="hasTerritoryPages"
        class="mb-0"
      >
        <a
          class="standalone-link"
          :href="territoryPath(locale, [])"
        >{{ territoryMessages[locale].indexTitle }}</a>
      </p>
    </section>

    <UiCard
      variant="subtle"
      as="aside"
      class="home-note flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
    >
      <div class="flex items-start gap-3">
        <Info
          class="mt-0.5 size-5 shrink-0 text-ink-muted"
          :stroke-width="1.75"
          aria-hidden="true"
        />
        <p class="mb-0 text-sm text-ink-muted">
          {{ text.note }}
        </p>
      </div>
      <a :href="sectionPaths.methodology[locale]">{{ text.methodology }}</a>
    </UiCard>
  </main>
</template>

<style>
@layer components {
  .home-presentation {
    font-size: var(--font-size-h3);
    line-height: var(--line-height-body);
  }

  .home-entries li {
    max-inline-size: none;
  }

  .home-entries a,
  .home-observations a {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-block-size: var(--target-min);
    padding: var(--space-xs) var(--space-l);
    border-radius: 9999px;
    font-weight: 700;
    text-decoration: none;
    transition: background-color 150ms ease, border-color 150ms ease;
  }

  .home-entries a,
  .home-entries a:visited {
    background-color: var(--color-primary);
    color: var(--color-on-primary);
    border: var(--border-thin) solid var(--color-primary);
  }

  .home-entries a:hover {
    opacity: 0.92;
    text-decoration: none;
  }

  .home-observations a,
  .home-observations a:visited {
    background-color: var(--color-surface);
    color: var(--color-ink);
    border: var(--border-thin) solid var(--color-border-strong);
  }

  .home-observations a:hover {
    background-color: var(--color-surface-subtle);
    text-decoration: none;
  }

  .home-note a {
    display: inline-flex;
    align-items: center;
    flex-shrink: 0;
    min-block-size: var(--target-min);
    font-size: var(--font-size-small);
    font-weight: 700;
  }
}
</style>
