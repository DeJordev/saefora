<script setup lang="ts">
/**
 * Site footer: the navigation to the pages that explain the service, the
 * data attribution linked to its sources and licences, and the brand.
 */
import { messages } from '../i18n/messages'
import { siteChromeMessages } from './messages'
import { sectionPaths, type SitePage } from './site-pages'

defineProps<{ page: SitePage }>()
</script>

<!-- Static output is checked against this exact navigation markup; v-for would add fragment markers. -->
<template>
  <footer class="site-footer">
    <nav :aria-label="siteChromeMessages[page.locale].service.label">
      <ul>
        <li>
          <a
            :href="sectionPaths.methodology[page.locale]"
            :aria-current="page.section === 'methodology' ? page.position : undefined"
          >{{ siteChromeMessages[page.locale].service.methodology }}</a>
        </li>
        <li>
          <a
            :href="sectionPaths.sources[page.locale]"
            :aria-current="page.section === 'sources' ? page.position : undefined"
          >{{ siteChromeMessages[page.locale].service.sources }}</a>
        </li>
        <li>
          <a
            :href="sectionPaths.privacy[page.locale]"
            :aria-current="page.section === 'privacy' ? page.position : undefined"
          >{{ siteChromeMessages[page.locale].service.privacy }}</a>
        </li>
        <li>
          <a
            :href="sectionPaths.status[page.locale]"
            :aria-current="page.section === 'status' ? page.position : undefined"
          >{{ siteChromeMessages[page.locale].service.status }}</a>
        </li>
      </ul>
    </nav>
    <p class="site-attribution">
      <a :href="sectionPaths.sources[page.locale]">{{ siteChromeMessages[page.locale].attribution }}</a>
    </p>
    <p class="site-footer-brand">
      {{ messages[page.locale].brand }}
    </p>
  </footer>
</template>

<style>
@layer components {
  /*
   * The footer persists while pages swap beneath it. As a scroll anchor it
   * would drag the restored scroll position to the bottom for a frame, so it
   * never anchors.
   */
  .site-footer {
    overflow-anchor: none;
    padding-block: var(--space-l) var(--space-xl);
    border-block-start: var(--border-thin) solid var(--color-rule);
  }

  .site-footer nav ul {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--space-l);
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .site-footer nav a,
  .site-footer > p > a {
    display: inline-flex;
    align-items: center;
    min-block-size: var(--target-min);
    min-inline-size: var(--target-min);
  }

  .site-footer nav a[aria-current] {
    font-weight: 700;
    text-decoration-thickness: 0.1875em;
  }

  .site-footer-brand {
    font-family: var(--font-heading);
    font-weight: 650;
    margin-block-end: 0;
  }
}
</style>
