/**
 * Pure filtering, sorting, pagination and row-location helpers for
 * `UiDataTable.vue`, kept free of Vue reactivity and DOM dependencies.
 */
import type { Locale } from '../i18n/messages'
import { numberLocales } from '../i18n/numeric-format'

export type SortDirection = 'ascending' | 'descending'

export interface SortState {
  key: string
  direction: SortDirection
}

export interface UiDataTableColumn<Row extends Record<string, unknown> = Record<string, unknown>> {
  key: string
  label: string
  /** Right-aligns the column and uses tabular numerals. */
  numeric?: boolean
  /** Renders the column as `<th scope="row">`; normally the first one. */
  rowHeader?: boolean
  /** Enables interactive sorting via a header button and `aria-sort`. */
  sortable?: boolean
  /** Extracts the comparable value for sorting when it differs from `row[key]`. */
  sortValue?: (row: Row) => unknown
  /** Extracts searchable text for this column when it differs from `row[key]`. */
  searchValue?: (row: Row) => string
  /** Set to `false` to exclude the column from text filtering. */
  searchable?: boolean
}

export interface PageSlice<Row> {
  items: Row[]
  page: number
  pageSize: number
  totalRows: number
  totalPages: number
  start: number
  end: number
}

export const DEFAULT_PAGE_SIZE_OPTIONS = [10, 25, 50] as const

const isoInstantPattern = /^\d{4}-\d{2}-\d{2}T/
// NFD combining marks strip accents without removing punctuation like middle dot (`·`).
const combiningMarksPattern = /[\u0300-\u036f]/g

/** Trims, lowercases and strips diacritics for accent-insensitive matching. */
export function normalizeSearchText(value: unknown): string {
  if (value === null || value === undefined) return ''
  const text = typeof value === 'string' ? value : String(value)
  return text.normalize('NFD').replace(combiningMarksPattern, '').trim().toLowerCase()
}

function rowSearchCorpus<Row extends Record<string, unknown>>(
  row: Row,
  columns: readonly UiDataTableColumn<Row>[],
  rowSearchText?: (row: Row) => string,
): string {
  const parts: string[] = []
  for (const column of columns) {
    if (column.searchable === false) continue
    const raw = column.searchValue ? column.searchValue(row) : row[column.key]
    const normalized = normalizeSearchText(raw)
    if (normalized) parts.push(normalized)
  }
  if (rowSearchText) {
    const extra = normalizeSearchText(rowSearchText(row))
    if (extra) parts.push(extra)
  }
  return parts.join(' ')
}

/** Keeps rows where every whitespace-separated query token appears in searchable text. */
export function filterRows<Row extends Record<string, unknown>>(
  rows: readonly Row[],
  columns: readonly UiDataTableColumn<Row>[],
  query: string,
  rowSearchText?: (row: Row) => string,
): Row[] {
  const normalizedQuery = normalizeSearchText(query)
  if (!normalizedQuery) return [...rows]

  const tokens = normalizedQuery.split(/\s+/).filter(Boolean)
  return rows.filter((row) => {
    const haystack = rowSearchCorpus(row, columns, rowSearchText)
    return tokens.every(token => haystack.includes(token))
  })
}

function isMissingSortValue(value: unknown): boolean {
  if (value === null || value === undefined || value === '') return true
  if (typeof value === 'number') return Number.isNaN(value)
  if (value instanceof Date) return Number.isNaN(value.getTime())
  return false
}

function comparePresentValues(a: unknown, b: unknown, collator: Intl.Collator): number {
  if (typeof a === 'number' && typeof b === 'number') return a - b
  if (a instanceof Date && b instanceof Date) return a.getTime() - b.getTime()
  if (typeof a === 'string' && typeof b === 'string') {
    if (isoInstantPattern.test(a) && isoInstantPattern.test(b)) {
      const timeA = Date.parse(a)
      const timeB = Date.parse(b)
      if (!Number.isNaN(timeA) && !Number.isNaN(timeB)) return timeA - timeB
    }
    return collator.compare(a, b)
  }
  return collator.compare(String(a), String(b))
}

