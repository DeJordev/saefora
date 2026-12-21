import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'

import ObservationComparisons from '../app/observationhistory/ObservationComparisons.vue'
import ObservationExplorer from '../app/observationhistory/ObservationExplorer.vue'
import ObservationHours from '../app/observationhistory/ObservationHours.vue'
import { buildObservationChartLayout, type ObservationChartPoint } from '../app/ui/observation-chart'
import ObservationChart from '../app/ui/ObservationChart.vue'

afterEach(() => vi.unstubAllGlobals())

describe('buildObservationChartLayout', () => {
  it('returns undefined when points are empty or all values are missing', () => {
    expect(buildObservationChartLayout([])).toBeUndefined()
    expect(buildObservationChartLayout([
      { label: '01:00', value: undefined, kind: 'other' },
      { label: '02:00', value: Number.NaN, kind: 'original' },
    ])).toBeUndefined()
  })

  it('scales positive, negative and flat-zero series without dividing by zero', () => {
    const flatZero = buildObservationChartLayout([
      { label: '01:00', value: 0, kind: 'original' },
      { label: '02:00', value: 0, kind: 'original' },
    ])
    expect(flatZero).toBeDefined()
    expect(flatZero!.points).toHaveLength(2)
    expect(Number.isFinite(flatZero!.points[0]!.y)).toBe(true)
    expect(flatZero!.points[0]!.y).toBe(flatZero!.points[1]!.y)
    expect(flatZero!.yTicks.every(tick => Number.isFinite(tick.y))).toBe(true)

    const mixedSign = buildObservationChartLayout([
      { label: '01:00', value: -2.5, kind: 'original' },
      { label: '02:00', value: 7.5, kind: 'interpolated' },
    ])
    expect(mixedSign).toBeDefined()
    const [low, high] = mixedSign!.points
    expect(low!.y).toBeGreaterThan(high!.y)
    expect(low!.kind).toBe('original')
    expect(high!.kind).toBe('interpolated')
  })

  it('splits line segments at missing values instead of connecting across gaps', () => {
    const points: ObservationChartPoint[] = [
      { label: '01:00', value: 8, kind: 'original' },
      { label: '02:00', value: 10, kind: 'original' },
      { label: '03:00', value: undefined, kind: 'other' },
      { label: '04:00', value: 14, kind: 'original' },
      { label: '05:00', value: undefined, kind: 'other' },
      { label: '06:00', value: 12, kind: 'interpolated' },
      { label: '07:00', value: 11, kind: 'original' },
    ]
    const layout = buildObservationChartLayout(points)

    expect(layout).toBeDefined()
    // Two connected runs (01:00-02:00 and 06:00-07:00); the isolated point at 04:00
    // remains visible as a point marker without fabricating connecting lines.
    expect(layout!.segments).toHaveLength(2)
    expect(layout!.points).toHaveLength(5)
    expect(layout!.points.map(point => point.label)).toEqual(['01:00', '02:00', '04:00', '06:00', '07:00'])
  })

  it('expands the vertical domain to fit the seasonal band and median', () => {
    const layout = buildObservationChartLayout(
      [
        { label: '01:00', value: 10, kind: 'original' },
        { label: '02:00', value: 12, kind: 'original' },
      ],
      { min: 4, max: 18, median: 11 },
    )

    expect(layout?.band).toBeDefined()
    expect(layout!.band!.yTop).toBeLessThan(layout!.points[1]!.y)
    expect(layout!.band!.yBottom).toBeGreaterThan(layout!.points[0]!.y)
    expect(layout!.band!.medianY).toBeDefined()
    expect(layout!.band!.medianY!).toBeGreaterThan(layout!.band!.yTop)
    expect(layout!.band!.medianY!).toBeLessThan(layout!.band!.yBottom)
  })

  it('caps x-axis ticks on 24-hour series while keeping endpoints', () => {
    const points: ObservationChartPoint[] = Array.from({ length: 24 }, (_, index) => ({
      label: `${String(index + 1).padStart(2, '0')}:00`,
      value: 10 + (index % 5),
      kind: 'original',
    }))
    const layout = buildObservationChartLayout(points)

    expect(layout).toBeDefined()
    expect(layout!.xTicks.length).toBeLessThanOrEqual(6)
    expect(layout!.xTicks[0]?.label).toBe('01:00')
    expect(layout!.xTicks.at(-1)?.label).toBe('24:00')
  })
})

