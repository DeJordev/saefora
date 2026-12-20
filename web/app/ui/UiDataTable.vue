<script lang="ts">
export type { SortDirection, SortState, UiDataTableColumn } from './data-table'
</script>

<script setup lang="ts" generic="Row extends Record<string, unknown>">
/**
 * Data table with keyboard-focusable scroll region named after its caption,
 * plus optional search filtering, accessible sorting (`aria-sort`), pagination
 * and external row revelation.
 */
import { ArrowDown, ArrowUp, ArrowUpDown, Search } from 'lucide-vue-next'
import { computed, ref, useId, watch } from 'vue'

import type { Locale } from '../i18n/messages'
import {
  DEFAULT_PAGE_SIZE_OPTIONS,
  filterRows,
  findRowPage,
  formatPageStatus,
  formatShowingText,
  nextSortState,
  paginateRows,
  shouldShowPagination,
  sortRows,
  tableCellClass,
  type SortState,
  type UiDataTableColumn,
} from './data-table'
import { uiMessages } from './messages'
import UiButton from './UiButton.vue'
import UiDataTablePagination from './UiDataTablePagination.vue'

const props = withDefaults(defineProps<{
  caption: string
  columns: readonly UiDataTableColumn<Row>[]
  rows: readonly Row[]
  rowKey: keyof Row & string
  stickyHeader?: boolean
  hideCaption?: boolean
  locale?: Locale
  searchable?: boolean
  searchLabel?: string
  searchPlaceholder?: string
  emptySearchMessage?: string
  rowSearchText?: (row: Row) => string
  paginated?: boolean
  initialPageSize?: number
  pageSizeOptions?: readonly number[]
  initialSort?: SortState | null
  selectedRowKey?: string | null
}>(), {
  stickyHeader: false,
  hideCaption: false,
  locale: 'gl',
  searchable: false,
  searchLabel: undefined,
  searchPlaceholder: undefined,
  emptySearchMessage: undefined,
  rowSearchText: undefined,
  paginated: false,
  initialPageSize: DEFAULT_PAGE_SIZE_OPTIONS[0],
  pageSizeOptions: () => DEFAULT_PAGE_SIZE_OPTIONS,
  initialSort: null,
  selectedRowKey: null,
})

defineSlots<Record<`cell-${string}`, (scope: { row: Row, value: unknown }) => unknown>>()

const captionId = useId()
const searchId = useId()

const searchQuery = ref('')
const sortState = ref<SortState | null>(props.initialSort ? { ...props.initialSort } : null)
const pageSize = ref(props.initialPageSize)
const currentPage = ref(1)

const text = computed(() => uiMessages[props.locale].table)
const resolvedSearchLabel = computed(() => props.searchLabel ?? text.value.searchLabel)
const resolvedSearchPlaceholder = computed(() => props.searchPlaceholder ?? text.value.searchPlaceholder)
const resolvedEmptySearchMessage = computed(() => props.emptySearchMessage ?? text.value.noMatches)

function applySort(list: readonly Row[]): Row[] {
  const active = sortState.value
  const column = active && props.columns.find(item => item.key === active.key && item.sortable)
  return active && column ? sortRows(list, column, active.direction, props.locale) : [...list]
}

const filteredRows = computed(() =>
  props.searchable ? filterRows(props.rows, props.columns, searchQuery.value, props.rowSearchText) : [...props.rows],
)
const sortedRows = computed(() => applySort(filteredRows.value))
const showPagination = computed(() => shouldShowPagination(props.paginated, props.rows.length, props.pageSizeOptions))
const pageSlice = computed(() => paginateRows(sortedRows.value, currentPage.value, pageSize.value))
const displayRows = computed(() => (showPagination.value ? pageSlice.value.items : sortedRows.value))
const showingText = computed(() => formatShowingText(pageSlice.value, text.value))
const pageStatusText = computed(() => formatPageStatus(pageSlice.value, text.value.pageStatus))

function columnAriaSort(column: UiDataTableColumn<Row>): 'none' | 'ascending' | 'descending' | undefined {
  if (!column.sortable) return undefined
  return sortState.value?.key === column.key ? sortState.value.direction : 'none'
}

function sortIcon(columnKey: string) {
  if (sortState.value?.key !== columnKey) return ArrowUpDown
  return sortState.value.direction === 'ascending' ? ArrowUp : ArrowDown
}

function isSelectedRow(row: Row): boolean {
  return props.selectedRowKey !== null && String(row[props.rowKey]) === props.selectedRowKey
}

function onSearchInput(event: Event): void {
  searchQuery.value = (event.target as HTMLInputElement).value
  currentPage.value = 1
}

function clearSearch(): void {
  searchQuery.value = ''
  currentPage.value = 1
}

function toggleSort(columnKey: string): void {
  sortState.value = nextSortState(sortState.value, columnKey)
  currentPage.value = 1
}

function setPageSize(nextSize: number): void {
  pageSize.value = nextSize
  currentPage.value = 1
}

function goToPage(page: number): void {
  currentPage.value = Math.min(Math.max(1, page), pageSlice.value.totalPages)
}

