<!--
  Every route of a generated catalogue page as ordinary links with their
  magnitudes, complete without JavaScript and without controls that need it.
-->
<script setup lang="ts">
import { computed } from 'vue'

import { messages, type Locale } from '../i18n/messages'
import UiDataTable from '../ui/UiDataTable.vue'
import { listingColumns, listingRows } from './catalogue-table'
import { detailPath } from './navigation-query'
import type { ListedRoute } from './static-listing'

const props = defineProps<{ locale: Locale, listing: readonly ListedRoute[] }>()

const columns = computed(() => listingColumns(props.locale))
const rows = computed(() => listingRows(props.listing, props.locale))
</script>

<template>
  <UiDataTable
    data-static-listing
    :caption="messages[locale].catalogue.tableCaption"
    :columns="columns"
    :rows="rows"
    row-key="id"
    :locale="locale"
    hide-caption
  >
    <template #cell-name="{ row }">
      <a
        :href="detailPath(locale, row.id)"
        :lang="row.nameLang"
        :data-listed-route="row.id"
        class="inline-flex min-h-11 items-center font-semibold whitespace-normal text-ink no-underline underline-offset-4 hover:text-secondary hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
      >{{ row.nameText }}</a>
    </template>
  </UiDataTable>
</template>
