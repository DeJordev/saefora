/**
 * Pure SVG geometry and scaling for `ObservationChart.vue`. Splits paths on
 * missing values so gaps are never visually interpolated or joined, and fits
 * optional seasonal ±15-day reference bands into the vertical domain.
 */

export type ObservationPointKind = 'original' | 'interpolated' | 'other'

export interface ObservationChartPoint {
  label: string
  value?: number
  kind: ObservationPointKind
}

export interface ObservationSeasonalBand {
  min: number
  max: number
  median?: number
}

export interface ChartPointPosition {
  index: number
  x: number
  y: number
  label: string
  value: number
  kind: ObservationPointKind
}

export interface ChartXTick {
  label: string
  x: number
  anchor: 'start' | 'middle' | 'end'
}

export interface ChartYTick {
  value: number
  y: number
}

export interface ChartBandLayout {
  yTop: number
  yBottom: number
  height: number
  medianY?: number
}

export interface ObservationChartLayout {
  viewWidth: number
  viewHeight: number
  plotLeft: number
  plotRight: number
  plotTop: number
  plotBottom: number
  segments: string[]
  points: ChartPointPosition[]
  xTicks: ChartXTick[]
  yTicks: ChartYTick[]
  band?: ChartBandLayout
  hasGaps: boolean
  hasInterpolated: boolean
  hasOther: boolean
}

const VIEW_WIDTH = 800
const VIEW_HEIGHT = 240
const PLOT_LEFT = 60
const PLOT_RIGHT = 780
const PLOT_TOP = 16
const PLOT_BOTTOM = 202
const MAX_X_TICKS = 6
const Y_TICK_COUNT = 4

function computeDomain(
  values: readonly number[],
  seasonalBand?: ObservationSeasonalBand,
): { min: number, max: number } {
  const combined = [...values]
  if (seasonalBand && Number.isFinite(seasonalBand.min) && Number.isFinite(seasonalBand.max)) {
    combined.push(seasonalBand.min, seasonalBand.max)
    if (seasonalBand.median !== undefined && Number.isFinite(seasonalBand.median)) {
      combined.push(seasonalBand.median)
    }
  }
  const rawMin = Math.min(...combined)
  const rawMax = Math.max(...combined)
  if (rawMax === rawMin) {
    const pad = Math.max(1, Math.abs(rawMin) * 0.2)
    return rawMin === 0 ? { min: 0, max: pad } : { min: rawMin - pad, max: rawMax + pad }
  }
  const margin = (rawMax - rawMin) * 0.08
  const min = rawMin >= 0 ? Math.max(0, rawMin - margin) : rawMin - margin
  return { min, max: rawMax + margin }
}

function buildXTicks(points: readonly ObservationChartPoint[], xForIndex: (index: number) => number): ChartXTick[] {
  const count = points.length
  if (count === 0) return []
  if (count === 1) {
    return [{ label: points[0]!.label, x: xForIndex(0), anchor: 'middle' }]
  }
  const tickCount = Math.min(count, MAX_X_TICKS)
  const indices = new Set<number>()
  for (let i = 0; i < tickCount; i += 1) {
    indices.add(Math.round((i / (tickCount - 1)) * (count - 1)))
  }
  const sorted = [...indices].sort((a, b) => a - b)
  return sorted.map((index, idx) => ({
    label: points[index]!.label,
    x: xForIndex(index),
    anchor: idx === 0 ? 'start' : idx === sorted.length - 1 ? 'end' : 'middle',
  }))
}

