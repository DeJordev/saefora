import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import type { Locale } from '../app/i18n/messages'
import GalicianLocationEntryPage from '../app/pages/localizacions/index.vue'
import SpanishLocationEntryPage from '../app/pages/es/localizaciones/index.vue'

const A = { latitude: 42.8806, longitude: -8.5457 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 40_320, warnings: [] }
const POINT = { forecastCoordinate: { latitude: 42.88, longitude: -8.55 }, effectivePoints: [] }

type Fields = Record<string, unknown>

function window(start: string): Fields {
  const end = new Date(Date.parse(start) + 2 * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight']
    .map((indicator) => ({ indicator, category: 'favorable', absences: [] }))
  return { start, end, category: 'favorable', indicators, snowAbsences: [], snowReadings: [], warnings: [] }
}

function ready(policyVersion: string): Fields {
  return { status: 'ready', policyVersion, forecast: RUN, point: POINT, candidates: [window('2026-10-21T10:00:00Z')] }
}

function noHorizon(policyVersion: string): Fields {
  return { status: 'no_forecast', reason: 'no_horizon', policyVersion, forecast: RUN, point: POINT, candidates: [] }
}

function insufficientHorizon(policyVersion: string): Fields {
  return {
    status: 'insufficient_horizon',
    reason: 'horizon_shorter_than_duration',
    policyVersion,
    forecast: RUN,
    point: POINT,
    candidates: [],
  }
}

function evaluated(evaluation: Fields): Response {
  const body = { selected: A, durationHours: 2, consultedAt: '2026-10-21T09:12:00Z', evaluation }
  return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

function refused(status: number, code: string): Response {
  return new Response(JSON.stringify({ code }), { status, headers: { 'Content-Type': 'application/json' } })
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

async function consulted(response: Response, locale: Locale = 'gl'): Promise<VueWrapper> {
  fetchSpy.mockResolvedValueOnce(response)
  wrapper = mount(LocationConsultation, { props: { locale }, attachTo: document.body })
  await confirm(wrapper)
  return wrapper
}

async function confirm(view: VueWrapper) {
  await view.get('#location-latitude').setValue(String(A.latitude))
  await view.get('#location-longitude').setValue(String(A.longitude))
  await view.get('[data-coordinate-form]').trigger('submit')
  await flushPromises()
}

const methodology = (view: VueWrapper) => view.find('[data-methodology]')
const identity = (view: VueWrapper) => view.get('[data-methodology-identity]').text()
const rows = (view: VueWrapper) => view.findAll('[data-methodology] tbody tr')
  .map((row) => row.findAll('th, td').map((cell) => cell.text()))

describe('LocationConsultation applied methodology', () => {
  it('names the applied policy outside an initially closed disclosure of its known Galician limits', async () => {
    const view = await consulted(evaluated(ready('hiking-v1')))

    const section = methodology(view)
    expect(section.get('h3').text()).toBe('Política de valoración desta consulta')
    expect(identity(view)).toBe('Esta valoración aplicou a política hiking-v1.')
    expect(section.get('[data-methodology-identity]').element.closest('details')).toBeNull()
    const details = section.get('details')
    expect((details.element as HTMLDetailsElement).open).toBe(false)
    expect(details.get('summary').text()).toBe('Como valoramos as condicións')
    expect(details.get('caption').text()).toBe('Límites da política hiking-v1. Os límites inferiores de cada tramo inclúense.')
    expect(details.findAll('thead th').map((cell) => cell.text()))
      .toEqual(['Indicador', 'Favorable', 'Mixta', 'Desfavorable'])
    expect(rows(view)).toEqual([
      ['Precipitación da hora anterior', '< 0,2 mm', '≥ 0,2 e < 2 mm', '≥ 2 mm'],
      ['Vento medio', '< 20 km/h', '≥ 20 e < 35 km/h', '≥ 35 km/h'],
      ['Temperatura do aire', '≥ 5 e < 25 °C', '≥ 0 e < 5 °C, ou ≥ 25 e < 30 °C', '< 0 ou ≥ 30 °C'],
      [
        'Luz diúrna',
        'Toda a xanela entre a saída e a posta do sol, extremos incluídos',
        'Noutro caso, dentro dos 30 minutos anteriores á saída ou posteriores á posta do sol',
        'Fóra desas marxes, ou se a xanela alcanza a seguinte data UTC',
      ],
    ])
    const prose = details.text()
    expect(prose).toContain('multiplícase por 3,6 e redondéase a 0,1 km/h')
    expect(prose).toContain('Valórase un único punto durante toda a xanela, sen supoñer cando se chega a el nin percorrer ningunha ruta.')
    expect(prose).toContain('A precipitación describe a hora anterior, polo que se examina desde unha hora despois do inicio ata o final.')
    expect(prose).toContain('nesta orde: desfavorable, incompleta, mixta e favorable')
    expect(prose).toContain('Un dato que falta non se trata como cero nin como mal tempo.')
    expect(prose).not.toContain('ruta ou a actividade')
    expect(prose).not.toContain('revisión do acceso')
  })

  it('explains the same known limits in Spanish', async () => {
    const view = await consulted(evaluated(ready('hiking-v1')), 'es')

    expect(methodology(view).get('h3').text()).toBe('Política de valoración de esta consulta')
    expect(identity(view)).toBe('Esta valoración aplicó la política hiking-v1.')
    expect(methodology(view).get('summary').text()).toBe('Cómo valoramos las condiciones')
    expect(rows(view)[1]).toEqual(['Viento medio', '< 20 km/h', '≥ 20 y < 35 km/h', '≥ 35 km/h'])
    expect(methodology(view).get('details').text())
      .toContain('Se valora un único punto durante toda la ventana, sin suponer cuándo se llega a él ni recorrer ninguna ruta.')
  })

  it.each([
    ['an unknown version', 'hiking-2026-10'],
    ['a case-different version', 'Hiking-V1'],
    ['an HTML-looking version with replacement patterns', '<b>$&</b> $1 {version}'],
  ])('keeps %s literal without any hiking-v1 criteria', async (_case, version) => {
    const view = await consulted(evaluated(ready(version)))

    const section = methodology(view)
    expect(identity(view)).toBe(`Esta valoración aplicou a política ${version}. Os seus criterios non están dispoñibles nesta páxina.`)
    expect(section.find('b').exists()).toBe(false)
    expect(section.find('details').exists()).toBe(false)
    expect(section.find('table').exists()).toBe(false)
    expect(section.text()).not.toContain('km/h')
  })

  it.each([
    ['no horizon', noHorizon],
    ['an insufficient horizon', insufficientHorizon],
  ])('names the applied policy of a run-bearing outcome with %s', async (_case, outcome) => {
    const view = await consulted(evaluated(outcome('hiking-v1')))

    expect(identity(view)).toBe('Esta valoración aplicou a política hiking-v1.')
    expect(methodology(view).find('table').exists()).toBe(true)
  })

  it.each([
    ['a runless outcome', () => evaluated({ status: 'no_forecast', reason: 'no_usable_run' })],
    ['a temporary failure', () => evaluated({ status: 'temporary_failure' })],
    ['a refused point', () => refused(422, 'outside_galicia')],
    ['an unreadable response', () => new Response('nope', { status: 500 })],
  ])('claims no applied policy for %s', async (_case, response) => {
    const view = await consulted(response())

    expect(methodology(view).exists()).toBe(false)
    expect(view.text()).not.toContain('aplicou a política')
  })

  it('claims no applied policy while a consultation loads', async () => {
    fetchSpy.mockReturnValueOnce(new Promise<Response>(() => {}))
    wrapper = mount(LocationConsultation, { attachTo: document.body })
    await confirm(wrapper)

    expect(methodology(wrapper).exists()).toBe(false)
  })

  it('keeps the limits in a labelled keyboard-scrollable region', async () => {
    const view = await consulted(evaluated(ready('hiking-v1')))

    const region = methodology(view).get('[role="region"]')
    expect(region.attributes('tabindex')).toBe('0')
    const caption = methodology(view).get('caption')
    expect(region.attributes('aria-labelledby')).toBe(caption.attributes('id'))
    expect(region.element.contains(methodology(view).get('table').element)).toBe(true)
  })

  it('opens and closes without a request, a status change or a focus move', async () => {
    const view = await consulted(evaluated(ready('hiking-v1')))
    const status = view.get('[data-consultation-status]').text()
    const summary = methodology(view).get('summary')
    ;(summary.element as HTMLElement).focus()
    const details = methodology(view).get('details').element as HTMLDetailsElement

    details.open = true
    details.dispatchEvent(new Event('toggle'))
    await flushPromises()
    details.open = false
    details.dispatchEvent(new Event('toggle'))
    await flushPromises()

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    expect(view.get('[data-consultation-status]').text()).toBe(status)
    expect(document.activeElement).toBe(summary.element)
  })

  it('keeps an existing provenance and the consultation and run times apart from the policy', async () => {
    const view = await consulted(evaluated(ready('hiking-v1')))

    const context = view.get('[data-consultation-context]')
    expect(context.find('[data-provenance]').exists()).toBe(true)
    expect(context.find('[data-provenance] [data-methodology]').exists()).toBe(false)
    const children = Array.from(context.element.children)
    expect(children.indexOf(context.get('[data-methodology]').element))
      .toBeGreaterThan(children.indexOf(context.get('[data-provenance]').element))
    expect(methodology(view).text()).not.toContain('Consulta feita')
    expect(methodology(view).text()).not.toContain('da execución do')
  })
})

describe('location entry essential limitations', () => {
  const runtimeConfig = { public: { routeMapStyleUrl: 'https://map-style.example/location.json' } }

  beforeEach(() => {
    vi.stubGlobal('useHead', () => {})
    vi.stubGlobal('useRuntimeConfig', () => runtimeConfig)
  })

  it.each([
    [GalicianLocationEntryPage, 'Tampouco indica ningunha ruta nin garante que se poida acceder ao lugar.'],
    [SpanishLocationEntryPage, 'Tampoco indica ninguna ruta ni garantiza que se pueda acceder al lugar.'],
  ])('states route and access limits outside the consultation', (page, limit) => {
    wrapper = mount(page, { global: { stubs: { ClientOnly: true } } })

    expect(wrapper.get('main').text()).toContain(limit)
  })
})
