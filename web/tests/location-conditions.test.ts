import { flushPromises, mount, type DOMWrapper, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import type { Locale } from '../app/i18n/messages'

const A = { latitude: 42.8806, longitude: -8.5457 }
const B = { latitude: 43.3623, longitude: -8.4115 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 40_320, warnings: [] }
const POINT = { forecastCoordinate: { latitude: 42.88, longitude: -8.55 }, effectivePoints: [] }

type Fields = Record<string, unknown>

const at = (instant: string) => ({ pointOrder: 1, instant })

function indicator(name: string, category: string, extra: Fields = {}): Fields {
  return { indicator: name, category, absences: [], ...extra }
}

function window(start: string, hours: number, category: string, extra: Fields = {}): Fields {
  const end = new Date(Date.parse(start) + hours * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight'].map((name) => indicator(name, category))
  return { start, end, category, indicators, snowAbsences: [], snowReadings: [], warnings: [], ...extra }
}

function ready(candidates: Fields[]): Fields {
  return { status: 'ready', policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT, candidates }
}

function evaluated(evaluation: Fields, selected = A, durationHours = 2): Response {
  const body = { selected, durationHours, consultedAt: '2026-10-21T09:12:00Z', evaluation }
  return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

const WIND = { indicator: 'wind', category: 'mixed', ...at('2026-10-21T13:00:00Z'), value: 38.5, windDirectionDegrees: 270 }
const RAIN = { indicator: 'precipitation', category: 'unfavorable', ...at('2026-10-21T15:00:00Z'), value: 4.5 }
const DAYLIGHT = {
  indicator: 'daylight', category: 'favorable', ...at('2026-10-21T10:00:00Z'),
  sunrise: '2026-10-21T06:30:00Z', sunset: '2026-10-21T17:40:00Z',
}

// One candidate of each category on 21 October, in start order.
const CATEGORIES = ready([
  window('2026-10-21T10:00:00Z', 2, 'favorable', {
    indicators: [
      indicator('precipitation', 'favorable', { worstKnown: 'favorable', worstObservation: { indicator: 'precipitation', category: 'favorable', ...at('2026-10-21T11:00:00Z'), value: 0.2 } }),
      indicator('wind', 'favorable', { worstKnown: 'favorable', worstObservation: { ...WIND, category: 'favorable', value: 12.5 } }),
      indicator('temperature', 'favorable', { worstKnown: 'favorable', worstObservation: { indicator: 'temperature', category: 'favorable', ...at('2026-10-21T10:00:00Z'), value: 14.5 } }),
      indicator('daylight', 'favorable', { worstKnown: 'favorable', worstObservation: DAYLIGHT }),
    ],
  }),
  window('2026-10-21T12:00:00Z', 2, 'mixed', { limitingCondition: WIND }),
  // Known adverse rain decides the category although temperature is absent.
  window('2026-10-21T14:00:00Z', 2, 'unfavorable', {
    limitingCondition: RAIN,
    indicators: [
      indicator('precipitation', 'unfavorable', { worstKnown: 'unfavorable', worstObservation: RAIN }),
      indicator('wind', 'favorable'),
      indicator('temperature', 'incomplete', { absences: [{ indicator: 'temperature', cause: 'source_absent', ...at('2026-10-21T15:00:00Z') }] }),
      indicator('daylight', 'favorable'),
    ],
    snowReadings: [{ ...at('2026-10-21T14:00:00Z'), levelMeters: 900 }],
    snowAbsences: [{ indicator: 'snow_level', cause: 'missing', ...at('2026-10-21T15:00:00Z') }],
    warnings: [{ code: 'snow_level_near_point', ...at('2026-10-21T14:00:00Z'), lowestLevelMeters: 850 }],
  }),
  window('2026-10-21T16:00:00Z', 2, 'incomplete', {
    indicators: [
      indicator('precipitation', 'favorable'),
      indicator('wind', 'favorable'),
      indicator('temperature', 'incomplete', { absences: [{ indicator: 'temperature', cause: 'missing', ...at('2026-10-21T17:00:00Z') }] }),
      indicator('daylight', 'incomplete', { absences: [{ indicator: 'daylight', cause: 'source_absent', pointOrder: 1, solarDate: '2026-10-21' }] }),
    ],
  }),
])

let fetchSpy: ReturnType<typeof vi.fn<(request: Request) => Promise<Response>>>
let wrapper: VueWrapper | undefined

beforeEach(() => {
  fetchSpy = vi.fn()
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.unstubAllGlobals()
})

function mountConsultation(locale: Locale = 'gl'): VueWrapper {
  wrapper = mount(LocationConsultation, { props: { locale }, attachTo: document.body })
  return wrapper
}

async function confirm(view: VueWrapper, point = A) {
  await view.get('#location-latitude').setValue(String(point.latitude))
  await view.get('#location-longitude').setValue(String(point.longitude))
  await view.get('form').trigger('submit')
  await flushPromises()
}

const candidateRow = '#candidates-heading ~ ol > li'
const disclosures = (view: VueWrapper) => view.findAll<HTMLDetailsElement>(`${candidateRow} > details`)
const openStates = (view: VueWrapper) => disclosures(view).map((details) => details.element.open)
const accessibleNames = (view: VueWrapper) => disclosures(view).map((details) => details.get('summary').attributes('aria-label'))
const indicatorText = (details: DOMWrapper<HTMLDetailsElement>, name: string) => details.get(`[data-indicator="${name}"]`).text()

async function openAll(view: VueWrapper) {
  for (const details of disclosures(view)) {
    details.element.open = true
  }
  await flushPromises()
}

describe('Location candidate conditions', () => {
  it('gives every candidate its own closed native disclosure named by its window, after its summary', async () => {
    fetchSpy.mockResolvedValue(evaluated(CATEGORIES))
    const view = mountConsultation()

    await confirm(view)

    expect(view.findAll(candidateRow)).toHaveLength(4)
    expect(openStates(view)).toEqual([false, false, false, false])
    expect(accessibleNames(view)).toEqual([
      'Ver condicións da xanela mércores, 21/10/2026, 12:00 (UTC+02:00) – 14:00 (UTC+02:00)',
      'Ver condicións da xanela mércores, 21/10/2026, 14:00 (UTC+02:00) – 16:00 (UTC+02:00)',
      'Ver condicións da xanela mércores, 21/10/2026, 16:00 (UTC+02:00) – 18:00 (UTC+02:00)',
      'Ver condicións da xanela mércores, 21/10/2026, 18:00 (UTC+02:00) – 20:00 (UTC+02:00)',
    ])
    const first = view.get(candidateRow)
    expect(first.element.lastElementChild?.tagName).toBe('DETAILS')
    expect(first.get('details > summary').text()).toBe('Ver condicións')
  })

  it.each([
    ['across local midnight', '2026-10-21T21:00:00Z', 'mércores, 21/10/2026, 23:00 (UTC+02:00) – xoves, 22/10/2026, 01:00 (UTC+02:00)'],
    ['across the end of summer time', '2026-10-25T00:00:00Z', 'domingo, 25/10/2026, 02:00 (UTC+02:00) – 03:00 (UTC+01:00)'],
  ])('names a window %s with both offsets', async (_case, start, label) => {
    fetchSpy.mockResolvedValue(evaluated(ready([window(start, 2, 'favorable')])))
    const view = mountConsultation()

    await confirm(view)

    expect(accessibleNames(view)).toEqual([`Ver condicións da xanela ${label}`])
  })

  it('presents the supplied values, units, point and instants of every indicator', async () => {
    fetchSpy.mockResolvedValue(evaluated(CATEGORIES))
    const view = mountConsultation()
    await confirm(view)

    const favorable = disclosures(view)[0]!
    expect(favorable.findAll('[data-indicator]').map((item) => item.attributes('data-indicator')))
      .toEqual(['precipitation', 'wind', 'temperature', 'daylight'])
    expect(indicatorText(favorable, 'precipitation')).toContain('0,2 mm de precipitación horaria, Punto 1')
    expect(indicatorText(favorable, 'wind')).toContain('12,5 km/h, dirección 270°, Punto 1')
    expect(indicatorText(favorable, 'temperature')).toContain('14,5 °C, Punto 1')
    const daylight = favorable.get('[data-indicator="daylight"]')
    expect(daylight.findAll('time').map((time) => time.attributes('datetime')))
      .toEqual([DAYLIGHT.instant, DAYLIGHT.sunrise, DAYLIGHT.sunset])
    expect(favorable.find('[data-principal]').exists()).toBe(false)
  })

  it('keeps a known adverse category with its supplied limit beside absences and snow information', async () => {
    fetchSpy.mockResolvedValue(evaluated(CATEGORIES))
    const view = mountConsultation()
    await confirm(view)

    expect(view.findAll(candidateRow)[2]!.text()).toContain('Desfavorable. Condición limitante principal: precipitación.')
    const adverse = disclosures(view)[2]!
    expect(adverse.get('[data-principal]').text()).toContain('Condición limitante principal: precipitación, 4,5 mm')
    expect(indicatorText(adverse, 'temperature')).toContain('a fonte non ofreceu o dato')
    const snow = adverse.get('[data-snow]').text()
    expect(snow).toContain('cota de neve de 900 m')
    expect(snow).toContain('falta o dato')
    expect(snow).toContain('mínima de 850 m')
    expect(snow).not.toContain('Non se subministrou información de cota de neve')
  })

  it('gives favourable and incomplete candidates no principal limit and names a daylight absence by its UTC solar date', async () => {
    fetchSpy.mockResolvedValue(evaluated(CATEGORIES))
    const view = mountConsultation()
    await confirm(view)

    const [favorable, mixed, , incomplete] = disclosures(view)
    expect(mixed!.get('[data-principal]').text()).toContain('Condición limitante principal: vento, 38,5 km/h')
    expect(favorable!.find('[data-principal]').exists()).toBe(false)
    expect(incomplete!.find('[data-principal]').exists()).toBe(false)
    expect(indicatorText(incomplete!, 'temperature')).toContain('falta o dato')
    const daylight = incomplete!.get('[data-indicator="daylight"]')
    expect(daylight.text()).toContain('data solar UTC')
    expect(daylight.get('time').attributes('datetime')).toBe('2026-10-21')
    expect(incomplete!.get('[data-snow]').text()).toContain('Non se subministrou información de cota de neve para esta xanela.')
  })

  it('explains a window reaching the next UTC date without inventing solar times', async () => {
    const lateDaylight = { indicator: 'daylight', category: 'unfavorable', ...at('2026-10-22T00:00:00Z') }
    fetchSpy.mockResolvedValue(evaluated(ready([window('2026-10-21T23:00:00Z', 2, 'unfavorable', {
      limitingCondition: lateDaylight,
      indicators: [
        indicator('precipitation', 'favorable'), indicator('wind', 'favorable'), indicator('temperature', 'favorable'),
        indicator('daylight', 'unfavorable', { worstKnown: 'unfavorable', worstObservation: lateDaylight }),
      ],
    })])))
    const view = mountConsultation()
    await confirm(view)

    const daylight = disclosures(view)[0]!.get('[data-indicator="daylight"]')
    expect(daylight.text()).toContain('a xanela remata na data UTC seguinte e non hai información solar do día de inicio')
    expect(daylight.text()).not.toContain('saída do sol')
  })

  it('presents the conditions in Spanish', async () => {
    fetchSpy.mockResolvedValue(evaluated(CATEGORIES))
    const view = mountConsultation('es')
    await confirm(view)

    expect(accessibleNames(view)[0]).toBe('Ver condiciones de la ventana miércoles, 21/10/2026, 12:00 (UTC+02:00) – 14:00 (UTC+02:00)')
    const adverse = disclosures(view)[2]!
    expect(adverse.get('summary').text()).toBe('Ver condiciones')
    expect(adverse.get('[data-principal]').text()).toContain('Condición limitante principal: precipitación, 4,5 mm')
    expect(indicatorText(adverse, 'temperature')).toContain('la fuente no ofreció el dato')
    expect(adverse.get('[data-snow]').text()).toContain('cota de nieve de 900 m')
  })

  it('opens one disclosure locally, without a request, a focus move or closing another', async () => {
    fetchSpy.mockResolvedValue(evaluated(CATEGORIES))
    const view = mountConsultation()
    await confirm(view)
    await openAll(view)
    const second = disclosures(view)[1]!
    const summary = second.get<HTMLElement>('summary')

    summary.element.focus()
    second.element.open = false
    await flushPromises()

    expect(openStates(view)).toEqual([true, false, true, true])
    expect(document.activeElement).toBe(summary.element)
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it('closes every disclosure when another day is chosen and when its day returns', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([
      window('2026-10-21T10:00:00Z', 2, 'favorable'),
      window('2026-10-22T10:00:00Z', 2, 'favorable'),
    ])))
    const view = mountConsultation()
    await confirm(view)
    await openAll(view)

    await view.get('#location-day').setValue('2026-10-22')
    expect(openStates(view)).toEqual([false])
    await openAll(view)
    await view.get('#location-day').setValue('2026-10-21')

    expect(openStates(view)).toEqual([false])
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it('closes every disclosure of a new duration even when its starts repeat', async () => {
    const candidates = [window('2026-10-21T10:00:00Z', 2, 'favorable'), window('2026-10-21T12:00:00Z', 2, 'favorable')]
    fetchSpy.mockResolvedValueOnce(evaluated(ready(candidates)))
      .mockResolvedValueOnce(evaluated(ready(candidates.map((item) => window(item.start as string, 4, 'favorable'))), A, 4))
    const view = mountConsultation()
    await confirm(view)
    await openAll(view)

    await view.get('#location-duration').setValue('4')
    await flushPromises()

    expect(openStates(view)).toEqual([false, false])
  })

  it('closes every disclosure when another point is confirmed and when the first returns', async () => {
    const candidates = ready([window('2026-10-21T10:00:00Z', 2, 'favorable')])
    fetchSpy.mockResolvedValueOnce(evaluated(candidates)).mockResolvedValueOnce(evaluated(candidates, B))
      .mockResolvedValueOnce(evaluated(candidates))
    const view = mountConsultation()
    await confirm(view)
    await openAll(view)

    await confirm(view, B)
    expect(openStates(view)).toEqual([false])
    await openAll(view)
    await confirm(view, A)

    expect(openStates(view)).toEqual([false])
  })

  it('keeps disclosures open while the fields are edited or an invalid point is rejected', async () => {
    fetchSpy.mockResolvedValue(evaluated(CATEGORIES))
    const view = mountConsultation()
    await confirm(view)
    await openAll(view)

    await view.get('#location-latitude').setValue('43,1')
    await view.get('#location-longitude').setValue('norte')
    await view.get('form').trigger('submit')
    await flushPromises()

    expect(openStates(view)).toEqual([true, true, true, true])
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it('shows no condition evidence for a response with malformed evidence', async () => {
    const outsidePoint = window('2026-10-21T12:00:00Z', 2, 'mixed', { limitingCondition: { ...WIND, pointOrder: 2 } })
    fetchSpy.mockResolvedValue(evaluated(ready([window('2026-10-21T10:00:00Z', 2, 'favorable'), outsidePoint])))
    const view = mountConsultation()

    await confirm(view)

    expect(view.get('[role="status"]').text()).toBe('Non foi posible interpretar a resposta do servizo. Téntao de novo.')
    expect(view.findAll('details')).toHaveLength(0)
  })
})