function buildSegments(
  points: readonly ObservationChartPoint[],
  xForIndex: (index: number) => number,
  yForValue: (value: number) => number,
): { segments: string[], positions: ChartPointPosition[], hasGaps: boolean } {
  const segments: string[] = []
  const positions: ChartPointPosition[] = []
  let currentRun: Array<[number, number]> = []
  let hasGaps = false

  const flushRun = () => {
    if (currentRun.length >= 2) {
      const commands = currentRun.map(([px, py], i) => `${i === 0 ? 'M' : 'L'} ${px.toFixed(1)} ${py.toFixed(1)}`)
      segments.push(commands.join(' '))
    }
    currentRun = []
  }

  for (let index = 0; index < points.length; index += 1) {
    const point = points[index]!
    if (point.value === undefined || !Number.isFinite(point.value)) {
      hasGaps = true
      flushRun()
      continue
    }
    const x = xForIndex(index)
    const y = yForValue(point.value)
    currentRun.push([x, y])
    positions.push({ index, x, y, label: point.label, value: point.value, kind: point.kind })
  }
  flushRun()
  return { segments, positions, hasGaps }
}

function buildBandLayout(
  seasonalBand: ObservationSeasonalBand | undefined,
  yForValue: (value: number) => number,
): ChartBandLayout | undefined {
  if (!seasonalBand || !Number.isFinite(seasonalBand.min) || !Number.isFinite(seasonalBand.max)) {
    return undefined
  }
  const yTop = yForValue(Math.max(seasonalBand.min, seasonalBand.max))
  const yBottom = yForValue(Math.min(seasonalBand.min, seasonalBand.max))
  return {
    yTop,
    yBottom,
    height: Math.max(2, yBottom - yTop),
    medianY: seasonalBand.median !== undefined && Number.isFinite(seasonalBand.median)
      ? yForValue(seasonalBand.median)
      : undefined,
  }
}

/**
 * Builds a seasonal ±15-day band from per-year medians and an optional overall
 * reference median. Returns `undefined` when no year provides a finite median.
 */
export function seasonalBandFromMedians(
  annualMedians: readonly (number | undefined)[],
  referenceMedian?: number,
): ObservationSeasonalBand | undefined {
  const finite = annualMedians.filter((value): value is number => value !== undefined && Number.isFinite(value))
  if (finite.length === 0) return undefined
  return {
    min: Math.min(...finite),
    max: Math.max(...finite),
    median: referenceMedian !== undefined && Number.isFinite(referenceMedian) ? referenceMedian : undefined,
  }
}

/**
 * Computes normalized SVG coordinates, disjoint line segments, ticks and an
 * optional seasonal ±15-day band. Returns `undefined` when no point is finite.
 */
export function buildObservationChartLayout(
  points: readonly ObservationChartPoint[],
  seasonalBand?: ObservationSeasonalBand,
): ObservationChartLayout | undefined {
  const finiteValues = points
    .map(point => point.value)
    .filter((value): value is number => value !== undefined && Number.isFinite(value))
  if (finiteValues.length === 0) return undefined

  const domain = computeDomain(finiteValues, seasonalBand)
  const plotWidth = PLOT_RIGHT - PLOT_LEFT
  const plotHeight = PLOT_BOTTOM - PLOT_TOP
  const domainSpan = domain.max - domain.min

  const xForIndex = (index: number) => (
    points.length === 1
      ? (PLOT_LEFT + PLOT_RIGHT) / 2
      : PLOT_LEFT + (index / (points.length - 1)) * plotWidth
  )
  const yForValue = (value: number) => PLOT_BOTTOM - ((value - domain.min) / domainSpan) * plotHeight

  const { segments, positions, hasGaps } = buildSegments(points, xForIndex, yForValue)
  const yTicks: ChartYTick[] = Array.from({ length: Y_TICK_COUNT }, (_, index) => {
    const value = domain.min + domainSpan * (index / (Y_TICK_COUNT - 1))
    return { value, y: yForValue(value) }
  })

  return {
    viewWidth: VIEW_WIDTH,
    viewHeight: VIEW_HEIGHT,
    plotLeft: PLOT_LEFT,
    plotRight: PLOT_RIGHT,
    plotTop: PLOT_TOP,
    plotBottom: PLOT_BOTTOM,
    segments,
    points: positions,
    xTicks: buildXTicks(points, xForIndex),
    yTicks,
    band: buildBandLayout(seasonalBand, yForValue),
    hasGaps,
    hasInterpolated: positions.some(point => point.kind === 'interpolated'),
    hasOther: positions.some(point => point.kind === 'other'),
  }
}
