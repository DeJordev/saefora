import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import {
  DEFAULT_PAGE_SIZE_OPTIONS,
  filterRows,
  findRowPage,
  nextSortState,
  normalizeSearchText,
  paginateRows,
  shouldShowPagination,
  sortRows,
  type UiDataTableColumn,
} from '../app/ui/data-table'
import UiDataTable from '../app/ui/UiDataTable.vue'

interface SampleRouteRow extends Record<string, unknown> {
  id: string
  name: string
  distanceKm: number | null
  recordedAt: Date | null
  instant: string | undefined
  code: string
}

const columns: readonly UiDataTableColumn[] = [
  { key: 'hour', label: 'Hora', rowHeader: true },
  { key: 'temperature', label: 'Temperatura', numeric: true },
  { key: 'quality', label: 'Calidade' },
]

const rows = [
  { id: 'a', hour: '01:00', temperature: '12,5 °C', quality: 'Orixinal' },
  { id: 'b', hour: '02:00', temperature: '11,9 °C', quality: 'Interpolada' },
]

const routeColumns: readonly UiDataTableColumn<SampleRouteRow>[] = [
  { key: 'name', label: 'Nome', rowHeader: true, sortable: true },
  {
    key: 'distanceKm',
    label: 'Distancia',
    numeric: true,
    sortable: true,
    sortValue: row => row.distanceKm,
  },
  {
    key: 'recordedAt',
    label: 'Data',
    sortable: true,
    searchable: false,
    sortValue: row => row.recordedAt,
  },
  {
    key: 'instant',
    label: 'Instante',
    sortable: true,
    sortValue: row => row.instant,
  },
  {
    key: 'code',
    label: 'Código',
    searchable: false,
    searchValue: row => row.code,
  },
]

function buildRoutes(count: number): SampleRouteRow[] {
  return Array.from({ length: count }, (_, index) => {
    const number = index + 1
    const padded = String(number).padStart(2, '0')
    return {
      id: `route-${padded}`,
      name: `Ruta ${padded}`,
      distanceKm: count - index,
      recordedAt: new Date(Date.UTC(2026, 4, number)),
      instant: `2026-05-${padded}T08:00:00Z`,
      code: `PR-G ${padded}`,
    }
  })
}

function mountTable(props: Record<string, unknown> = {}, slots: Record<string, string> = {}) {
  return mount(UiDataTable, {
    props: { caption: 'Lecturas horarias', columns, rows, rowKey: 'id', ...props },
    slots,
  })
}

describe('UiDataTable', () => {
  it('names a keyboard-focusable scroll region after its caption', () => {
    const table = mountTable()
    const region = table.get('[role="region"]')
    const caption = table.get('caption')

    expect(region.attributes('tabindex')).toBe('0')
    expect(region.attributes('aria-labelledby')).toBe(caption.attributes('id'))
    expect(region.classes()).toContain('overflow-x-auto')
    expect(caption.text()).toBe('Lecturas horarias')
  })

  it('renders column headers, row headers and tabular numeric cells', () => {
    const table = mountTable()
    const headers = table.findAll('thead th')

    expect(headers.map(header => header.text())).toEqual(['Hora', 'Temperatura', 'Calidade'])
    expect(headers.every(header => header.attributes('scope') === 'col')).toBe(true)

    const firstRow = table.findAll('tbody tr')[0]!
    expect(firstRow.get('th').attributes('scope')).toBe('row')
    expect(firstRow.get('th').text()).toBe('01:00')
    expect(firstRow.get('th').classes()).toContain('align-middle')
    const cells = firstRow.findAll('td')
    expect(cells.map(cell => cell.text())).toEqual(['12,5 °C', 'Orixinal'])
    expect(cells[0]!.classes()).toEqual(expect.arrayContaining(['align-middle', 'tabular-nums', 'text-end']))
    expect(cells[1]!.classes()).toContain('align-middle')
    expect(cells[1]!.classes()).not.toContain('tabular-nums')
  })

  it('lets a named cell slot replace a value with richer markup', () => {
    const table = mountTable({}, {
      'cell-quality': '<template #cell-quality="{ value, row }"><strong :data-row="row.id">{{ value }}</strong></template>',
    })
    const badge = table.findAll('tbody tr')[1]!.get('strong')

    expect(badge.text()).toBe('Interpolada')
    expect(badge.attributes('data-row')).toBe('b')
  })

  it('pins the header only when a sticky header is requested', () => {
    expect(mountTable().get('thead th').classes()).not.toContain('sticky')

    const sticky = mountTable({ stickyHeader: true })
    expect(sticky.get('thead th').classes()).toContain('sticky')
    expect(sticky.get('[role="region"]').classes()).toContain('overflow-y-auto')
  })

  it('keeps the caption visible for screen readers only when asked to hide it', () => {
    expect(mountTable({ hideCaption: true }).get('caption').classes()).toContain('visually-hidden')
    expect(mountTable().get('caption').classes()).not.toContain('visually-hidden')
  })
})