function revealRow(targetKey: string): boolean {
  let page = findRowPage(sortedRows.value, props.rowKey, targetKey, pageSize.value)
  if (page === null && props.searchable && searchQuery.value.length > 0) {
    page = findRowPage(applySort(props.rows), props.rowKey, targetKey, pageSize.value)
    if (page === null) return false
    searchQuery.value = ''
  }
  if (page === null) return false
  if (props.paginated) currentPage.value = page
  return true
}

watch(() => props.selectedRowKey, (key) => {
  if (key) revealRow(key)
}, { immediate: true })

defineExpose({ revealRow })
</script>

<template>
  <div class="flex flex-col gap-3">
    <div
      v-if="searchable"
      class="flex flex-wrap items-center gap-2"
    >
      <label
        :for="searchId"
        class="visually-hidden"
      >
        {{ resolvedSearchLabel }}
      </label>
      <div class="relative min-w-48 flex-1">
        <Search
          aria-hidden="true"
          class="pointer-events-none absolute top-1/2 start-3 h-4 w-4 -translate-y-1/2 text-ink-muted"
        />
        <input
          :id="searchId"
          type="search"
          :value="searchQuery"
          :placeholder="resolvedSearchPlaceholder"
          class="min-h-11 w-full rounded-xl border border-border-strong bg-surface py-2 ps-9 pe-3.5 text-base text-ink placeholder:text-ink-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
          @input="onSearchInput"
        >
      </div>
      <UiButton
        v-if="searchQuery.length > 0"
        variant="secondary"
        size="sm"
        @click="clearSearch"
      >
        {{ text.clearSearch }}
      </UiButton>
    </div>

    <div
      role="region"
      tabindex="0"
      :aria-labelledby="captionId"
      :class="[
        'relative overflow-x-auto rounded-xl border border-border bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus',
        props.stickyHeader ? 'max-h-[28rem] overflow-y-auto' : '',
      ]"
    >
      <table class="m-0 w-full border-collapse text-sm">
        <caption
          :id="captionId"
          :class="hideCaption ? 'visually-hidden' : 'sticky start-0 px-3 pt-3 pb-2 text-start font-semibold text-ink'"
        >
          {{ caption }}
        </caption>
        <thead>
          <tr>
            <th
              v-for="column in columns"
              :key="column.key"
              scope="col"
              :aria-sort="columnAriaSort(column)"
              :class="[
                'border-b-2 border-border-strong bg-surface-subtle px-3 py-2.5 align-bottom text-xs font-semibold tracking-wide text-ink-muted uppercase',
                column.numeric ? 'text-end' : 'text-start',
                stickyHeader ? 'sticky top-0 z-10' : '',
              ]"
            >
              <button
                v-if="column.sortable"
                type="button"
                :class="[
                  'inline-flex min-h-11 cursor-pointer items-center gap-1.5 rounded-lg border-0 bg-transparent px-1 py-1 text-xs font-semibold tracking-wide text-ink-muted uppercase hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus',
                  column.numeric ? 'flex-row-reverse' : '',
                ]"
                @click="toggleSort(column.key)"
              >
                <span>{{ column.label }}</span>
                <component
                  :is="sortIcon(column.key)"
                  aria-hidden="true"
                  :class="['h-3.5 w-3.5 shrink-0', sortState?.key === column.key ? '' : 'opacity-60']"
                />
              </button>
              <template v-else>
                {{ column.label }}
              </template>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="displayRows.length === 0 && searchQuery.trim().length > 0">
            <td
              :colspan="columns.length"
              class="border-b border-border px-3 py-6 text-center text-ink-muted"
            >
              {{ resolvedEmptySearchMessage }}
            </td>
          </tr>
          <tr
            v-for="row in displayRows"
            :key="String(row[rowKey])"
            :data-selected="isSelectedRow(row) ? 'true' : undefined"
            :aria-current="isSelectedRow(row) ? 'true' : undefined"
            :class="[
              'transition-colors duration-150 hover:bg-surface-subtle',
              isSelectedRow(row) ? 'bg-surface-subtle outline-2 -outline-offset-2 outline-focus' : 'even:bg-surface-subtle/50',
            ]"
          >
            <component
              :is="column.rowHeader ? 'th' : 'td'"
              v-for="column in columns"
              :key="column.key"
              :scope="column.rowHeader ? 'row' : undefined"
              :class="tableCellClass(column)"
            >
              <slot
                :name="`cell-${column.key}`"
                :row="row"
                :value="row[column.key]"
              >
                {{ row[column.key] }}
              </slot>
            </component>
          </tr>
        </tbody>
      </table>
    </div>

    <UiDataTablePagination
      v-if="showPagination"
      :page="pageSlice.page"
      :total-pages="pageSlice.totalPages"
      :page-size="pageSize"
      :page-size-options="pageSizeOptions"
      :showing-text="showingText"
      :page-status-text="pageStatusText"
      :labels="text"
      @update:page-size="setPageSize"
      @update:page="goToPage"
    />
  </div>
</template>
