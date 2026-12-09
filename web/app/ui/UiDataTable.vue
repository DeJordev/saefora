<script setup lang="ts" generic="Row extends Record<string, unknown>">
/**
 * Data table whose horizontal (and optional vertical) scroll stays inside a
 * keyboard-focusable region named after the caption, so the page never
 * overflows at 320 px or 200 % zoom. Numeric columns align with tabular
 * numerals; a `cell-<key>` scoped slot can replace any cell's text, for
 * example with a quality badge.
 */
import { useId } from 'vue'

export interface UiDataTableColumn {
  key: string
  label: string
  /** Right-aligns the column and uses tabular numerals. */
  numeric?: boolean
  /** Renders the column as `<th scope="row">`; normally the first one. */
  rowHeader?: boolean
}

const props = withDefaults(defineProps<{
  caption: string
  columns: readonly UiDataTableColumn[]
  rows: readonly Row[]
  rowKey: keyof Row & string
  stickyHeader?: boolean
  hideCaption?: boolean
}>(), {
  stickyHeader: false,
  hideCaption: false,
})

defineSlots<Record<`cell-${string}`, (scope: { row: Row, value: unknown }) => unknown>>()

const captionId = useId()

function cellClass(column: UiDataTableColumn): string[] {
  return [
    'border-b border-border px-3 py-2.5 align-top',
    column.numeric ? 'tabular-nums text-end' : 'text-start',
    column.rowHeader ? 'whitespace-nowrap font-semibold text-ink' : '',
  ]
}
</script>

<template>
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
            :class="[
              'border-b-2 border-border-strong bg-surface-subtle px-3 py-2.5 align-bottom text-xs font-semibold tracking-wide text-ink-muted uppercase',
              column.numeric ? 'text-end' : 'text-start',
              stickyHeader ? 'sticky top-0 z-10' : '',
            ]"
          >
            {{ column.label }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="row in rows"
          :key="String(row[rowKey])"
          class="transition-colors duration-150 even:bg-surface-subtle/50 hover:bg-surface-subtle"
        >
          <component
            :is="column.rowHeader ? 'th' : 'td'"
            v-for="column in columns"
            :key="column.key"
            :scope="column.rowHeader ? 'row' : undefined"
            :class="cellClass(column)"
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
</template>