describe('data-table helpers', () => {
  it('normalizes search text by trimming, lowercasing and removing diacritics', () => {
    expect(normalizeSearchText('  A Coruña · Fragas  ')).toBe('a coruna · fragas')
    expect(normalizeSearchText(null)).toBe('')
    expect(normalizeSearchText(42)).toBe('42')
  })

  it('filters rows across multiple tokens ignoring non-searchable columns and supporting rowSearchText', () => {
    const sample: SampleRouteRow[] = [
      { id: '1', name: 'Costa da Coruña', distanceKm: 12, recordedAt: null, instant: undefined, code: 'SECRET-1' },
      { id: '2', name: 'Serra do Courel', distanceKm: 8, recordedAt: null, instant: undefined, code: 'SECRET-2' },
    ]
    const withSearchValue: readonly UiDataTableColumn<SampleRouteRow>[] = [
      { key: 'name', label: 'Nome', searchValue: row => `${row.name} Galicia` },
      { key: 'code', label: 'Código', searchable: false },
    ]

    expect(filterRows(sample, withSearchValue, 'coruna galicia').map(row => row.id)).toEqual(['1'])
    expect(filterRows(sample, withSearchValue, 'secret-1')).toEqual([])
    expect(filterRows(sample, withSearchValue, 'courel lugo', row => (row.id === '2' ? 'Lugo' : '')).map(row => row.id)).toEqual(['2'])
  })

  it('sorts numbers, dates, ISO instants and localized text with missing values always last', () => {
    const sample: SampleRouteRow[] = [
      { id: 'missing-null', name: 'Ávila', distanceKm: null, recordedAt: null, instant: undefined, code: 'A' },
      { id: 'ten', name: 'Coruña', distanceKm: 10, recordedAt: new Date('2026-03-10T00:00:00Z'), instant: '2026-03-10T08:00:00Z', code: 'B' },
      { id: 'missing-nan', name: 'Betanzos', distanceKm: Number.NaN, recordedAt: new Date('invalid'), instant: '', code: 'C' },
      { id: 'two', name: 'Arteixo', distanceKm: 2, recordedAt: new Date('2026-02-01T00:00:00Z'), instant: '2026-02-01T08:00:00Z', code: 'D' },
    ]

    expect(sortRows(sample, routeColumns[1]!, 'ascending', 'gl').map(row => row.id)).toEqual(['two', 'ten', 'missing-null', 'missing-nan'])
    expect(sortRows(sample, routeColumns[1]!, 'descending', 'gl').map(row => row.id)).toEqual(['ten', 'two', 'missing-null', 'missing-nan'])

    expect(sortRows(sample, routeColumns[2]!, 'ascending', 'gl').map(row => row.id)).toEqual(['two', 'ten', 'missing-null', 'missing-nan'])
    expect(sortRows(sample, routeColumns[2]!, 'descending', 'gl').map(row => row.id)).toEqual(['ten', 'two', 'missing-null', 'missing-nan'])

    expect(sortRows(sample, routeColumns[3]!, 'ascending', 'gl').map(row => row.id)).toEqual(['two', 'ten', 'missing-null', 'missing-nan'])
    expect(sortRows(sample, routeColumns[3]!, 'descending', 'gl').map(row => row.id)).toEqual(['ten', 'two', 'missing-null', 'missing-nan'])

    expect(sortRows(sample, routeColumns[0]!, 'ascending', 'gl').map(row => row.id)).toEqual(['two', 'missing-null', 'missing-nan', 'ten'])
    expect(sortRows(sample, routeColumns[0]!, 'descending', 'gl').map(row => row.id)).toEqual(['ten', 'missing-nan', 'missing-null', 'two'])
  })

  it('cycles sort state none -> ascending -> descending -> none', () => {
    expect(nextSortState(null, 'name')).toEqual({ key: 'name', direction: 'ascending' })
    expect(nextSortState({ key: 'name', direction: 'ascending' }, 'name')).toEqual({ key: 'name', direction: 'descending' })
    expect(nextSortState({ key: 'name', direction: 'descending' }, 'name')).toBeNull()
    expect(nextSortState({ key: 'name', direction: 'descending' }, 'distance')).toEqual({ key: 'distance', direction: 'ascending' })
  })

  it('paginates rows, finds a row page and decides when pagination is visible', () => {
    const sample = buildRoutes(12)

    expect(DEFAULT_PAGE_SIZE_OPTIONS).toEqual([10, 25, 50])
    expect(paginateRows(sample, 2, 10)).toMatchObject({
      page: 2,
      pageSize: 10,
      totalRows: 12,
      totalPages: 2,
      start: 11,
      end: 12,
    })
    expect(paginateRows(sample, 2, 10).items.map(row => row.id)).toEqual(['route-11', 'route-12'])
    expect(paginateRows([], 1, 10)).toMatchObject({ page: 1, totalRows: 0, totalPages: 1, start: 0, end: 0, items: [] })
    expect(findRowPage(sample, 'id', 'route-11', 10)).toBe(2)
    expect(findRowPage(sample, 'id', 'missing', 10)).toBeNull()
    expect(shouldShowPagination(false, 20, DEFAULT_PAGE_SIZE_OPTIONS)).toBe(false)
    expect(shouldShowPagination(true, 4, DEFAULT_PAGE_SIZE_OPTIONS)).toBe(false)
    expect(shouldShowPagination(true, 10, DEFAULT_PAGE_SIZE_OPTIONS)).toBe(false)
    expect(shouldShowPagination(true, 11, DEFAULT_PAGE_SIZE_OPTIONS)).toBe(true)
  })
})