describe('ObservationChart', () => {
  it('renders nothing when no points contain a numeric value', () => {
    const wrapper = mount(ObservationChart, {
      props: {
        locale: 'gl',
        title: 'Temperatura mínima',
        unit: 'ºC',
        points: [{ label: '01:00', value: undefined, kind: 'other' }],
      },
    })
    expect(wrapper.find('[data-observation-chart]').exists()).toBe(false)
  })

  it('renders semantic SVG figure without buttons or lists and distinguishes interpolated points and seasonal band', () => {
    const wrapper = mount(ObservationChart, {
      props: {
        locale: 'gl',
        title: 'Temperatura máxima',
        unit: 'ºC',
        points: [
          { label: '01:00', value: 9, kind: 'original' },
          { label: '02:00', value: 11.5, kind: 'interpolated' },
          { label: '03:00', value: undefined, kind: 'other' },
          { label: '04:00', value: 14, kind: 'original' },
        ],
        seasonalBand: { min: 6, max: 16, median: 11 },
      },
    })

    const figure = wrapper.get('figure[data-observation-chart]')
    expect(figure.find('button').exists()).toBe(false)
    expect(figure.find('ul').exists()).toBe(false)
    expect(figure.find('ol').exists()).toBe(false)

    const svg = figure.get('svg[role="img"]')
    expect(svg.attributes('aria-label')).toContain('Temperatura máxima')
    expect(svg.find('[data-seasonal-band]').exists()).toBe(true)
    expect(svg.find('[data-seasonal-median]').exists()).toBe(true)

    const originalPoints = svg.findAll('[data-point-kind="original"]')
    const interpolatedPoints = svg.findAll('[data-point-kind="interpolated"]')
    expect(originalPoints).toHaveLength(2)
    expect(interpolatedPoints).toHaveLength(1)
    expect(originalPoints[0]?.attributes('fill')).not.toBe(interpolatedPoints[0]?.attributes('fill'))
    expect(figure.get('figcaption').text()).toContain('Interpolada')
    expect(figure.get('figcaption').text()).toContain('±15')
    expect(figure.get('figcaption').text()).toContain('Mediana de referencia')
  })
})

