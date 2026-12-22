<!--
  A breadcrumb trail: linked or plain ancestors and, when a page is shown, its
  own name. Structured data repeats the elements marked data-crumb.
-->
<script setup lang="ts">
import type { Breadcrumb } from '../sitechrome/site-head'
import type { DisplayText } from './route-facts'

type Crumb = Breadcrumb & Pick<DisplayText, 'lang'>

defineProps<{ label: string, ancestors: readonly Crumb[], current?: Crumb }>()
</script>

<template>
  <nav :aria-label="label">
    <ol class="m-0 flex list-none flex-wrap items-center gap-x-2 p-0 text-sm text-ink-muted">
      <li
        v-for="(crumb, index) in ancestors"
        :key="crumb.name"
        class="flex items-center gap-x-2"
      >
        <span
          v-if="index > 0"
          aria-hidden="true"
        >›</span>
        <a
          v-if="crumb.path"
          data-crumb
          class="inline-flex min-h-11 items-center text-secondary"
          :href="crumb.path"
          :lang="crumb.lang"
        >{{ crumb.name }}</a>
        <span
          v-else
          data-crumb
          :lang="crumb.lang"
        >{{ crumb.name }}</span>
      </li>
      <li
        v-if="current"
        class="flex min-w-0 items-center gap-x-2"
      >
        <span aria-hidden="true">›</span>
        <span
          data-crumb
          aria-current="page"
          class="min-w-0 [overflow-wrap:anywhere]"
          :lang="current.lang"
        >{{ current.name }}</span>
      </li>
    </ol>
  </nav>
</template>
