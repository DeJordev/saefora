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
    <div class="site-footer-meta">
      <p class="site-attribution">
        <a :href="sectionPaths.sources[page.locale]">{{ siteChromeMessages[page.locale].attribution }}</a>
      </p>
      <p class="site-footer-brand">
        {{ messages[page.locale].brand }}
      </p>
    </div>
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
    margin-block-start: var(--space-xl);
    padding-block: var(--space-l) var(--space-xl);
    border-block-start: var(--border-thin) solid var(--color-border);
  }

  .site-footer nav ul {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2xs) var(--space-l);
    margin: 0 0 var(--space-m);
    padding: 0;
    list-style: none;
  }

  .site-footer nav a,
  .site-footer-meta a {
    display: inline-flex;
    align-items: center;
    min-block-size: var(--target-min);
    min-inline-size: var(--target-min);
    font-size: var(--font-size-small);
    color: var(--color-ink-muted);
    text-decoration: none;
  }

  .site-footer nav a:visited,
  .site-footer-meta a:visited {
    color: var(--color-ink-muted);
  }

  .site-footer nav a:hover,
  .site-footer-meta a:hover {
    color: var(--color-ink);
    text-decoration: underline;
  }

  .site-footer nav a[aria-current] {
    color: var(--color-ink);
    font-weight: 700;
    text-decoration: underline;
    text-decoration-thickness: 0.125em;
  }

  .site-footer-meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-xs) var(--space-l);
    padding-block-start: var(--space-m);
    border-block-start: var(--border-thin) solid var(--color-border);
  }

  .site-attribution {
    margin: 0;
  }

  .site-footer-brand {
    margin: 0;
    font-family: var(--font-heading);
    font-size: var(--font-size-small);
    font-weight: 700;
    color: var(--color-ink);
  }
}
</style>
