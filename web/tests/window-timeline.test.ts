import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'

import { candidateRow } from '../app/hikingevaluation/candidate-row'
import { buildTimelineLayout, type WindowTimelineItem } from '../app/ui/window-timeline'
import WindowTimeline from '../app/ui/WindowTimeline.vue'
import LocationCandidateDays from '../app/locationexperience/LocationCandidateDays.vue'
import RouteCandidateWindows from '../app/routeexperience/RouteCandidateWindows.vue'
import type { CandidateWindow } from '../generated/types.gen'

function makeItem(overrides: Partial<WindowTimelineItem> & Pick<WindowTimelineItem, 'key' | 'startInstant' | 'endInstant' | 'category'>): WindowTimelineItem {
  return {
    categoryLabel: {
      favorable: 'Favorable',
      mixed: 'Mixta',
      unfavorable: 'Desfavorable',
      incomplete: 'Valoración incompleta',
    }[overrides.category],
    ...overrides,
  }
}

describe('buildTimelineLayout', () => {
  it('returns undefined when there are no candidate windows', () => {
    expect(buildTimelineLayout([])).toBeUndefined()
  })

  it('positions overlapping windows proportionally in Europe/Madrid wall time', () => {
    const layout = buildTimelineLayout([
      makeItem({
        key: 'w1',
        startInstant: '2026-12-04T07:00:00Z',
        endInstant: '2026-12-04T12:00:00Z',
        category: 'favorable',
      }),
      makeItem({
        key: 'w2',
        startInstant: '2026-12-04T10:00:00Z',
        endInstant: '2026-12-04T15:00:00Z',
        category: 'mixed',
      }),
    ])

    expect(layout).toBeDefined()
    expect(layout?.startTime).toBe('08:00')
    expect(layout?.endTime).toBe('16:00')
    expect(layout?.bars).toHaveLength(2)

    const [first, second] = layout!.bars
    expect(first!.timeRange).toBe('08:00–13:00')
    expect(second!.timeRange).toBe('11:00–16:00')
    expect(first!.xPercent).toBeCloseTo(0, 1)
    expect(first!.widthPercent).toBeCloseTo(62.5, 1)
    expect(second!.xPercent).toBeCloseTo(37.5, 1)
    expect(second!.widthPercent).toBeCloseTo(62.5, 1)
    expect(layout?.ticks[0]?.label).toBe('08:00')
    expect(layout?.ticks.at(-1)?.label).toBe('16:00')
  })

  it('handles zero-span or short windows without collapsing width below a legible minimum', () => {
    const layout = buildTimelineLayout([
      makeItem({
        key: 'short',
        startInstant: '2026-10-25T00:00:00Z',
        endInstant: '2026-10-25T00:00:00Z',
        category: 'incomplete',
      }),
    ])

    expect(layout?.bars[0]?.widthPercent).toBeGreaterThanOrEqual(8)
  })
})

