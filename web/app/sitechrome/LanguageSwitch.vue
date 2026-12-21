<script setup lang="ts">
/**
 * Language menu on a native `<details>`: the summary shows the active code and
 * the list names each language, the active one marked and the other an ordinary
 * link to the equivalent page, so it works without scripting. After hydration,
 * Escape and outside clicks close it, and a page that keeps its state in the
 * address hands its current query and fragment to the other locale.
 */
import { onMounted, onUnmounted, useTemplateRef } from 'vue'

import { publishedLocales, type Locale } from '../i18n/locales'
import { languageNames, siteChromeMessages } from './messages'

const props = defineProps<{
  locale: Locale
  alternatePaths: Record<Locale, string>
  carriesAddressState: boolean
}>()

const menu = useTemplateRef<HTMLDetailsElement>('menu')

// The address is read when the link is about to be used rather than tracked:
// the location experience rewrites its fragment through the History API,
// which the router does not observe.
function carryAddressState(event: Event) {
  if (!props.carriesAddressState) return
  const link = event.currentTarget as HTMLAnchorElement
  link.setAttribute('href', `${props.alternatePaths[link.hreflang as Locale]}${window.location.search}${window.location.hash}`)
}

function closeOnEscape(event: KeyboardEvent) {
  if (event.key !== 'Escape' || !menu.value?.open) return
  menu.value.open = false
  menu.value.querySelector('summary')?.focus()
}

function closeOnOutsideClick(event: MouseEvent) {
  if (!menu.value?.open || menu.value.contains(event.target as Node)) return
  menu.value.open = false
}

onMounted(() => {
  document.addEventListener('keydown', closeOnEscape)
  document.addEventListener('click', closeOnOutsideClick)
})

onUnmounted(() => {
  document.removeEventListener('keydown', closeOnEscape)
  document.removeEventListener('click', closeOnOutsideClick)
})
</script>

<!-- Static output is checked against this exact markup. -->
<template>
  <details
    ref="menu"
    class="language-switch"
  >
    <summary>
      <svg
        viewBox="0 0 24 24"
        width="18"
        height="18"
        fill="none"
        stroke="currentColor"
        stroke-width="1.75"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
        focusable="false"
      ><path d="M12 2a10 10 0 1 0 0 20 10 10 0 1 0 0-20M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20M2 12h20" /></svg><span class="visually-hidden">{{ siteChromeMessages[locale].language }}: </span><span>{{ locale.toUpperCase() }}</span><svg
        viewBox="0 0 24 24"
        width="16"
        height="16"
        fill="none"
        stroke="currentColor"
        stroke-width="1.75"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
        focusable="false"
        class="language-switch-chevron"
      ><path d="m6 9 6 6 6-6" /></svg>
    </summary>
    <ul>
      <li
        v-for="language in publishedLocales"
        :key="language"
      >
        <strong
          v-if="language === locale"
          :lang="language"
          aria-current="true"
        >{{ languageNames[language] }}</strong>
        <a
          v-else
          :href="alternatePaths[language]"
          :hreflang="language"
          :lang="language"
          @focus="carryAddressState"
          @pointerenter="carryAddressState"
          @click="carryAddressState"
          @auxclick="carryAddressState"
        >{{ languageNames[language] }}</a>
      </li>
    </ul>
  </details>
</template>

<style>
@layer components {
  .language-switch {
    position: relative;
    margin: 0;
    font-size: var(--font-size-small);
  }

  .language-switch > summary {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: var(--space-2xs);
    min-block-size: var(--target-min);
    min-inline-size: var(--target-min);
    padding-inline: var(--space-xs);
    border: var(--border-thin) solid var(--color-border);
    border-radius: 9999px;
    background-color: var(--color-surface);
    color: var(--color-ink);
    font-weight: 700;
    list-style: none;
    cursor: pointer;
  }

  .language-switch > summary::-webkit-details-marker {
    display: none;
  }

  .language-switch > summary:hover {
    border-color: var(--color-border-strong);
    background-color: var(--color-surface-subtle);
  }

  .language-switch[open] .language-switch-chevron {
    rotate: 180deg;
  }

  .language-switch > ul {
    position: absolute;
    inset-inline-end: 0;
    inset-block-start: calc(100% + var(--space-2xs));
    z-index: 20;
    min-inline-size: 9rem;
    margin: 0;
    padding: var(--space-2xs);
    border: var(--border-thin) solid var(--color-border);
    border-radius: 0.75rem;
    background-color: var(--color-surface);
    list-style: none;
  }

  .language-switch li > * {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-block-size: var(--target-min);
    padding-inline: var(--space-s);
    border-radius: 0.5rem;
    color: var(--color-ink);
    font-weight: 500;
    text-decoration: none;
  }

  .language-switch li > a:visited {
    color: var(--color-ink);
  }

  .language-switch li > a:hover {
    background-color: var(--color-surface-subtle);
  }

  .language-switch li > strong {
    background-color: var(--color-surface-subtle);
    color: var(--color-primary);
    font-weight: 700;
  }

  .language-switch li > strong::after {
    content: '✓' / '';
  }
}
</style>
