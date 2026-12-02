<script setup lang="ts">
/**
 * Site banner: the brand linked to the home page, the navigation between the
 * three experiences and, outside it, the language switch. It never sticks to
 * the viewport and wraps onto several rows instead of hiding links in a menu.
 */
import { messages } from '../i18n/messages'
import LanguageSwitch from './LanguageSwitch.vue'
import { siteChromeMessages } from './messages'
import { sectionPaths, type SitePage } from './site-pages'

defineProps<{ page: SitePage }>()
</script>

<!-- Static output is checked against this exact navigation markup; v-for would add fragment markers. -->
<template>
  <header class="site-header">
    <a
      class="site-brand"
      :href="sectionPaths.home[page.locale]"
    >{{ messages[page.locale].brand }}</a>
    <nav :aria-label="siteChromeMessages[page.locale].sections.label">
      <ul>
        <li>
          <a
            :href="sectionPaths.routes[page.locale]"
            :aria-current="page.section === 'routes' ? page.position : undefined"
          >{{ siteChromeMessages[page.locale].sections.routes }}</a>
        </li>
        <li>
          <a
            :href="sectionPaths.locations[page.locale]"
            :aria-current="page.section === 'locations' ? page.position : undefined"
          >{{ siteChromeMessages[page.locale].sections.locations }}</a>
        </li>
        <li>
          <a
            :href="sectionPaths.observations[page.locale]"
            :aria-current="page.section === 'observations' ? page.position : undefined"
          >{{ siteChromeMessages[page.locale].sections.observations }}</a>
        </li>
      </ul>
    </nav>
    <LanguageSwitch
      :locale="page.locale"
      :alternate-path="page.alternatePath"
      :carries-address-state="page.carriesAddressState"
    />
  </header>
</template>

<style>
@layer components {
  .site-header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-xs) var(--space-l);
    padding-block: var(--space-s);
    border-block-end: var(--border-thin) solid var(--color-rule);
  }

  .site-brand {
    display: inline-flex;
    align-items: center;
    min-block-size: var(--target-min);
    font-family: var(--font-heading);
    font-size: var(--font-size-h3);
    font-weight: 650;
    color: var(--color-ink);
    text-decoration: none;
    margin-inline-end: auto;
  }

  .site-brand:visited {
    color: var(--color-ink);
  }

  .site-header nav ul {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--space-l);
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .site-header nav a {
    display: inline-flex;
    align-items: center;
    min-block-size: var(--target-min);
    min-inline-size: var(--target-min);
  }

  .site-header nav a[aria-current] {
    font-weight: 700;
    text-decoration-thickness: 0.1875em;
  }

  .site-header > .language-switch {
    margin: 0;
  }
}
</style>
