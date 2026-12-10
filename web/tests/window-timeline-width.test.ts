import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

import { placeTimelineLabel, TIMELINE_LABEL_CHAR_WIDTH, type WindowTimelineItem } from '../app/ui/window-timeline'
import WindowTimeline from '../app/ui/WindowTimeline.vue'

const FULL = '10:00–15:00 · Valoración incompleta'
const COMPACT = '10:00–15:00'

/** Estimated right edge of a start-anchored label, or left edge of an end-anchored one. */
function labelBounds(placement: ReturnType<typeof placeTimelineLabel>, text: string): [number, number] {
  const width = text.length * TIMELINE_LABEL_CHAR_WIDTH
  return placement.anchor === 'start' ? [placement.textX, placement.textX + width] : [placement.textX - width, placement.textX]
}

describe('placeTimelineLabel', () => {
  it('keeps the full label inside a wide bar of a wide strip', () => {
    const placement = placeTimelineLabel({ x: 0, width: 400, viewWidth: 800, full: FULL, compact: COMPACT })
    expect(placement).toMatchObject({ anchor: 'start', compact: false, iconX: 10, textX: 28 })
  })

  it('falls back to the time range when the full label fits nowhere in a narrow strip', () => {
    const placement = placeTimelineLabel({ x: 96, width: 72, viewWidth: 288, full: FULL, compact: COMPACT })
    expect(placement.compact).toBe(true)
    const [left, right] = labelBounds(placement, COMPACT)
    expect(left).toBeGreaterThanOrEqual(0)
    expect(right).toBeLessThanOrEqual(288)
  })

  it('keeps the full label of a narrow strip when the bar leaves room after it', () => {
    const placement = placeTimelineLabel({ x: 0, width: 24, viewWidth: 330, full: '08:00–10:00 · Mixta', compact: '08:00–10:00' })
    expect(placement).toMatchObject({ anchor: 'start', compact: false })
    expect(placement.textX).toBeGreaterThan(24)
  })
})

describe('WindowTimeline width', () => {
  const items: WindowTimelineItem[] = [
    { key: '1', startInstant: '2026-10-21T08:00:00Z', endInstant: '2026-10-21T13:00:00Z', category: 'incomplete', categoryLabel: 'Valoración incompleta' },
    { key: '2', startInstant: '2026-10-21T09:00:00Z', endInstant: '2026-10-21T14:00:00Z', category: 'mixed', categoryLabel: 'Mixta' },
    { key: '3', startInstant: '2026-10-21T10:00:00Z', endInstant: '2026-10-21T15:00:00Z', category: 'favorable', categoryLabel: 'Favorable' },
  ]
  let resize: ((width: number) => void) | undefined
  const disconnect = vi.fn()

  afterEach(() => {
    vi.unstubAllGlobals()
    disconnect.mockClear()
    resize = undefined
  })

  function stubResizeObserver() {
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback: ResizeObserverCallback) {
        resize = (width) => callback([{ contentRect: { width } } as ResizeObserverEntry], this as unknown as ResizeObserver)
      }

      observe() {}
      disconnect = disconnect
    })
  }

  it('draws in the rendered width, so a narrow strip keeps its nominal type and row height', async () => {
    stubResizeObserver()
    const wrapper = mount(WindowTimeline, { props: { locale: 'gl', items } })
    const svg = wrapper.get('svg[role="radiogroup"]')
    expect(svg.attributes('viewBox')).toMatch(/^0 0 800 /)

    resize!(288)
    await nextTick()

    expect(svg.attributes('viewBox')).toMatch(/^0 0 288 /)
    const bars = svg.findAll('[data-timeline-bar]')
    expect(bars[0]!.findAll('rect')[0]!.attributes('width')).toBe('288')
    for (const bar of bars) {
      const text = bar.get('text')
      expect(text.attributes('font-size')).toBe('13')
      expect(bar.attributes('aria-label')).toMatch(/^\d\d:\d\d–\d\d:\d\d, \S/)
      const x = Number(text.attributes('x'))
      const width = text.text().length * TIMELINE_LABEL_CHAR_WIDTH
      const [left, right] = text.attributes('text-anchor') === 'end' ? [x - width, x] : [x, x + width]
      expect(left).toBeGreaterThanOrEqual(0)
      expect(right).toBeLessThanOrEqual(288)
    }
    expect(bars[0]!.get('text').text()).toBe('10:00–15:00')
    expect(bars[0]!.attributes('aria-label')).toBe('10:00–15:00, Valoración incompleta')
  })

  it('stops observing when it unmounts', () => {
    stubResizeObserver()
    const wrapper = mount(WindowTimeline, { props: { locale: 'gl', items } })
    wrapper.unmount()
    expect(disconnect).toHaveBeenCalled()
  })

  it('starts observing when items arrive after mounting empty', async () => {
    stubResizeObserver()
    const wrapper = mount(WindowTimeline, { props: { locale: 'gl', items: [] } })

    await wrapper.setProps({ items })
    resize!(288)
    await nextTick()

    expect(wrapper.get('svg[role="radiogroup"]').attributes('viewBox')).toMatch(/^0 0 288 /)
  })
})