describe('ObservationHours and ObservationComparisons chart integration', () => {
  it('mounts ObservationChart with parameter tabs and seasonal band alongside the hourly table', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Response.json({
      sourceUrl: 'https://abertos.xunta.gal/',
      licenseUrl: 'https://creativecommons.org/licenses/by-sa/4.0/',
      measurements: [
        { instant: '2026-10-25T01:00:00Z', parameter: 'TA_MIN_1.5m', value: 8.2, unit: 'ºC', quality: 1 },
        { instant: '2026-10-25T02:00:00Z', parameter: 'TA_MIN_1.5m', value: 8.5, unit: 'ºC', quality: 5 },
        { instant: '2026-10-25T01:00:00Z', parameter: 'PP_SUM_1.5m', value: 0, unit: 'L/m2', quality: 1 },
      ],
    })))

    const wrapper = mount(ObservationHours, {
      props: {
        stationId: 10124,
        date: '2026-10-25',
        locale: 'gl',
        seasonalByParameter: {
          'TA_MIN_1.5m': { min: 5, max: 12, median: 9 },
        },
      },
    })
    await flushPromises()

    const chart = wrapper.get('[data-observation-chart]')
    expect(chart.get('figcaption').text()).toContain('Temperatura mínima')
    expect(chart.find('[data-seasonal-band]').exists()).toBe(true)
    expect(chart.findAll('[data-point-kind="interpolated"]')).toHaveLength(1)

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs.length).toBeGreaterThanOrEqual(2)
    const panels = wrapper.findAll('[role="tabpanel"]')
    for (const tab of tabs) {
      const controlsId = tab.attributes('aria-controls')
      expect(controlsId).toBeTruthy()
      expect(panels.some(panel => panel.attributes('id') === controlsId)).toBe(true)
    }
    expect(wrapper.find('[role="tabpanel"] [data-observation-chart]').exists()).toBe(true)

    const precipTab = tabs.find(tab => tab.text().includes('Precipitación'))
    expect(precipTab).toBeDefined()
    await precipTab!.trigger('mousedown', { button: 0 })
    expect(wrapper.get('[role="tabpanel"] [data-observation-chart] figcaption').text()).toContain('Precipitación')
    expect(wrapper.find('table').exists()).toBe(true)
    wrapper.unmount()
  })

  it('passes seasonal bands only to scale-comparable hourly charts while keeping all comparison bands', async () => {
    history.replaceState({}, '', '/observacions/?station=10124&date=2026-10-25')
    const station = { id: 10124, name: 'Santiago-EOAS', firstDate: '2008-01-01', lastDate: '2026-12-08' }
    const links = { sourceUrl: 'https://abertos.xunta.gal/', licenseUrl: 'https://creativecommons.org/licenses/by-sa/4.0/' }
    vi.stubGlobal('fetch', vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname
      if (path.endsWith('/hours')) {
        return Response.json({
          ...links,
          measurements: [
            { instant: '2026-10-25T01:00:00Z', parameter: 'TA_MIN_1.5m', value: 8.2, unit: 'ºC', quality: 1 },
            { instant: '2026-10-25T01:00:00Z', parameter: 'PP_SUM_1.5m', value: 0.4, unit: 'L/m2', quality: 1 },
          ],
        })
      }
      if (path.endsWith('/comparisons')) {
        return Response.json({
          series: [
            {
              parameter: 'TA_MIN_1.5m',
              unit: 'ºC',
              contributingYears: 2,
              seasonalMedian: 9.0,
              years: [
                { year: 2024, exactDate: '2024-10-25', exactValue: 8.5, validDays: 30, seasonalMedian: 8.0 },
                { year: 2025, exactDate: '2025-10-25', exactValue: 9.5, validDays: 31, seasonalMedian: 10.0 },
              ],
            },
            {
              parameter: 'PP_SUM_1.5m',
              unit: 'L/m2',
              contributingYears: 2,
              seasonalMedian: 45.0,
              years: [
                { year: 2024, exactDate: '2024-10-25', exactValue: 12.0, validDays: 30, seasonalMedian: 40.0 },
                { year: 2025, exactDate: '2025-10-25', exactValue: 18.0, validDays: 31, seasonalMedian: 50.0 },
              ],
            },
          ],
        })
      }
      if (path.endsWith('/2026-10-25')) {
        return Response.json({
          ...links,
          station,
          date: '2026-10-25',
          coverage: [],
          measurements: [
            { parameter: 'TA_MIN_1.5m', value: 8.2, unit: 'ºC', quality: 1 },
            { parameter: 'PP_SUM_1.5m', value: 1.2, unit: 'L/m2', quality: 1 },
          ],
        })
      }
      return Response.json([station])
    }))

    const wrapper = mount(ObservationExplorer, { props: { locale: 'gl', path: '/observacions/' } })
    try {
      await flushPromises()
      const headings = wrapper.findAll('h3')
      const hoursHeading = headings.find(h => h.text() === 'Detalle horario')
      const compHeading = headings.find(h => h.text().includes('Comparación'))
      const hoursSection = wrapper.get(`section[aria-labelledby="${hoursHeading!.attributes('id')}"]`)
      const compSection = wrapper.get(`section[aria-labelledby="${compHeading!.attributes('id')}"]`)

      expect(hoursSection.find('[data-observation-chart] [data-seasonal-band]').exists()).toBe(true)

      const precipTab = hoursSection.findAll('[role="tab"]').find(tab => tab.text().includes('Precipitación'))
      expect(precipTab).toBeDefined()
      await precipTab!.trigger('mousedown', { button: 0 })
      expect(hoursSection.get('[data-observation-chart] figcaption').text()).toContain('Precipitación')
      expect(hoursSection.find('[data-observation-chart] [data-seasonal-band]').exists()).toBe(false)

      const precipCompChart = compSection.findAll('[data-observation-chart]').find(c => c.get('figcaption').text().includes('Precipitación'))
      expect(precipCompChart).toBeDefined()
      expect(precipCompChart!.find('[data-seasonal-band]').exists()).toBe(true)
    } finally {
      wrapper.unmount()
    }
  })

  it('shows the comparison chart and an interactive table after a successful load', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Response.json({
      series: [{
        parameter: 'TA_MAX_1.5m',
        unit: 'ºC',
        contributingYears: 3,
        seasonalMedian: 14.5,
        years: [
          { year: 2022, exactDate: '2024-02-28', exactValue: 13.2, validDays: 28, seasonalMedian: 12.1 },
          { year: 2023, validDays: 30, seasonalMedian: 14.5 },
          { year: 2024, exactDate: '2024-02-29', exactValue: 16.0, validDays: 31, seasonalMedian: 15.8 },
        ],
      }],
    })))

    const wrapper = mount(ObservationComparisons, {
      props: {
        stationId: 10124,
        date: '2024-02-29',
        locale: 'es',
      },
    })
    await flushPromises()

    expect(wrapper.emitted('loaded')).toHaveLength(1)
    expect(wrapper.findAll('button').some(button => button.text() === 'Reintentar las comparaciones')).toBe(false)
    expect(wrapper.find('input[type="search"]').exists()).toBe(true)
    const chart = wrapper.get('[data-observation-chart]')
    expect(chart.get('figcaption').text()).toContain('Temperatura máxima')
    expect(chart.find('[data-seasonal-band]').exists()).toBe(true)
    expect(chart.find('[data-seasonal-median]').exists()).toBe(true)
    expect(wrapper.find('table').exists()).toBe(true)
    wrapper.unmount()
  })
})
