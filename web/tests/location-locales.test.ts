import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Locale } from '../app/i18n/messages'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import { locationMessages } from '../app/locationexperience/messages'

const SELECTED = { latitude: 42.8806, longitude: -8.5457 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 40_320, warnings: [] }
const POINT = { forecastCoordinate: { latitude: 42.88, longitude: -8.55 }, effectivePoints: [] }
const RUN_BEARING = { policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT, candidates: [] }

type Fields = Record<string, unknown>

function window(start: string, category: string, limitingCondition?: Fields, hours = 2): Fields {
  const end = new Date(Date.parse(start) + hours * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => ({ indicator, category, absences: [] }))
  return { start, end, category, indicators, snowAbsences: [], snowReadings: [], warnings: [], limitingCondition }
}

function limit(indicator: string, category: string): Fields {
  return { indicator, category, pointOrder: 1, instant: '2026-10-21T11:00:00Z', value: 40 }
}

function ready(candidates: Fields[], forecast: Fields = RUN): Fields {
  return { status: 'ready', policyVersion: 'hiking-2026-10', forecast, point: POINT, candidates }
}

function evaluated(evaluation: Fields, durationHours = 2): Response {
  const body = { selected: SELECTED, durationHours, consultedAt: '2026-10-21T09:12:00Z', evaluation }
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
  vi.useRealTimers()
})

function mountConsultation(locale?: Locale): VueWrapper {
  wrapper = mount(LocationConsultation, { attachTo: document.body, props: locale === undefined ? {} : { locale } })
  return wrapper
}

async function confirm(view: VueWrapper, latitude = '42,8806', longitude = '-8,5457') {
  await view.get('#location-latitude').setValue(latitude)
  await view.get('#location-longitude').setValue(longitude)
  await view.get('form').trigger('submit')
  await flushPromises()
}

const status = (view: VueWrapper) => view.get('[role="status"]').text()
const rows = (view: VueWrapper) => view.findAll('ol li').map((row) => row.text().replace(/\s+/g, ' '))
const errorText = (view: VueWrapper, axis: string) => view.find(`#location-${axis}-error`).text()

/** Every string leaf as `path -> sorted placeholders`, so gl and es can be compared structurally. */
function placeholderShape(node: unknown, path = ''): Record<string, string> {
  if (typeof node === 'string') {
    return { [path]: [...node.matchAll(/\{(\w+)\}/g)].map((match) => match[1]).sort().join(',') }
  }
  return Object.assign({}, ...Object.entries(node as object).map(([key, value]) => placeholderShape(value, `${path}.${key}`)))
}

describe('location resources', () => {
  it('give Spanish exactly the Galician keys and interpolation placeholders', () => {
    expect(Object.keys(locationMessages).sort()).toEqual(['es', 'gl'])
    expect(placeholderShape(locationMessages.es)).toEqual(placeholderShape(locationMessages.gl))
  })

  it('translate every Spanish string rather than repeating the Galician one', () => {
    const galician = placeholderShape(locationMessages.gl)
    const repeated = Object.keys(galician).filter((path) => {
      const read = (messages: object) => path.split('.').slice(1).reduce<unknown>((node, key) => (node as Fields)[key], messages)
      return read(locationMessages.es) === read(locationMessages.gl)
    })
    // These phrases are spelled identically in both languages.
    expect(repeated.sort()).toEqual(['.consultation.duration.option', '.consultation.heading', '.consultation.retry', '.navigation.routes'])
  })
})