/** Sorts rows stably by column, keeping missing values at the end in both directions. */
export function sortRows<Row extends Record<string, unknown>>(
  rows: readonly Row[],
  column: UiDataTableColumn<Row>,
  direction: SortDirection,
  locale: Locale,
): Row[] {
  const collator = new Intl.Collator(numberLocales[locale], { numeric: true, sensitivity: 'base' })
  const factor = direction === 'ascending' ? 1 : -1

  return rows
    .map((row, index) => ({
      row,
      index,
      value: column.sortValue ? column.sortValue(row) : row[column.key],
    }))
    .sort((left, right) => {
      const leftMissing = isMissingSortValue(left.value)
      const rightMissing = isMissingSortValue(right.value)
      if (leftMissing && rightMissing) return left.index - right.index
      if (leftMissing) return 1
      if (rightMissing) return -1

      const delta = comparePresentValues(left.value, right.value, collator)
      return delta !== 0 ? delta * factor : left.index - right.index
    })
    .map(entry => entry.row)
}

/** Advances column sorting through `none` → `ascending` → `descending` → `none`. */
export function nextSortState(current: SortState | null, key: string): SortState | null {
  if (!current || current.key !== key) return { key, direction: 'ascending' }
  if (current.direction === 'ascending') return { key, direction: 'descending' }
  return null
}

/** Slices a row list into a clamped 1-based page with display bounds. */
export function paginateRows<Row>(
  rows: readonly Row[],
  requestedPage: number,
  requestedPageSize: number,
): PageSlice<Row> {
  const pageSize = Math.max(1, Math.floor(requestedPageSize))
  const totalRows = rows.length
  const totalPages = Math.max(1, Math.ceil(totalRows / pageSize))
  const page = Math.min(Math.max(1, Math.floor(requestedPage)), totalPages)

  if (totalRows === 0) {
    return { items: [], page: 1, pageSize, totalRows: 0, totalPages: 1, start: 0, end: 0 }
  }

  const offset = (page - 1) * pageSize
  const items = rows.slice(offset, offset + pageSize)
  return {
    items,
    page,
    pageSize,
    totalRows,
    totalPages,
    start: offset + 1,
    end: offset + items.length,
  }
}

/** Returns the 1-based page containing `targetKey`, or `null` if absent. */
export function findRowPage<Row extends Record<string, unknown>>(
  rows: readonly Row[],
  rowKey: keyof Row & string,
  targetKey: string,
  pageSize: number,
): number | null {
  const index = rows.findIndex(row => String(row[rowKey]) === targetKey)
  if (index === -1) return null
  return Math.floor(index / Math.max(1, Math.floor(pageSize))) + 1
}

/** Returns CSS alignment and typography classes for a table body cell. */
export function tableCellClass<Row extends Record<string, unknown>>(column: UiDataTableColumn<Row>): string[] {
  return [
    'border-b border-border px-3 py-2.5 align-middle',
    column.numeric ? 'tabular-nums text-end' : 'text-start',
    column.rowHeader ? 'whitespace-nowrap font-semibold text-ink' : '',
  ]
}

/** Formats the active page range summary for the table status region. */
export function formatShowingText(
  slice: PageSlice<unknown>,
  labels: { showing: string, showingEmpty: string },
): string {
  if (slice.totalRows === 0) return labels.showingEmpty
  return labels.showing
    .replace('{start}', String(slice.start))
    .replace('{end}', String(slice.end))
    .replace('{total}', String(slice.totalRows))
}

/** Formats the current page indicator label. */
export function formatPageStatus(slice: PageSlice<unknown>, template: string): string {
  return template
    .replace('{page}', String(slice.page))
    .replace('{totalPages}', String(slice.totalPages))
}

/** Hides pagination controls when disabled or when all rows fit the smallest page option. */
export function shouldShowPagination(
  paginated: boolean,
  totalUnfilteredRows: number,
  pageSizeOptions: readonly number[] = DEFAULT_PAGE_SIZE_OPTIONS,
): boolean {
  if (!paginated) return false
  const minOption = pageSizeOptions.length > 0 ? Math.min(...pageSizeOptions) : DEFAULT_PAGE_SIZE_OPTIONS[0]
  return totalUnfilteredRows > minOption
}
