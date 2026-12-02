<script setup lang="ts">
/**
 * Static home page: presents the service, offers the two experiences and the
 * observation archive, and points to the methodology. It never calls the API.
 */
import { messages, type Locale } from '../i18n/messages'
import { siteHead } from '../sitechrome/site-head'
import { sectionPaths } from '../sitechrome/site-pages'
import { homeMessages } from './messages'

const { locale } = defineProps<{ locale: Locale }>()

const text = homeMessages[locale]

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
    class="home"
  >
    <h1>{{ messages[locale].brand }}</h1>
    <p class="home-presentation">
      {{ text.presentation }}
    </p>
    <section aria-labelledby="home-entries">
      <h2 id="home-entries">
        {{ text.entries }}
      </h2>
      <ul class="home-entries">
        <li>
          <a :href="sectionPaths.routes[locale]">{{ text.routes }}</a>
        </li>
        <li>
          <a :href="sectionPaths.locations[locale]">{{ text.locations }}</a>
        </li>
      </ul>
      <p>
        <a :href="sectionPaths.observations[locale]">{{ text.observations }}</a>
      </p>
    </section>
    <p class="home-note">
      {{ text.note }}
      <a :href="sectionPaths.methodology[locale]">{{ text.methodology }}</a>
    </p>
  </main>
</template>

<style>
@layer components {
  .home-presentation {
    font-size: var(--font-size-h3);
  }

  .home-entries {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-m);
    padding: 0;
    list-style: none;
  }

  .home-entries a {
    display: inline-flex;
    align-items: center;
    min-block-size: var(--target-min);
    padding: var(--space-xs) var(--space-l);
    border: var(--border-thin) solid currentcolor;
    font-weight: 700;
  }

  .home section > p > a {
    display: inline-flex;
    align-items: center;
    min-block-size: var(--target-min);
  }

  .home-note {
    padding-block-start: var(--space-m);
    border-block-start: var(--border-thin) solid var(--color-rule);
  }
}
</style>