describe('LocationConsultation locale', () => {
  it.each([
    ['omitted', undefined],
    ['Galician', 'gl' as const],
  ])('presents Galician when the locale is %s', (_, locale) => {
    const view = mountConsultation(locale)

    expect(view.get('h2').text()).toBe('Consultar un punto')
    expect(view.get('label[for="location-latitude"]').text()).toBe('Latitude')
    expect(view.get('button[type="submit"]').text()).toBe('Consultar o punto')
  })

  it('labels the Spanish fields, hints, durations and confirmation', () => {
    const view = mountConsultation('es')

    expect(view.get('h2').text()).toBe('Consultar un punto')
    expect(view.get('label[for="location-latitude"]').text()).toBe('Latitud')
    expect(view.get('#location-latitude-hint').text()).toBe('Grados decimales WGS 84, por ejemplo 42,8806.')
    expect(view.get('label[for="location-longitude"]').text()).toBe('Longitud')
    expect(view.get('#location-longitude-hint').text()).toBe('Grados decimales WGS 84, por ejemplo -8,5457.')
    expect(view.get('label[for="location-duration"]').text()).toBe('Duración de las ventanas')
    expect(view.findAll('option').map((option) => option.text())).toEqual(['2 horas', '4 horas', '6 horas'])
    expect(view.get('button[type="submit"]').text()).toBe('Consultar el punto')
    expect(status(view)).toBe('')
  })

  it.each([
    ['', '-8,5457', 'latitude', 'Escribe la latitud.'],
    ['42°52\'', '-8,5457', 'latitude', 'Escribe grados decimales con una coma o un punto, sin grados, minutos ni segundos.'],
    ['91', '-8,5457', 'latitude', 'La latitud debe estar entre -90 y 90.'],
    ['42,8806', '', 'longitude', 'Escribe la longitud.'],
    ['42,8806', '8 W', 'longitude', 'Escribe grados decimales con una coma o un punto, sin grados, minutos ni segundos.'],
    ['42,8806', '-181', 'longitude', 'La longitud debe estar entre -180 y 180.'],
  ])('describes Spanish field error for %j, %j without a request', async (latitude, longitude, axis, message) => {
    const view = mountConsultation('es')

    await confirm(view, latitude, longitude)

    expect(errorText(view, axis)).toBe(message)
    expect(view.get(`#location-${axis}`).attributes('aria-describedby')).toBe(`location-${axis}-hint location-${axis}-error`)
    expect(document.activeElement).toBe(view.get(`#location-${axis}`).element)
    expect(status(view)).toBe('Revisa los campos marcados.')
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it.each([
    ['gl' as const, 2], ['es' as const, 2],
    ['gl' as const, 4], ['es' as const, 4],
    ['gl' as const, 6], ['es' as const, 6],
  ])('sends the same %s body for a %i-hour consultation', async (locale, hours) => {
    fetchSpy.mockResolvedValue(evaluated({ status: 'temporary_failure' }, hours))
    const view = mountConsultation(locale)
    await view.get('#location-duration').setValue(String(hours))

    await confirm(view)

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    expect(await fetchSpy.mock.calls[0]![0].json()).toEqual({ ...SELECTED, durationHours: hours })
  })

  it('announces Spanish loading for the confirmed point without moving focus', async () => {
    fetchSpy.mockImplementation(() => new Promise(() => {}))
    const view = mountConsultation('es')
    const submit = view.get('button[type="submit"]').element as HTMLButtonElement
    submit.focus()

    await confirm(view)

    expect(status(view)).toBe('Consultando la valoración meteorológica del punto.')
    expect(view.get('[data-confirmed-point]').text()).toBe('Punto consultado: latitud 42.8806, longitud -8.5457')
    expect(document.activeElement).toBe(submit)
  })

  it.each([
    ['no usable run', () => evaluated({ status: 'no_forecast', reason: 'no_usable_run' }), 'No hay ninguna ejecución de la predicción disponible para este punto, por lo que no se ofrecen ventanas candidatas.', false],
    ['no horizon', () => evaluated({ status: 'no_forecast', reason: 'no_horizon', ...RUN_BEARING }), 'La predicción disponible ya no cubre ninguna hora futura, por lo que no se ofrecen ventanas candidatas.', false],
    ['an insufficient horizon', () => evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...RUN_BEARING }), 'El horizonte de la predicción disponible no cubre una ventana completa de 2 horas, por lo que no se ofrecen ventanas candidatas.', false],
    ['a temporary failure', () => evaluated({ status: 'temporary_failure' }), 'No ha sido posible valorar la predicción en este momento. Inténtalo de nuevo.', true],
    ['a point outside Galicia', () => refused(422, 'outside_galicia'), 'El punto está fuera de Galicia. Sae Fora solo valora puntos situados en Galicia.', false],
    ['unavailable eligibility', () => refused(503, 'eligibility_unavailable'), 'No ha sido posible comprobar si el punto está en Galicia. Inténtalo de nuevo.', true],
    ['a busy service', () => refused(503, 'busy'), 'El servicio está ocupado en este momento. Inténtalo de nuevo en unos segundos.', true],
    ['a rejected request', () => refused(400, 'invalid_request'), 'El servicio no ha aceptado la consulta.', false],
    ['an unexpected response', () => new Response('nope', { status: 500 }), 'No ha sido posible interpretar la respuesta del servicio. Inténtalo de nuevo.', true],
    ['a network error', () => { throw new TypeError('offline') }, 'No ha sido posible conectar con el servicio. Inténtalo de nuevo.', true],
  ])('announces %s in Spanish, without windows', async (_, response, message, retryable) => {
    fetchSpy.mockImplementation(async () => response())
    const view = mountConsultation('es')

    await confirm(view)

    expect(status(view)).toBe(message)
    expect(view.find('ol').exists()).toBe(false)
    expect(view.find('[data-retry]').exists()).toBe(retryable)
    if (retryable) {
      expect(view.get('[data-retry]').text()).toBe('Reintentar')
    }
  })

  it('announces a Spanish timeout and keeps the retry focused while it loads', async () => {
    vi.useFakeTimers()
    fetchSpy.mockImplementation((request) => new Promise((_, reject) => {
      request.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
    }))
    const view = mountConsultation('es')
    await confirm(view)

    await vi.advanceTimersByTimeAsync(10_000)
    expect(status(view)).toBe('El servicio ha tardado demasiado en responder. Inténtalo de nuevo.')
    const retry = view.get('[data-retry]').element as HTMLButtonElement
    retry.focus()
    await view.get('[data-retry]').trigger('click')

    expect(status(view)).toBe('Consultando la valoración meteorológica del punto.')
    expect(document.activeElement).toBe(retry)
    expect(await fetchSpy.mock.calls[1]![0].json()).toEqual({ ...SELECTED, durationHours: 2 })
  })

  it('lists Spanish categories and only the supplied limiters in Europe/Madrid time', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([
      window('2026-10-21T10:00:00Z', 'favorable'),
      window('2026-10-21T11:00:00Z', 'mixed', limit('wind', 'mixed')),
      window('2026-10-21T12:00:00Z', 'unfavorable', limit('precipitation', 'unfavorable')),
      window('2026-10-21T13:00:00Z', 'incomplete'),
      window('2026-10-21T14:00:00Z', 'unfavorable', limit('temperature', 'unfavorable')),
      window('2026-10-21T15:00:00Z', 'mixed', { ...limit('daylight', 'mixed'), sunrise: '2026-10-21T07:05:00Z', sunset: '2026-10-21T17:40:00Z' }),
    ])))
    const view = mountConsultation('es')

    await confirm(view)

    expect(status(view)).toBe('Valoración cargada: 6 ventanas candidatas.')
    expect(view.get('#candidates-heading').text()).toBe('Ventanas candidatas de 2 horas')
    expect(rows(view)).toEqual([
      'miércoles, 21/10/2026, 12:00 (UTC+02:00) – 14:00 (UTC+02:00): Favorable.',
      'miércoles, 21/10/2026, 13:00 (UTC+02:00) – 15:00 (UTC+02:00): Mixta. Condición limitante principal: viento.',
      'miércoles, 21/10/2026, 14:00 (UTC+02:00) – 16:00 (UTC+02:00): Desfavorable. Condición limitante principal: precipitación.',
      'miércoles, 21/10/2026, 15:00 (UTC+02:00) – 17:00 (UTC+02:00): Valoración incompleta: faltan datos necesarios y no se asigna categoría.',
      'miércoles, 21/10/2026, 16:00 (UTC+02:00) – 18:00 (UTC+02:00): Desfavorable. Condición limitante principal: temperatura.',
      'miércoles, 21/10/2026, 17:00 (UTC+02:00) – 19:00 (UTC+02:00): Mixta. Condición limitante principal: luz diurna.',
    ])
  })

  it('announces one Spanish candidate in the singular', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([window('2026-10-21T10:00:00Z', 'favorable')])))
    const view = mountConsultation('es')

    await confirm(view)

    expect(status(view)).toBe('Valoración cargada: 1 ventana candidata.')
  })

  it('explains in Spanish that no candidate is favourable while listing them all', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([
      window('2026-10-21T10:00:00Z', 'unfavorable', limit('wind', 'unfavorable')),
      window('2026-10-21T11:00:00Z', 'incomplete'),
    ])))
    const view = mountConsultation('es')

    await confirm(view)

    expect(status(view)).toBe('Ninguna ventana candidata tiene una valoración favorable; se muestran todas con su categoría.')
    expect(rows(view)).toHaveLength(2)
  })

  it('shows the Spanish consultation time, literal run identity, age and stale-run notice', async () => {
    const run = { ...RUN, warnings: [{ code: 'stale_run', ageSeconds: 40_320 }] }
    fetchSpy.mockResolvedValue(evaluated(ready([window('2026-10-21T10:00:00Z', 'favorable')], run)))
    const view = mountConsultation('es')

    await confirm(view)

    const context = view.get('[data-consultation-context]').text()
    expect(context).toContain('Consulta realizada el miércoles, 21/10/2026, 11:12 (UTC+02:00).')
    expect(context).toContain('Predicción WRF 1km de la ejecución del miércoles, 21/10/2026, 02:00 (UTC+02:00), con 11 h de antigüedad.')
    expect(context).toContain('Esta ejecución es antigua: debería existir una más reciente.')
  })

  it('names Spanish weekdays across midnight and tells repeated autumn wall times apart by offset', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([
      window('2026-10-24T21:00:00Z', 'favorable'),
      window('2026-10-25T00:00:00Z', 'favorable'),
      window('2026-10-25T01:00:00Z', 'favorable'),
    ])))
    const view = mountConsultation('es')

    await confirm(view)

    expect(rows(view)).toEqual([
      'sábado, 24/10/2026, 23:00 (UTC+02:00) – domingo, 25/10/2026, 01:00 (UTC+02:00): Favorable.',
      'domingo, 25/10/2026, 02:00 (UTC+02:00) – 03:00 (UTC+01:00): Favorable.',
      'domingo, 25/10/2026, 02:00 (UTC+01:00) – 04:00 (UTC+01:00): Favorable.',
    ])
  })

  it.each([4, 6])('presents a Spanish %i-hour heading and horizon text', async (hours) => {
    fetchSpy.mockResolvedValueOnce(evaluated(ready([window('2026-10-21T10:00:00Z', 'favorable', undefined, hours)]), hours))
    fetchSpy.mockResolvedValueOnce(evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...RUN_BEARING }, hours))
    const view = mountConsultation('es')
    await view.get('#location-duration').setValue(String(hours))

    await confirm(view)
    expect(view.get('#candidates-heading').text()).toBe(`Ventanas candidatas de ${hours} horas`)
    await confirm(view)

    expect(status(view)).toBe(`El horizonte de la predicción disponible no cubre una ventana completa de ${hours} horas, por lo que no se ofrecen ventanas candidatas.`)
  })
})
