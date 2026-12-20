import { flushPromises, mount, type DOMWrapper, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import type { Locale } from '../app/i18n/messages'

const A = { latitude: 42.8806, longitude: -8.5457 }
const B = { latitude: 43.3623, longitude: -8.4115 }
const QUERIED = { latitude: 42.88, longitude: -8.55 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 40_320, warnings: [] }

type Fields = Record<string, unknown>

function window(start: string): Fields {
  const end = new Date(Date.parse(start) + 2 * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight']
    .map((indicator) => ({ indicator, category: 'favorable', absences: [] }))
  return { start, end, category: 'favorable', indicators, snowAbsences: [], snowReadings: [], warnings: [] }
}

function ready(effectivePoints: Fields[]): Fields {
  return {
    status: 'ready',
    policyVersion: 'hiking-2026-10',
    forecast: RUN,
    point: { forecastCoordinate: QUERIED, effectivePoints },
    candidates: [window('2026-10-21T10:00:00Z')],
  }
}

function evaluated(evaluation: Fields, selected = A): Response {
  const body = { selected, durationHours: 2, consultedAt: '2026-10-21T09:12:00Z', evaluation }
  return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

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

async function consulted(evaluation: Fields, locale: Locale = 'gl'): Promise<VueWrapper> {
  fetchSpy.mockResolvedValueOnce(evaluated(evaluation))
  wrapper = mount(LocationConsultation, { props: { locale }, attachTo: document.body })
  await confirm(wrapper, A)
  return wrapper
}

async function confirm(view: VueWrapper, point: typeof A) {
  await view.get('#location-latitude').setValue(String(point.latitude))
  await view.get('#location-longitude').setValue(String(point.longitude))
  await view.get('[data-coordinate-form]').trigger('submit')
  await flushPromises()
}

const provenance = (view: VueWrapper) => view.find('[data-provenance]')
// A key-value pair read as "key: value", the way it is announced as a term and its description.
const pair = (entry: DOMWrapper<Element>) => `${entry.get('dt').text()}: ${entry.get('dd').text()}`
const effectiveLines = (view: VueWrapper) => view.findAll('[data-provenance-effective]').map(pair)

describe('LocationConsultation forecast provenance', () => {
  it('distinguishes the selected, queried and per-variable effective coordinates', async () => {
    const view = await consulted(ready([
      { variable: 'air_temperature', coordinate: { latitude: 42.881, longitude: -8.549 } },
      { variable: 'wind_speed', coordinate: { latitude: 42.876, longitude: -8.553 } },
    ]))

    const section = provenance(view)
    expect(section.get('h3').text()).toBe('Procedencia xeográfica da predición')
    expect(pair(section.get('[data-provenance-selected]'))).toBe('Punto escollido: latitude 42.8806, lonxitude -8.5457')
    expect(pair(section.get('[data-provenance-queried]'))).toBe('Punto consultado na predición: latitude 42.88, lonxitude -8.55')
    expect(section.findAll('dd').every((value) => value.classes('tabular-nums'))).toBe(true)
    expect(effectiveLines(view)).toEqual([
      'Temperatura do aire: latitude 42.881, lonxitude -8.549',
      'Velocidade do vento: latitude 42.876, lonxitude -8.553',
    ])
  })

  it('names the effective list for assistive technology', async () => {
    const view = await consulted(ready([{ variable: 'snow_level', coordinate: QUERIED }]))

    const list = view.get('[data-provenance] dl[aria-labelledby]')
    expect(view.get(`#${list.attributes('aria-labelledby')}`).text())
      .toBe('Coordenadas que usou a predición para cada variable')
  })

  it('labels every contract variable in Spanish and keeps an equal coordinate explicit', async () => {
    const view = await consulted(ready([
      { variable: 'air_temperature', coordinate: QUERIED },
      { variable: 'hourly_precipitation', coordinate: QUERIED },
      { variable: 'wind_speed', coordinate: QUERIED },
      { variable: 'wind_direction', coordinate: QUERIED },
      { variable: 'snow_level', coordinate: QUERIED },
    ]), 'es')

    expect(pair(provenance(view).get('[data-provenance-queried]')))
      .toBe('Punto consultado en la predicción: latitud 42.88, longitud -8.55')
    expect(effectiveLines(view)).toEqual([
      'Temperatura del aire: latitud 42.88, longitud -8.55',
      'Precipitación en una hora: latitud 42.88, longitud -8.55',
      'Velocidad del viento: latitud 42.88, longitud -8.55',
      'Dirección del viento: latitud 42.88, longitud -8.55',
      'Cota de nieve: latitud 42.88, longitud -8.55',
    ])
  })

  it('shows an adjusted coordinate unchanged even when it may lie outside Galicia', async () => {
    const view = await consulted(ready([{ variable: 'hourly_precipitation', coordinate: { latitude: 42.9, longitude: -9.4 } }]))

    expect(effectiveLines(view)).toEqual(['Precipitación nunha hora: latitude 42.9, lonxitude -9.4'])
    expect(provenance(view).text()).toContain('mesmo fóra de Galicia')
  })

  it('says when the forecast supplied no effective coordinate, without inventing one', async () => {
    const view = await consulted(ready([]))

    expect(effectiveLines(view)).toEqual([])
    expect(provenance(view).find('dl[aria-labelledby]').exists()).toBe(false)
    expect(provenance(view).text()).toContain('A predición non indicou a coordenada efectiva de ningunha variable.')
  })

  it.each(['gl', 'es'] as const)('explains the 500 m cell and the point-only interpretation in a closed %s disclosure', async (locale) => {
    const view = await consulted(ready([]), locale)

    const notes = provenance(view).get('details')
    expect((notes.element as HTMLDetailsElement).open).toBe(false)
    expect(notes.get('summary').text()).toBe(locale === 'gl' ? 'Como se obteñen estas coordenadas' : 'Cómo se obtienen estas coordenadas')
    const text = notes.text()
    expect(text).toContain('500 m')
    expect(text).toContain('354 m')
    expect(text).toContain(locale === 'gl' ? 'non a toda a zona' : 'no a toda la zona')
  })

  it('keeps the run and consultation lines apart from the provenance', async () => {
    const view = await consulted(ready([]))

    const context = view.get('[data-consultation-context]')
    const lines = context.findAll(':scope > p').map((line) => line.text())
    expect(lines).toEqual([expect.stringMatching(/^Consulta feita o /)])
    const details = context.get<HTMLDetailsElement>(':scope > details')
    expect(details.element.open).toBe(false)
    expect(details.get('summary').text()).toBe('Predición e coordenadas do modelo')
    expect(details.get('p').text()).toMatch(/^Predición WRF 1km da execución do /)
    expect(provenance(view).text()).not.toMatch(/Consulta feita|execución do/)
  })

  it('presents the point of an outcome without candidates', async () => {
    const view = await consulted({ ...ready([]), status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', candidates: [] })

    expect(provenance(view).get('[data-provenance-queried]').text()).toContain('latitude 42.88')
  })

  it.each([
    ['a temporary failure', { status: 'temporary_failure' }],
    ['no usable run', { status: 'no_forecast', reason: 'no_usable_run' }],
  ])('presents no provenance for %s', async (_, evaluation) => {
    const view = await consulted(evaluation)

    expect(view.find('[data-consultation-context]').exists()).toBe(true)
    expect(provenance(view).exists()).toBe(false)
  })

  it('clears the previous point provenance while another point loads, without a further request', async () => {
    const view = await consulted(ready([]))
    fetchSpy.mockImplementationOnce(() => new Promise(() => {}))

    await confirm(view, B)

    expect(provenance(view).exists()).toBe(false)
    expect(fetchSpy).toHaveBeenCalledTimes(2)
  })
})
