/**
 * Pure SVG geometry and Europe/Madrid wall-clock layout for candidate window
 * timelines (`WindowTimeline.vue`). Keeps time scaling deterministic across
 * browsers and time zones without rendering logic or side effects.
 */
import type { WindowCategory } from '../../generated/types.gen'
import { localInstant } from '../hikingevaluation/candidate-time'

export type CategoryShape = 'circle' | 'diamond' | 'crossed-square' | 'dashed-outline'

export interface WindowTimelineItem {
  key: string
  startInstant: string
  endInstant: string
  category: WindowCategory
  categoryLabel: string
}

export interface TimelineBar {
  key: string
  category: WindowCategory
  categoryLabel: string
  shape: CategoryShape
  timeRange: string
  xPercent: number
  widthPercent: number
}

export interface TimelineTick {
  label: string
  xPercent: number
}

export interface TimelineLayout {
  startTime: string
  endTime: string
  bars: TimelineBar[]
  ticks: TimelineTick[]
}

const SHAPE_BY_CATEGORY: Record<WindowCategory, CategoryShape> = {
  favorable: 'circle',
  mixed: 'diamond',
  unfavorable: 'crossed-square',
  incomplete: 'dashed-outline',
}

const MIN_BAR_PERCENT = 8

function buildTicks(minMs: number, maxMs: number, startTime: string, endTime: string): TimelineTick[] {
  if (maxMs <= minMs) {
    return [{ label: startTime, xPercent: 0 }]
  }
  const span = maxMs - minMs
  const stepCount = span <= 2 * 3_600_000 ? 2 : 4
  const ticks: TimelineTick[] = []
  for (let index = 0; index <= stepCount; index += 1) {
    const ratio = index / stepCount
    const label = index === 0
      ? startTime
      : index === stepCount
        ? endTime
        : localInstant(new Date(minMs + span * ratio).toISOString()).time
    if (ticks.at(-1)?.label !== label) {
      ticks.push({ label, xPercent: ratio * 100 })
    }
  }
  return ticks
}

/**
 * Computes normalized percentages and Europe/Madrid time ticks for a list of
 * candidate windows. Returns `undefined` when `items` is empty.
 */
export function buildTimelineLayout(items: readonly WindowTimelineItem[]): TimelineLayout | undefined {
  if (items.length === 0) {
    return undefined
  }
  const parsed = items.map((item) => {
    const startMs = Date.parse(item.startInstant)
    const endMs = Date.parse(item.endInstant)
    const start = localInstant(item.startInstant)
    const end = localInstant(item.endInstant)
    return { item, startMs, endMs, startTime: start.time, endTime: end.time }
  })

  const minMs = Math.min(...parsed.map((entry) => entry.startMs))
  const maxMs = Math.max(...parsed.map((entry) => entry.endMs))
  const spanMs = Math.max(maxMs - minMs, 60_000)
  const startTime = parsed.reduce((earliest, entry) => (entry.startMs < earliest.startMs ? entry : earliest)).startTime
  const endTime = parsed.reduce((latest, entry) => (entry.endMs > latest.endMs ? entry : latest)).endTime

  const bars: TimelineBar[] = parsed.map(({ item, startMs, endMs, startTime: from, endTime: to }) => {
    const rawX = ((startMs - minMs) / spanMs) * 100
    const rawWidth = ((Math.max(endMs, startMs) - startMs) / spanMs) * 100
    const widthPercent = Math.max(MIN_BAR_PERCENT, Math.min(100, rawWidth))
    const xPercent = Math.max(0, Math.min(rawX, 100 - widthPercent))
    return {
      key: item.key,
      category: item.category,
      categoryLabel: item.categoryLabel,
      shape: SHAPE_BY_CATEGORY[item.category],
      timeRange: `${from}–${to}`,
      xPercent,
      widthPercent,
    }
  })

  return {
    startTime,
    endTime,
    bars,
    ticks: buildTicks(minMs, maxMs, startTime, endTime),
  }
}
