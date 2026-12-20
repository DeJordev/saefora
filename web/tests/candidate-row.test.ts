import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import CandidateMasterDetail from '../app/hikingevaluation/CandidateMasterDetail.vue'
import { candidateRow, compactTime, dayZone, reconcileSelection } from '../app/hikingevaluation/candidate-row'
import type { CandidateWindow } from '../generated/types.gen'

function window(start: string, end: string, category: CandidateWindow['category']): CandidateWindow {
  return { start, end, category, indicators: [], snowReadings: [], snowAbsences: [], warnings: [] }
}

const rows = (categories: CandidateWindow['category'][]) => categories.map((category, index) => (
  candidateRow(window(`2026-10-04T0${index}:00:00Z`, `2026-10-04T0${index + 1}:00:00Z`, category), 'gl', `k${index}`)
))

describe('candidateRow', () => {
  it('keeps compact wall times apart from the dated label of the detail panel', () => {
    const row = candidateRow(window('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z', 'mixed'), 'gl', 'a')

    expect(row.start.time).toBe('10:00')
    expect(row.end.time).toBe('14:00')
    expect(row.endsOnLaterDate).toBe(false)
    expect(row.label).toBe('domingo, 4/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00)')
  })

  it('names the later end date only in the dated label of a window crossing midnight', () => {
    const row = candidateRow(window('2026-10-04T20:00:00Z', '2026-10-05T00:00:00Z', 'favorable'), 'es', 'b')

    expect(row.endsOnLaterDate).toBe(true)
    expect(row.label).toBe('domingo, 4/10/2026, 22:00 (UTC+02:00) – lunes, 5/10/2026, 02:00 (UTC+02:00)')
  })
})

describe('dayZone', () => {
  it('names the UTC offset once, and both offsets on the autumn change day', () => {
    expect(dayZone(rows(['favorable', 'mixed']))).toBe('UTC+02:00')
    const autumn = candidateRow(window('2026-10-25T00:00:00Z', '2026-10-25T03:00:00Z', 'mixed'), 'gl', 'c')
    expect(dayZone([autumn])).toBe('UTC+02:00 / UTC+01:00')
    expect(dayZone([])).toBe('')
  })
})

describe('compactTime', () => {
  it('omits the offset on a single-offset day and keeps it when two equal wall times differ by offset', () => {
    const shown = rows(['favorable'])
    expect(compactTime(shown[0]!.start, shown)).toBe('02:00')
    const autumn = ['2026-10-25T00:00:00Z', '2026-10-25T01:00:00Z']
      .map((start, index) => candidateRow(window(start, '2026-10-25T05:00:00Z', 'mixed'), 'gl', `a${index}`))
    expect(autumn.map((row) => compactTime(row.start, autumn))).toEqual(['02:00 (UTC+02:00)', '02:00 (UTC+01:00)'])
  })
})

describe('reconcileSelection', () => {
  it('selects the first favourable window, otherwise the first window of the day', () => {
    expect(reconcileSelection(rows(['mixed', 'favorable', 'favorable']), undefined)).toBe('k1')
    expect(reconcileSelection(rows(['incomplete', 'unfavorable']), undefined)).toBe('k0')
    expect(reconcileSelection([], 'k0')).toBeUndefined()
  })

  it('keeps a selection that is still shown and replaces one that is not', () => {
    expect(reconcileSelection(rows(['mixed', 'favorable', 'mixed']), 'k2')).toBe('k2')
    expect(reconcileSelection(rows(['mixed', 'favorable']), 'gone')).toBe('k1')
  })
})

describe('CandidateMasterDetail print visibility', () => {
  it('marks each candidate row button with data-candidate-row and spares it from the print button hide rule', () => {
    const wrapper = mount(CandidateMasterDetail, {
      props: { locale: 'gl', rows: rows(['favorable', 'mixed']) },
    })
    const buttons = wrapper.findAll('ol.candidate-windows > li > button')
    const printSource = readFileSync(resolve('app/styles/print.css'), 'utf8')

    expect(buttons).toHaveLength(2)
    expect(buttons.every((button) => button.attributes('data-candidate-row') !== undefined)).toBe(true)
    expect(printSource).toMatch(/\bmain button:not\(\[data-candidate-row\]\)/)
    expect(printSource).not.toMatch(/\bmain button\s*[,{]/)
  })
})

function darkRow(key: string, startHourUtc: number, daylight: 'unfavorable' | 'favorable') {
  const start = new Date(Date.parse('2026-12-04T00:00:00Z') + startHourUtc * 3_600_000).toISOString().replace('.000Z', 'Z')
  const end = new Date(Date.parse('2026-12-04T00:00:00Z') + (startHourUtc + 2) * 3_600_000).toISOString().replace('.000Z', 'Z')
  return candidateRow({
    start,
    end,
    category: daylight === 'unfavorable' ? 'unfavorable' : 'favorable',
    indicators: [
      { indicator: 'precipitation', category: 'favorable', absences: [] },
      { indicator: 'wind', category: 'favorable', absences: [] },
      { indicator: 'temperature', category: 'favorable', absences: [] },
      { indicator: 'daylight', category: daylight, absences: [] },
    ],
    snowReadings: [],
    snowAbsences: [],
    warnings: [],
  }, 'gl', key)
}

describe('CandidateMasterDetail night groups', () => {
  it('collapses contiguous dark rows by default in both list and timeline and toggles from either', async () => {
    const wrapper = mount(CandidateMasterDetail, {
      props: {
        locale: 'gl',
        rows: [
          darkRow('n1', 0, 'unfavorable'),
          darkRow('n2', 1, 'unfavorable'),
          darkRow('n3', 2, 'unfavorable'),
          darkRow('d1', 9, 'favorable'),
        ],
      },
    })

    expect(wrapper.findAll('[data-candidate-row]')).toHaveLength(1)
    expect(wrapper.findAll('[data-timeline-bar]')).toHaveLength(1)
    expect(wrapper.findAll('[data-timeline-group]')).toHaveLength(1)
    expect(wrapper.get('[data-night-group-toggle]').attributes('aria-expanded')).toBe('false')
    expect(wrapper.get('[data-night-group-toggle]').text()).toContain('3 tramos sen luz')

    await wrapper.get('[data-night-group-toggle]').trigger('click')
    expect(wrapper.get('[data-night-group-toggle]').attributes('aria-expanded')).toBe('true')
    expect(wrapper.findAll('[data-candidate-row]')).toHaveLength(4)
    expect(wrapper.findAll('[data-timeline-bar]')).toHaveLength(4)
    expect(wrapper.findAll('[data-timeline-group]')).toHaveLength(0)

    await wrapper.get('[data-night-group-toggle]').trigger('click')
    expect(wrapper.findAll('[data-candidate-row]')).toHaveLength(1)
    expect(wrapper.findAll('[data-timeline-group]')).toHaveLength(1)

    await wrapper.get('[data-timeline-group]').trigger('click')
    expect(wrapper.findAll('[data-candidate-row]')).toHaveLength(4)
  })

  it('auto-expands the group when every row in the day is dark', () => {
    const wrapper = mount(CandidateMasterDetail, {
      props: {
        locale: 'gl',
        rows: [
          darkRow('n1', 0, 'unfavorable'),
          darkRow('n2', 1, 'unfavorable'),
        ],
      },
    })

    expect(wrapper.get('[data-night-group-toggle]').attributes('aria-expanded')).toBe('true')
    expect(wrapper.findAll('[data-candidate-row]')).toHaveLength(2)
    expect(wrapper.findAll('[data-timeline-bar]')).toHaveLength(2)
  })
})