describe('WindowTimeline', () => {
  it('renders nothing when items are empty', () => {
    const wrapper = mount(WindowTimeline, {
      props: { locale: 'gl', items: [] },
    })
    expect(wrapper.find('[data-window-timeline]').exists()).toBe(false)
  })

  it('renders an SVG radiogroup with semantic shapes, category attributes, and no list or button elements', () => {
    const items: WindowTimelineItem[] = [
      makeItem({ key: '1', startInstant: '2026-12-04T07:00:00Z', endInstant: '2026-12-04T12:00:00Z', category: 'favorable' }),
      makeItem({ key: '2', startInstant: '2026-12-04T08:00:00Z', endInstant: '2026-12-04T13:00:00Z', category: 'mixed' }),
      makeItem({ key: '3', startInstant: '2026-12-04T10:00:00Z', endInstant: '2026-12-04T15:00:00Z', category: 'unfavorable' }),
      makeItem({ key: '4', startInstant: '2026-12-04T13:00:00Z', endInstant: '2026-12-04T18:00:00Z', category: 'incomplete' }),
    ]

    const wrapper = mount(WindowTimeline, {
      props: {
        locale: 'gl',
        durationLabel: '5 h',
        items,
      },
    })

    const figure = wrapper.get('figure[data-window-timeline]')
    expect(figure.find('ol').exists()).toBe(false)
    expect(figure.find('ul').exists()).toBe(false)
    expect(figure.find('li').exists()).toBe(false)
    expect(figure.find('button').exists()).toBe(false)

    expect(figure.get('figcaption').text()).toContain('Liña temporal de xanelas (08:00–19:00)')
    expect(figure.get('figcaption').text()).toContain('5 h por xanela')

    const svg = figure.get('svg[role="radiogroup"]')
    expect(svg.attributes('aria-label')).toContain('4 xanelas candidatas')

    const bars = svg.findAll('[data-timeline-bar]')
    expect(bars).toHaveLength(4)
    expect(bars.map((b) => b.attributes('data-category'))).toEqual([
      'favorable',
      'mixed',
      'unfavorable',
      'incomplete',
    ])
    expect(bars.map((b) => b.get('[data-shape]').attributes('data-shape'))).toEqual([
      'circle',
      'diamond',
      'crossed-square',
      'dashed-outline',
    ])
    expect(bars[0]!.text()).toContain('08:00–13:00')
    expect(bars[0]!.text()).toContain('Favorable')
    expect(bars.map((b) => [b.attributes('role'), b.attributes('aria-label')])[0]).toEqual(['radio', '08:00–13:00, Favorable'])
    expect(bars.map((b) => b.attributes('aria-checked'))).toEqual(['false', 'false', 'false', 'false'])
    expect(bars.map((b) => b.attributes('tabindex'))).toEqual(['0', '-1', '-1', '-1'])
  })

  it('localizes headings and summary labels in Spanish', () => {
    const wrapper = mount(WindowTimeline, {
      props: {
        locale: 'es',
        durationLabel: '4 h',
        items: [
          makeItem({ key: '1', startInstant: '2026-12-04T09:00:00Z', endInstant: '2026-12-04T13:00:00Z', category: 'favorable' }),
        ],
      },
    })

    expect(wrapper.get('figcaption').text()).toContain('Línea temporal de ventanas (10:00–14:00)')
    expect(wrapper.get('figcaption').text()).toContain('4 h por ventana')
    expect(wrapper.get('svg[role="radiogroup"]').attributes('aria-label')).toContain('Línea temporal de una ventana candidata')
  })

  it('places labels inside wide trailing bars or before narrow trailing bars without overflowing the SVG box', () => {
    const wrapper = mount(WindowTimeline, {
      props: {
        locale: 'gl',
        items: [
          makeItem({ key: '1', startInstant: '2026-10-21T06:00:00Z', endInstant: '2026-10-21T08:00:00Z', category: 'favorable' }),
          makeItem({ key: '2', startInstant: '2026-10-21T17:00:00Z', endInstant: '2026-10-21T19:00:00Z', category: 'incomplete' }),
        ],
      },
    })
    const svg = wrapper.get('svg[role="radiogroup"]')
    expect(svg.classes()).not.toContain('overflow-visible')
    const bars = svg.findAll('[data-timeline-bar]')
    expect(bars[0]!.get('text').attributes('text-anchor')).toBe('start')
    expect(bars[1]!.get('text').attributes('text-anchor')).toBe('end')
  })
})

describe('WindowTimeline selection', () => {
  const ITEMS = ['1', '2', '3'].map((key, index) => makeItem({
    key, startInstant: `2026-12-04T0${7 + index}:00:00Z`, endInstant: `2026-12-04T1${index}:00:00Z`, category: 'mixed',
  }))
  let timeline: ReturnType<typeof mount> | undefined

  afterEach(() => {
    timeline?.unmount()
    timeline = undefined
  })

  function mountSelected(selectedKey: string) {
    timeline = mount(WindowTimeline, { props: { locale: 'gl', items: ITEMS, selectedKey }, attachTo: document.body })
    return timeline
  }

  it('checks the selected bar, makes it the only tab stop and emits a clicked bar', async () => {
    const wrapper = mountSelected('2')
    const bars = wrapper.findAll('[data-timeline-bar]')

    expect(bars.map((b) => b.attributes('aria-checked'))).toEqual(['false', 'true', 'false'])
    expect(bars.map((b) => b.attributes('tabindex'))).toEqual(['-1', '0', '-1'])
    await bars[2]!.trigger('click')
    expect(wrapper.emitted('select')).toEqual([['3']])
  })

  it.each([
    ['ArrowRight', '3'], ['ArrowDown', '3'], ['ArrowLeft', '1'], ['ArrowUp', '1'], ['Home', '1'], ['End', '3'],
  ])('moves the selection with %s and focuses the newly selected bar', async (key, expected) => {
    const wrapper = mountSelected('2')

    await wrapper.get('svg').trigger('keydown', { key })
    await wrapper.setProps({ selectedKey: expected })

    expect(wrapper.emitted('select')).toEqual([[expected]])
    expect(document.activeElement?.getAttribute('aria-label')).toContain(wrapper.findAll('[data-timeline-bar]')[Number(expected) - 1]!.attributes('aria-label'))
  })

  it('wraps around at both ends and ignores other keys', async () => {
    const last = mountSelected('3')
    await last.get('svg').trigger('keydown', { key: 'ArrowRight' })
    await last.get('svg').trigger('keydown', { key: 'Enter' })
    expect(last.emitted('select')).toEqual([['1']])
    last.unmount()

    const first = mountSelected('1')
    await first.get('svg').trigger('keydown', { key: 'ArrowLeft' })
    expect(first.emitted('select')).toEqual([['3']])
  })

  it('renders collapsed night-group bars as expandable buttons outside radio navigation', async () => {
    const groupedItems: WindowTimelineItem[] = [
      makeItem({
        key: 'night-1-2',
        startInstant: '2026-12-04T00:00:00Z',
        endInstant: '2026-12-04T06:00:00Z',
        category: 'unfavorable',
        group: { id: 'night-1-2', count: 4, label: '4 tramos sen luz', actionLabel: 'Mostrar' },
      }),
      makeItem({
        key: 'day-1',
        startInstant: '2026-12-04T09:00:00Z',
        endInstant: '2026-12-04T13:00:00Z',
        category: 'favorable',
      }),
      makeItem({
        key: 'day-2',
        startInstant: '2026-12-04T11:00:00Z',
        endInstant: '2026-12-04T15:00:00Z',
        category: 'mixed',
      }),
    ]
    timeline = mount(WindowTimeline, {
      props: { locale: 'gl', items: groupedItems, selectedKey: 'day-1' },
      attachTo: document.body,
    })

    const groupBar = timeline.get('[data-timeline-group]')
    expect(groupBar.attributes('role')).toBe('button')
    expect(groupBar.attributes('aria-expanded')).toBe('false')
    expect(groupBar.attributes('tabindex')).toBe('0')
    expect(groupBar.text()).toContain('4 tramos sen luz')
    expect(timeline.get('svg').attributes('aria-label')).toContain('6 ')
    expect(timeline.findAll('[data-timeline-bar]')).toHaveLength(2)
    expect(timeline.find('button').exists()).toBe(false)

    await groupBar.trigger('click')
    await groupBar.trigger('keydown', { key: 'Enter' })
    await groupBar.trigger('keydown', { key: ' ' })
    expect(timeline.emitted('toggleGroup')).toEqual([['night-1-2'], ['night-1-2'], ['night-1-2']])

    await timeline.get('svg').trigger('keydown', { key: 'ArrowRight' })
    expect(timeline.emitted('select')).toEqual([['day-2']])
  })
})

