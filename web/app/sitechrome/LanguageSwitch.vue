<script setup lang="ts">
/**
 * Shows «Galego · Español»: the active language as marked text and the other
 * as an ordinary link to the equivalent page, which works without scripting.
 * After hydration, a page that keeps its state in the address hands its
 * current query and fragment to the other locale when the link is used.
 */
import type { Locale } from '../i18n/messages'
import { languageNames } from './messages'

const props = defineProps<{
  locale: Locale
  alternatePath: string
  carriesAddressState: boolean
}>()

// The address is read when the link is about to be used rather than tracked:
// the location experience rewrites its fragment through the History API,
// which the router does not observe.
function carryAddressState(event: Event) {
  if (!props.carriesAddressState) return
  const link = event.currentTarget as HTMLAnchorElement
  link.setAttribute('href', `${props.alternatePath}${window.location.search}${window.location.hash}`)
}
</script>

<!-- Static output is checked against this exact markup. -->
<template>
  <p class="language-switch">
    <strong
      v-if="locale === 'gl'"
      lang="gl"
    >{{ languageNames.gl }}</strong>
    <a
      v-else
      :href="alternatePath"
      hreflang="gl"
      lang="gl"
      @focus="carryAddressState"
      @pointerenter="carryAddressState"
      @click="carryAddressState"
      @auxclick="carryAddressState"
    >{{ languageNames.gl }}</a>
    <span aria-hidden="true"> · </span>
    <strong
      v-if="locale === 'es'"
      lang="es"
    >{{ languageNames.es }}</strong>
    <a
      v-else
      :href="alternatePath"
      hreflang="es"
      lang="es"
      @focus="carryAddressState"
      @pointerenter="carryAddressState"
      @click="carryAddressState"
      @auxclick="carryAddressState"
    >{{ languageNames.es }}</a>
  </p>
</template>

<style>
@layer components {
  .language-switch {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    margin: 0;
    font-size: var(--font-size-small);
    color: var(--color-ink-muted);
  }

  .language-switch > a,
  .language-switch > strong {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-block-size: var(--target-min);
    min-inline-size: var(--target-min);
    padding-inline: var(--space-2xs);
  }

  .language-switch > strong {
    color: var(--color-ink);
    font-weight: 700;
  }

  .language-switch > a {
    color: var(--color-link);
    font-weight: 500;
    text-decoration: none;
  }

  .language-switch > a:hover {
    text-decoration: underline;
  }
}
</style>
