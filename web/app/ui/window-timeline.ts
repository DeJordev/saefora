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

/**
 * Estimated advance, in SVG units, of one label character at the strip's
 * 13 px semibold tabular type. The strip draws at its rendered width, so one
 * unit is one CSS pixel and the estimate holds at any viewport width.
 */
export const TIMELINE_LABEL_CHAR_WIDTH = 7.5
const ICON_SPACE = 28
const EDGE = 6

/** Where one bar's shape and label go and whether the label is the time range alone. */
export interface TimelineLabelPlacement {
  anchor: 'start' | 'end'
  iconX: number
  textX: number
  compact: boolean
}

interface LabelRequest {
  x: number
  width: number
  viewWidth: number
  /** Time range and category. */
  full: string
  /** Time range alone, for a bar whose full label fits nowhere. */
  compact: string
}

function fitting(x: number, width: number, viewWidth: number, text: string): TimelineLabelPlacement | undefined {
  const need = ICON_SPACE + text.length * TIMELINE_LABEL_CHAR_WIDTH + EDGE
  const compact = false
  if (width >= need) {
    return { anchor: 'start', iconX: x + 10, textX: x + ICON_SPACE, compact }
  }
  if (x + width + need <= viewWidth) {
    return { anchor: 'start', iconX: x + width + 10, textX: x + width + ICON_SPACE, compact }
  }
  if (x >= need) {
    return { anchor: 'end', iconX: x - 20, textX: x - 26, compact }
  }
  return undefined
}

/**
 * Places a bar's label inside it, after it or before it, in that order,
 * keeping the label within the strip; when the full label fits nowhere it
 * falls back to the time range, whose category the shape, the accessible
 * name and the owner's list still state. A label that fits nowhere at all
 * starts at the bar and keeps the wider side.
 */
export function placeTimelineLabel({ x, width, viewWidth, full, compact }: LabelRequest): TimelineLabelPlacement {
  const whole = fitting(x, width, viewWidth, full)
  if (whole !== undefined) {
    return whole
  }
  const short = fitting(x, width, viewWidth, compact)
  if (short !== undefined) {
    return { ...short, compact: true }
  }
  if (viewWidth - x >= x) {
    return { anchor: 'start', iconX: x + 10, textX: x + ICON_SPACE, compact: true }
  }
  return { anchor: 'end', iconX: Math.max(4, x - 20), textX: Math.max(2, x - 26), compact: true }
}