describe('RouteCandidateWindows timeline integration', () => {
  it('mounts WindowTimeline before the candidate list when windows are present', () => {
    const wrapper = mount(RouteCandidateWindows, {
      props: {
        locale: 'gl',
        day: 'venres, 4/12/2026',
        durationLabel: '5 h',
        rows: [candidateRow({
          start: '2026-12-04T07:00:00Z',
          end: '2026-12-04T12:00:00Z',
          category: 'incomplete',
          indicators: [],
          snowReadings: [],
          snowAbsences: [],
          warnings: [],
        }, 'gl', '0')],
      },
    })

    const timeline = wrapper.get('figure[data-window-timeline]')
    expect(timeline.text()).toContain('5 h por xanela')
    expect(timeline.get('[data-timeline-bar] text').text()).toBe('08:00–13:00 · Valoración incompleta')
    expect(wrapper.get('h3').text()).toBe('venres, 4/12/2026 (UTC+01:00)')
    const list = wrapper.get('ol.candidate-windows')
    expect(timeline.element.compareDocumentPosition(list.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })
})

function makeCandidateWindow(start: string, hours: number, category: CandidateWindow['category']): CandidateWindow {
  const end = new Date(Date.parse(start) + hours * 3_600_000).toISOString().replace('.000Z', 'Z')
  return {
    start,
    end,
    category,
    indicators: [],
    snowReadings: [],
    snowAbsences: [],
    warnings: [],
  }
}

describe('LocationCandidateDays timeline integration', () => {
  it('mounts WindowTimeline before the candidate list, updates on day change, and hides when empty', async () => {
    const point = { latitude: 42.8806, longitude: -8.5457 }
    const candidates = [
      makeCandidateWindow('2026-10-21T08:00:00Z', 2, 'favorable'),
      makeCandidateWindow('2026-10-21T10:00:00Z', 2, 'incomplete'),
      makeCandidateWindow('2026-10-22T09:00:00Z', 2, 'unfavorable'),
    ]

    const wrapper = mount(LocationCandidateDays, {
      props: {
        locale: 'gl',
        point,
        candidates,
        durationHours: 2,
        availability: 'accepted',
      },
    })

    const timeline = wrapper.get('figure[data-window-timeline]')
    expect(timeline.text()).toContain('2 h por xanela')
    expect(timeline.findAll('[data-timeline-bar]').map((b) => b.attributes('data-category'))).toEqual(['favorable', 'incomplete'])
    expect(timeline.findAll('[data-timeline-bar] text')[1]!.text()).toContain('Valoración incompleta')
    expect(timeline.findAll('[data-timeline-bar] text')[1]!.text()).not.toContain('faltan datos')

    const list = wrapper.get('ol.candidate-windows')
    expect(timeline.element.compareDocumentPosition(list.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()

    await wrapper.get('#location-day button[data-day-date="2026-10-22"]').trigger('click')
    const updated = wrapper.get('figure[data-window-timeline]')
    expect(updated.findAll('[data-timeline-bar]').map((b) => b.attributes('data-category'))).toEqual(['unfavorable'])

    await wrapper.setProps({ locale: 'es', durationHours: 4 })
    expect(wrapper.get('figure[data-window-timeline]').text()).toContain('4 h por ventana')

    await wrapper.setProps({ candidates: [] })
    expect(wrapper.find('figure[data-window-timeline]').exists()).toBe(false)
  })
})
