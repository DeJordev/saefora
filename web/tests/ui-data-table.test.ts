import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import UiDataTable, { type UiDataTableColumn } from '../app/ui/UiDataTable.vue'

const columns: readonly UiDataTableColumn[] = [
  { key: 'hour', label: 'Hora', rowHeader: true },
  { key: 'temperature', label: 'Temperatura', numeric: true },
  { key: 'quality', label: 'Calidade' },
]

const rows = [
  { id: 'a', hour: '01:00', temperature: '12,5 °C', quality: 'Orixinal' },
  { id: 'b', hour: '02:00', temperature: '11,9 °C', quality: 'Interpolada' },
]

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
    const cells = firstRow.findAll('td')
    expect(cells.map(cell => cell.text())).toEqual(['12,5 °C', 'Orixinal'])
    expect(cells[0]!.classes()).toEqual(expect.arrayContaining(['tabular-nums', 'text-end']))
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
