<script setup lang="ts">
/**
 * Site banner: the brand linked to the home page, desktop navigation between
 * the three experiences, language switch, and hydrated-only theme toggle and
 * mobile navigation drawer (`UiSheet`). Without scripting or before hydration
 * it renders zero buttons and keeps the navigation links reachable.
 */
import { onMounted, ref } from 'vue'
import { Menu } from 'lucide-vue-next'

import { messages } from '../i18n/messages'
import ThemeToggle from '../ui/ThemeToggle.vue'
import UiSheet from '../ui/UiSheet.vue'
import LanguageSwitch from './LanguageSwitch.vue'
import { siteChromeMessages } from './messages'
import { sectionPaths, type SitePage } from './site-pages'

defineProps<{ page: SitePage }>()

const hydrated = ref(false)
const mobileMenuOpen = ref(false)

onMounted(() => {
  hydrated.value = true
})
</script>

<!-- Static output is checked against this exact navigation markup; v-for would add fragment markers. -->
<template>
  <header class="site-header">
    <a
      class="site-brand"
      :href="sectionPaths.home[page.locale]"
    ><svg
      viewBox="0 0 24 24"
      width="24"
      height="24"
      fill="none"
      aria-hidden="true"
      focusable="false"
      class="site-brand-mark"
    ><circle
      cx="17"
      cy="6.8"
      r="2.2"
      class="site-brand-mark-sun"
    /><path
      d="M2.5 15.8 9.2 6.2 13.5 13 16.3 11.2 21.5 15.8Z"
      fill="currentColor"
    /><line
      x1="2.5"
      y1="19.2"
      x2="21.5"
      y2="19.2"
      stroke-width="2.2"
      stroke-linecap="round"
      class="site-brand-mark-horizon"
    /></svg><span>{{ messages[page.locale].brand }}</span></a>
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
    <div class="site-header-controls">
      <LanguageSwitch
        :locale="page.locale"
        :alternate-paths="page.alternatePaths"
        :carries-address-state="page.carriesAddressState"
      />
      <div
        v-if="hydrated"
        class="site-header-interactive"
      >
        <ThemeToggle :locale="page.locale" />
        <UiSheet
          v-model:open="mobileMenuOpen"
          :title="siteChromeMessages[page.locale].menu.title"
          :description="siteChromeMessages[page.locale].sections.label"
          :locale="page.locale"
          side="right"
        >
          <template #trigger>
            <button
              type="button"
              class="site-header-menu-trigger min-h-11 min-w-11 items-center justify-center rounded-full border border-border bg-surface text-ink transition-colors duration-150 hover:border-border-strong hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
              :aria-label="siteChromeMessages[page.locale].menu.open"
            >
              <Menu
                class="size-5"
                :stroke-width="1.75"
                aria-hidden="true"
              />
            </button>
          </template>
          <ul class="site-drawer-links m-0 flex list-none flex-col gap-1 p-0">
            <li>
              <a
                :href="sectionPaths.routes[page.locale]"
                :aria-current="page.section === 'routes' ? page.position : undefined"
                @click="mobileMenuOpen = false"
              >{{ siteChromeMessages[page.locale].sections.routes }}</a>
            </li>
            <li>
              <a
                :href="sectionPaths.locations[page.locale]"
                :aria-current="page.section === 'locations' ? page.position : undefined"
                @click="mobileMenuOpen = false"
              >{{ siteChromeMessages[page.locale].sections.locations }}</a>
            </li>
            <li>
              <a
                :href="sectionPaths.observations[page.locale]"
                :aria-current="page.section === 'observations' ? page.position : undefined"
                @click="mobileMenuOpen = false"
              >{{ siteChromeMessages[page.locale].sections.observations }}</a>
            </li>
          </ul>
        </UiSheet>
      </div>
      <span
        v-else
        class="site-header-theme-placeholder"
        aria-hidden="true"
      />
    </div>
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
    border-block-end: var(--border-thin) solid var(--color-border);
  }

  .site-brand {
    display: inline-flex;
    align-items: center;
    gap: var(--space-xs);
    min-block-size: var(--target-min);
    font-family: var(--font-heading);
    font-size: var(--font-size-h3);
    font-weight: 700;
    letter-spacing: -0.015em;
    color: var(--color-ink);
    text-decoration: none;
    margin-inline-end: auto;
  }

  .site-brand:visited {
    color: var(--color-ink);
  }

  .site-brand-mark {
    color: var(--color-primary);
    flex-shrink: 0;
  }

  .site-brand-mark-sun {
    fill: var(--color-secondary);
  }

  .site-brand-mark-horizon {
    stroke: var(--color-secondary);
  }

  .site-header nav ul {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2xs) var(--space-l);
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .site-header nav a {
    display: inline-flex;
    align-items: center;
    min-block-size: var(--target-min);
    min-inline-size: var(--target-min);
    color: var(--color-ink-muted);
    font-weight: 500;
    text-decoration: none;
    border-block-end: 0.125rem solid transparent;
    transition: color 150ms ease, border-color 150ms ease;
  }

  .site-header nav a:visited {
    color: var(--color-ink-muted);
  }

  .site-header nav a:hover {
    color: var(--color-ink);
  }

  .site-header nav a[aria-current] {
    color: var(--color-ink);
    font-weight: 700;
    border-block-end-color: var(--color-primary);
  }

  .site-header-controls {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-s);
    /* Stays at the inline end when it wraps, so the language menu opens inside the viewport. */
    margin-inline-start: auto;
  }

  .site-header-interactive {
    display: inline-flex;
    align-items: center;
    gap: var(--space-xs);
  }

  .site-header-theme-placeholder {
    display: none;
  }

  .site-header-menu-trigger {
    display: none;
  }

  @media (scripting: enabled) {
    .site-header-theme-placeholder {
      display: inline-block;
      inline-size: var(--target-min);
      block-size: var(--target-min);
      flex-shrink: 0;
    }
  }

  @media (max-width: 47.999rem) and (scripting: enabled) {
    .site-header nav {
      display: none;
    }

    .site-header-theme-placeholder {
      inline-size: calc(2 * var(--target-min) + var(--space-xs));
    }

    .site-header-menu-trigger {
      display: inline-flex;
    }
  }

  .site-drawer-links a {
    display: flex;
    align-items: center;
    min-block-size: var(--target-min);
    padding: var(--space-xs) var(--space-s);
    border-radius: 0.75rem;
    color: var(--color-ink);
    font-weight: 500;
    text-decoration: none;
  }

  .site-drawer-links a:visited {
    color: var(--color-ink);
  }

  .site-drawer-links a:hover {
    background-color: var(--color-surface-subtle);
  }

  .site-drawer-links a[aria-current] {
    background-color: var(--color-surface-subtle);
    color: var(--color-primary);
    font-weight: 700;
  }
}
</style>