describe('UiDataTable interactive controls', () => {
  it('hides search and pagination by default and avoids space-y utility classes', () => {
    const wrapper = mountTable()

    expect(wrapper.find('input[type="search"]').exists()).toBe(false)
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.html()).not.toContain('space-y-')
  })

  it('filters rows in real time, clears search and displays empty state when nothing matches', async () => {
    const sample: SampleRouteRow[] = [
      { id: '1', name: 'Fragas do Eume', distanceKm: 12, recordedAt: null, instant: undefined, code: 'PR-G 1' },
      { id: '2', name: 'Costa da Coruña', distanceKm: 9, recordedAt: null, instant: undefined, code: 'PR-G 2' },
    ]
    const wrapper = mount(UiDataTable, {
      props: {
        caption: 'Rutas',
        columns: routeColumns,
        rows: sample,
        rowKey: 'id',
        searchable: true,
      },
    })

    const search = wrapper.get('input[type="search"]')
    expect(wrapper.findAll('button').some(button => button.text() === 'Limpar busca')).toBe(false)

    await search.setValue('coruna')
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)
    expect(wrapper.get('tbody th').text()).toBe('Costa da Coruña')

    const clear = wrapper.findAll('button').find(button => button.text() === 'Limpar busca')!
    expect(clear.exists()).toBe(true)
    await clear.trigger('click')
    expect(wrapper.findAll('tbody tr')).toHaveLength(2)

    await search.setValue('non-existent')
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)
    expect(wrapper.get('tbody td').text()).toBe('Ningunha fila coincide coa busca.')
  })

  it('cycles sortable columns via accessible buttons with aria-sort and 44px height', async () => {
    const sample: SampleRouteRow[] = [
      { id: 'r1', name: 'B', distanceKm: 12, recordedAt: null, instant: undefined, code: '1' },
      { id: 'r2', name: 'A', distanceKm: 3, recordedAt: null, instant: undefined, code: '2' },
      { id: 'r3', name: 'C', distanceKm: null, recordedAt: null, instant: undefined, code: '3' },
    ]
    const wrapper = mount(UiDataTable, {
      props: {
        caption: 'Rutas',
        columns: routeColumns,
        rows: sample,
        rowKey: 'id',
      },
    })

    const headers = wrapper.findAll('thead th')
    const distanceHeader = headers[1]!
    const codeHeader = headers[4]!

    expect(codeHeader.attributes('aria-sort')).toBeUndefined()
    expect(codeHeader.find('button').exists()).toBe(false)

    const sortButton = distanceHeader.get('button')
    expect(sortButton.classes()).toContain('min-h-11')
    expect(distanceHeader.attributes('aria-sort')).toBe('none')

    await sortButton.trigger('click')
    expect(distanceHeader.attributes('aria-sort')).toBe('ascending')
    expect(wrapper.findAll('tbody th').map(cell => cell.text())).toEqual(['A', 'B', 'C'])

    await sortButton.trigger('click')
    expect(distanceHeader.attributes('aria-sort')).toBe('descending')
    expect(wrapper.findAll('tbody th').map(cell => cell.text())).toEqual(['B', 'A', 'C'])

    await sortButton.trigger('click')
    expect(distanceHeader.attributes('aria-sort')).toBe('none')
    expect(wrapper.findAll('tbody th').map(cell => cell.text())).toEqual(['B', 'A', 'C'])
  })

  it('hides pagination for small tables and paginates larger ones resetting to page 1 on changes', async () => {
    const small = mount(UiDataTable, {
      props: { caption: 'Cobertura', columns: routeColumns, rows: buildRoutes(4), rowKey: 'id', paginated: true },
    })
    expect(small.find('select').exists()).toBe(false)

    const wrapper = mount(UiDataTable, {
      props: {
        caption: 'Rutas',
        columns: routeColumns,
        rows: buildRoutes(26),
        rowKey: 'id',
        searchable: true,
        paginated: true,
      },
    })

    const status = wrapper.get('[role="status"]')
    expect(status.classes()).toContain('tabular-nums')
    expect(status.text()).toBe('Mostrando 1–10 de 26')

    const sizeSelect = wrapper.get('select')
    expect(sizeSelect.classes()).toContain('min-h-11')
    expect(sizeSelect.findAll('option').map(option => option.attributes('value'))).toEqual(['10', '25', '50'])

    const prevButton = wrapper.get('button[aria-label="Páxina anterior"]')
    const nextButton = wrapper.get('button[aria-label="Páxina seguinte"]')
    expect(prevButton.classes()).toEqual(expect.arrayContaining(['min-h-11', 'min-w-11']))
    expect(nextButton.classes()).toEqual(expect.arrayContaining(['min-h-11', 'min-w-11']))
    expect(prevButton.attributes('disabled')).toBeDefined()

    await nextButton.trigger('click')
    expect(status.text()).toBe('Mostrando 11–20 de 26')
    expect(prevButton.attributes('disabled')).toBeUndefined()

    await sizeSelect.setValue('25')
    expect(status.text()).toBe('Mostrando 1–25 de 26')

    await nextButton.trigger('click')
    expect(status.text()).toBe('Mostrando 26–26 de 26')
    expect(nextButton.attributes('disabled')).toBeDefined()

    await wrapper.get('thead th button').trigger('click')
    expect(status.text()).toBe('Mostrando 1–25 de 26')

    await nextButton.trigger('click')
    expect(status.text()).toBe('Mostrando 26–26 de 26')
    await wrapper.get('input[type="search"]').setValue('Ruta 01')
    expect(status.text()).toBe('Mostrando 1–1 de 1')
  })

  it('reveals a row page and clears an active hiding filter via selectedRowKey and revealRow', async () => {
    const wrapper = mount(UiDataTable, {
      props: {
        caption: 'Rutas',
        columns: routeColumns,
        rows: buildRoutes(22),
        rowKey: 'id',
        searchable: true,
        paginated: true,
        selectedRowKey: null as string | null,
      },
    })

    await wrapper.get('input[type="search"]').setValue('Ruta 01')
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)

    await wrapper.setProps({ selectedRowKey: 'route-15' })
    expect((wrapper.get('input[type="search"]').element as HTMLInputElement).value).toBe('')
    expect(wrapper.get('[role="status"]').text()).toBe('Mostrando 11–20 de 22')
    const selected = wrapper.get('tbody tr[data-selected="true"]')
    expect(selected.attributes('aria-current')).toBe('true')
    expect(selected.get('th').text()).toBe('Ruta 15')

    await wrapper.get('input[type="search"]').setValue('Ruta 03')
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)
    ;(wrapper.vm as { revealRow: (key: string) => boolean }).revealRow('route-22')
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[role="status"]').text()).toBe('Mostrando 21–22 de 22')
    expect((wrapper.get('input[type="search"]').element as HTMLInputElement).value).toBe('')
  })

  it('renders Spanish control labels when locale="es"', () => {
    const wrapper = mount(UiDataTable, {
      props: {
        caption: 'Rutas',
        columns: routeColumns,
        rows: buildRoutes(12),
        rowKey: 'id',
        locale: 'es',
        searchable: true,
        paginated: true,
      },
    })

    expect(wrapper.get('label').text()).toBe('Buscar en la tabla')
    expect(wrapper.get('input[type="search"]').attributes('placeholder')).toBe('Filtrar filas…')
    expect(wrapper.get('button[aria-label="Página anterior"]').exists()).toBe(true)
    expect(wrapper.get('button[aria-label="Página siguiente"]').exists()).toBe(true)
    expect(wrapper.get('[role="status"]').text()).toBe('Mostrando 1–10 de 12')
  })
})
