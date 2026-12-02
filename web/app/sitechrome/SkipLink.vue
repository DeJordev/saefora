<script setup lang="ts">
/**
 * First focusable element of every page. It stays off-screen until it
 * receives keyboard focus and moves focus to the page's main landmark, which
 * must carry id="main-content".
 */
import type { Locale } from '../i18n/messages'
import { siteChromeMessages } from './messages'

defineProps<{
  locale: Locale
}>()
</script>

<template>
  <a
    class="skip-link"
    href="#main-content"
  >{{ siteChromeMessages[locale].skipToContent }}</a>
</template>

<style>
@layer components {
  .skip-link {
    position: absolute;
    inset-inline-start: var(--space-m);
    inset-block-start: var(--space-m);
    z-index: 1;
    display: inline-flex;
    align-items: center;
    min-block-size: var(--target-min);
    padding: var(--space-xs) var(--space-m);
    background-color: var(--color-surface);
    color: var(--color-link);
    font-weight: 700;
    border: var(--border-thin) solid var(--color-rule);
    transform: translateY(calc(-100% - 2 * var(--space-m)));
  }

  .skip-link:focus-visible {
    transform: none;
  }
}
</style>
