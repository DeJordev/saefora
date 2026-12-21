import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'

const SELECTED = { latitude: 42.8806, longitude: -8.5457 }
const OTHER = { latitude: 43.3623, longitude: -8.4115 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 40_320, warnings: [] }
const POINT = { forecastCoordinate: { latitude: 42.88, longitude: -8.55 }, effectivePoints: [] }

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

const RUN_BEARING = { policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT, candidates: [] }

function evaluated(evaluation: Fields, selected = SELECTED, durationHours = 2): Response {
  const body = { selected, durationHours, consultedAt: '2026-10-21T09:12:00Z', evaluation }
  return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

function refused(status: number, code: string): Response {
  return new Response(JSON.stringify({ code }), { status, headers: { 'Content-Type': 'application/json' } })
}

const MIXED_DAY = ready([
  window('2026-10-21T10:00:00Z', 'favorable'),
  window('2026-10-21T11:00:00Z', 'mixed', limit('wind', 'mixed')),
  window('2026-10-21T12:00:00Z', 'unfavorable', limit('precipitation', 'unfavorable')),
  window('2026-10-21T13:00:00Z', 'incomplete'),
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

function mountConsultation(): VueWrapper {
  wrapper = mount(LocationConsultation, { attachTo: document.body })
  return wrapper
}

async function confirm(view: VueWrapper, latitude: string, longitude: string) {
  await view.get('#location-latitude').setValue(latitude)
  await view.get('#location-longitude').setValue(longitude)
  await view.get('[data-coordinate-form]').trigger('submit')
  await flushPromises()
}

// Hands each request to the test, which settles it later.
function controlledRequests() {
  const pending: Array<{ request: Request, settle: (response: Response) => void }> = []
  fetchSpy.mockImplementation((request) => new Promise((resolve) => {
    pending.push({ request, settle: resolve })
  }))
  return pending
}

const status = (view: VueWrapper) => view.get('[data-consultation-status]').text()
const candidateRow = '#candidates-heading ~ [data-candidate-master-detail] ol > li > button'
/** A row's visible summary, excluding any nested condition disclosure. */
const summaryText = (row: Element) => (row.textContent ?? '').trim()
const rows = (view: VueWrapper) => view.findAll(candidateRow).map((row) => summaryText(row.element))

describe('LocationConsultation form', () => {
  it('labels both WGS 84 fields with examples, offers the window duration and asks for no altitude', () => {
    const view = mountConsultation()

    for (const [id, label, example] of [['location-latitude', 'Latitude', '42,8806'], ['location-longitude', 'Lonxitude', '-8,5457']]) {
      const input = view.get(`#${id}`)
      expect(view.get(`label[for="${id}"]`).text()).toBe(label)
      const hint = view.get(`#${input.attributes('aria-describedby')}`)
      expect(hint.text()).toContain('WGS 84')
      expect(hint.text()).toContain(example)
    }
    expect(view.get('label[for="location-duration"]').text()).toBe('Duración das xanelas')
    expect(view.text().toLowerCase()).not.toContain('altitude')
    expect(view.findAll('[data-coordinate-form] input')).toHaveLength(2)
  })

  it('requests nothing on mount or while typing', async () => {
    const view = mountConsultation()

    await view.get('#location-latitude').setValue('42,88')
    await view.get('#location-longitude').setValue('-8,54')
    await flushPromises()

    expect(fetchSpy).not.toHaveBeenCalled()
    expect(status(view)).toBe('')
  })

  it('rejects invalid fields without a request, describing each error and focusing the first', async () => {
    const view = mountConsultation()

    await confirm(view, '', '200')

    expect(fetchSpy).not.toHaveBeenCalled()
    const latitude = view.get('#location-latitude')
    const longitude = view.get('#location-longitude')
    expect(latitude.attributes('aria-invalid')).toBe('true')
    expect(longitude.attributes('aria-invalid')).toBe('true')
    expect(document.activeElement).toBe(latitude.element)
    const describedText = (id: string) => view.get(`#${id}`).attributes('aria-describedby')!
      .split(' ').map((ref) => view.get(`#${ref}`).text()).join(' ')
    expect(describedText('location-latitude')).toContain('Escribe a latitude.')
    expect(describedText('location-longitude')).toContain('A lonxitude debe estar entre -180 e 180.')
    expect(status(view)).toBe('Revisa os campos marcados.')
  })

  it('focuses the longitude when only it is malformed and clears errors once valid', async () => {
    const view = mountConsultation()

    await confirm(view, '42,88', '8°32′')
    expect(document.activeElement).toBe(view.get('#location-longitude').element)
    expect(view.get('#location-latitude').attributes('aria-invalid')).toBeUndefined()
    expect(view.text()).toContain('Escribe graos decimais')

    fetchSpy.mockResolvedValue(evaluated(MIXED_DAY))
    await confirm(view, '42,8806', '-8.5457')

    expect(view.get('#location-longitude').attributes('aria-invalid')).toBeUndefined()
    expect(view.text()).not.toContain('Escribe graos decimais')
  })

  it('confirms by form submission with one POST of the parsed point and 2 hours', async () => {
    fetchSpy.mockResolvedValue(evaluated(MIXED_DAY))
    const view = mountConsultation()

    await confirm(view, ' 42,8806 ', '-8.5457')

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    const request = fetchSpy.mock.calls[0]![0]
    expect(request.method).toBe('POST')
    expect(new URL(request.url).search).toBe('')
    expect(await request.json()).toEqual({ ...SELECTED, durationHours: 2 })
  })

  it('keeps the confirmed point visible and distinct from a later edit', async () => {
    fetchSpy.mockResolvedValue(evaluated(MIXED_DAY))
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')

    await view.get('#location-latitude').setValue('43,1')

    expect(view.get('[data-confirmed-point]').text()).toBe('Punto consultado: latitude 42,8806, lonxitude -8,5457')
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })
})

describe('LocationConsultation confirmed point header', () => {
  it('rounds only the header to four localized decimals', async () => {
    const precise = { latitude: 42.84273512360639, longitude: -8.506247397722689 }
    fetchSpy.mockResolvedValue(evaluated(MIXED_DAY, precise))
    const view = mountConsultation()

    await confirm(view, '42,84273512360639', '-8,506247397722689')

    expect(view.get('[data-confirmed-point]').text()).toBe('Punto consultado: latitude 42,8427, lonxitude -8,5062')
    expect(view.find('[data-confirmed-name]').exists()).toBe(false)
    expect(view.get('[data-provenance-selected] dd').text()).toBe('latitude 42.84273512360639, lonxitude -8.506247397722689')
    expect(await fetchSpy.mock.calls[0]![0].json()).toMatchObject(precise)
    expect(location.hash).toContain('lat=42.84273512360639&lon=-8.506247397722689')
  })
})

describe('LocationConsultation summaries', () => {
  it('lists every candidate in Europe/Madrid with its category and only the supplied limiter', async () => {
    fetchSpy.mockResolvedValue(evaluated(MIXED_DAY))
    const view = mountConsultation()

    await confirm(view, '42,8806', '-8,5457')

    expect(rows(view)).toEqual([
      '12:00–14:00 Favorable',
      '13:00–15:00 Mixta Factor limitante: vento',
      '14:00–16:00 Desfavorable Factor limitante: precipitación',
      '15:00–17:00 Valoración incompleta',
    ])
    expect(view.findAll(`${candidateRow} time`).map((time) => time.attributes('datetime')).slice(0, 2))
      .toEqual(['2026-10-21T10:00:00Z', '2026-10-21T12:00:00Z'])
    expect(status(view)).toBe('Valoración cargada: 4 xanelas candidatas en total.')
  })

  it('shows the API consultation time and the run identity and age', async () => {
    fetchSpy.mockResolvedValue(evaluated(MIXED_DAY))
    const view = mountConsultation()

    await confirm(view, '42,8806', '-8,5457')

    const context = view.get('[data-consultation-context]').text()
    expect(context).toContain('Consulta feita o mércores, 21/10/2026, 11:12 (UTC+02:00).')
    expect(context).toContain('Predición WRF 1km da execución do mércores, 21/10/2026, 02:00 (UTC+02:00), con 11 h de antigüidade.')
  })

  it('warns about a stale run without hiding its windows', async () => {
    const stale = { ...RUN, runAgeSeconds: 100_800, warnings: [{ code: 'stale_run', ageSeconds: 100_800 }] }
    fetchSpy.mockResolvedValue(evaluated(ready([window('2026-10-21T10:00:00Z', 'favorable')], stale)))
    const view = mountConsultation()

    await confirm(view, '42,8806', '-8,5457')

    expect(view.text()).toContain('Esta execución é antiga: debería existir unha máis recente.')
    expect(rows(view)).toHaveLength(1)
  })

  it('names the end date across midnight and tells repeated autumn wall times apart by offset', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([
      window('2026-10-24T21:00:00Z', 'favorable'),
      window('2026-10-25T00:00:00Z', 'favorable'),
      window('2026-10-25T01:00:00Z', 'favorable'),
    ])))
    const view = mountConsultation()

    await confirm(view, '42,8806', '-8,5457')

    expect(rows(view)).toEqual(['23:00–01:00 (día seguinte) Favorable'])
    await view.get('#location-day button[data-day-date="2026-10-25"]').trigger('click')
    expect(rows(view)).toEqual([
      '02:00 (UTC+02:00)–03:00 (UTC+01:00) Favorable',
      '02:00 (UTC+01:00)–04:00 (UTC+01:00) Favorable',
    ])
  })

  it('presents an all-unfavourable result as windows, not as an empty result', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([
      window('2026-10-21T10:00:00Z', 'unfavorable', limit('wind', 'unfavorable')),
      window('2026-10-21T11:00:00Z', 'incomplete'),
    ])))
    const view = mountConsultation()

    await confirm(view, '42,8806', '-8,5457')

    expect(rows(view)).toHaveLength(2)
    expect(status(view)).toBe('Non hai tramos favorables. Escolle un día para ver a valoración de cada tramo.')
  })

  it('escapes response text instead of rendering it as markup', async () => {
    const sentinel = '<img src=x onerror="window.injected=1">'
    fetchSpy.mockResolvedValue(evaluated(ready([window('2026-10-21T10:00:00Z', 'favorable')], { ...RUN, model: sentinel })))
    const view = mountConsultation()

    await confirm(view, '42,8806', '-8,5457')

    expect(view.find('img').exists()).toBe(false)
    expect(view.get('[data-consultation-context]').text()).toContain(sentinel)
  })

  it.each([
    ['no usable run', () => evaluated({ status: 'no_forecast', reason: 'no_usable_run' }), 'Aínda non hai predición para este punto. Non podemos valorar os tramos.', false],
    ['no horizon', () => evaluated({ status: 'no_forecast', reason: 'no_horizon', ...RUN_BEARING }), 'A predición só cobre horas que xa pasaron. Non quedan tramos por valorar.', false],
    ['an insufficient horizon', () => evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...RUN_BEARING }), 'A predición non chega para valorar un tramo completo de 2 horas.', false],
    ['a temporary failure', () => evaluated({ status: 'temporary_failure' }), 'Non foi posible valorar a predición neste momento. Téntao de novo.', true],
    ['a point outside Galicia', () => refused(422, 'outside_galicia'), 'O punto está fóra de Galicia. Sae Fora só valora puntos situados en Galicia.', false],
    ['unavailable eligibility', () => refused(503, 'eligibility_unavailable'), 'Non foi posible comprobar se o punto está en Galicia. Téntao de novo.', true],
    ['a busy service', () => refused(503, 'busy'), 'O servizo está ocupado neste momento. Téntao de novo nuns segundos.', true],
    ['a rejected request', () => refused(400, 'invalid_request'), 'O servizo non aceptou a consulta.', false],
    ['an unexpected response', () => new Response('nope', { status: 500 }), 'Non foi posible interpretar a resposta do servizo. Téntao de novo.', true],
    ['a network error', () => { throw new TypeError('offline') }, 'Non foi posible conectar co servizo. Téntao de novo.', true],
  ])('announces %s distinctly, without windows', async (_, response, message, retryable) => {
    fetchSpy.mockImplementation(async () => response())
    const view = mountConsultation()

    await confirm(view, '42,8806', '-8,5457')

    expect(status(view)).toBe(message)
    expect(view.find('ol').exists()).toBe(false)
    expect(view.find('[data-retry]').exists()).toBe(retryable)
  })

  it('shows no partial windows when the response belongs to another point', async () => {
    fetchSpy.mockResolvedValue(evaluated(MIXED_DAY, { latitude: 43, longitude: -8.5457 }))
    const view = mountConsultation()

    await confirm(view, '42,8806', '-8,5457')

    expect(view.find('ol').exists()).toBe(false)
    expect(status(view)).toBe('Non foi posible interpretar a resposta do servizo. Téntao de novo.')
  })
})

describe('LocationConsultation request ownership', () => {
  it('retries the confirmed point, not an unconfirmed edit', async () => {
    fetchSpy.mockResolvedValueOnce(evaluated({ status: 'temporary_failure' }))
    fetchSpy.mockResolvedValueOnce(evaluated(MIXED_DAY))
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')

    await view.get('#location-latitude').setValue('43,5')
    await view.get('[data-retry]').trigger('click')
    await flushPromises()

    expect(fetchSpy).toHaveBeenCalledTimes(2)
    expect(await fetchSpy.mock.calls[1]![0].json()).toEqual({ ...SELECTED, durationHours: 2 })
    expect(rows(view)).toHaveLength(4)
  })

  it.each([
    ['ready', () => evaluated(MIXED_DAY)],
    ['no usable run', () => evaluated({ status: 'no_forecast', reason: 'no_usable_run' })],
    ['no horizon', () => evaluated({ status: 'no_forecast', reason: 'no_horizon', ...RUN_BEARING })],
    ['insufficient horizon', () => evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...RUN_BEARING })],
    ['outside Galicia', () => refused(422, 'outside_galicia')],
    ['invalid request', () => refused(400, 'invalid_request')],
  ])('keeps the focused retry control mounted and unavailable after %s', async (_, response) => {
    fetchSpy.mockResolvedValueOnce(evaluated({ status: 'temporary_failure' }))
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    const pending = controlledRequests()
    const retry = view.get('[data-retry]').element as HTMLButtonElement
    retry.focus()

    await view.get('[data-retry]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(retry)
    expect(view.get('[data-retry]').attributes('aria-disabled')).toBe('true')
    pending[0]!.settle(response())
    await flushPromises()

    expect(document.activeElement).toBe(retry)
    expect(view.get('[data-retry]').element).toBe(retry)
    expect(view.get('[data-retry]').attributes('aria-disabled')).toBe('true')
    await view.get('[data-retry]').trigger('click')
    await flushPromises()
    expect(pending).toHaveLength(1)

    await confirm(view, '42,8806', '-8,5457')
    expect(view.find('[data-retry]').exists()).toBe(false)
    pending[1]!.settle(evaluated({ status: 'temporary_failure' }))
    await flushPromises()
    expect(view.get('[data-retry]').attributes('aria-disabled')).toBeUndefined()
  })

  it('announces loading and blocks overlapping retries', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')

    expect(status(view)).toBe('Consultando a valoración meteorolóxica do punto.')
    expect(view.get('[data-coordinate-form] button[type="submit"]').attributes('aria-disabled')).toBeUndefined()
    pending[0]!.settle(evaluated({ status: 'temporary_failure' }))
    await flushPromises()
    await view.get('[data-retry]').trigger('click')
    await view.get('[data-retry]').trigger('click')
    await flushPromises()

    expect(pending).toHaveLength(2)
    expect(view.get('[data-retry]').attributes('aria-disabled')).toBe('true')
  })

  it('clears the previous windows as soon as a new point is confirmed', async () => {
    fetchSpy.mockResolvedValueOnce(evaluated(MIXED_DAY))
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    expect(rows(view)).toHaveLength(4)

    const pending = controlledRequests()
    await confirm(view, '43,3623', '-8,4115')

    expect(pending).toHaveLength(1)
    expect(view.find('ol').exists()).toBe(false)
    expect(view.find('[data-consultation-context]').exists()).toBe(false)
    expect(view.get('[data-confirmed-point]').text()).toBe('Punto consultado: latitude 43,3623, lonxitude -8,4115')
  })

  it('keeps focus where it is when a consultation settles', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    const longitude = view.get('#location-longitude').element as HTMLInputElement
    longitude.focus()

    pending[0]!.settle(evaluated(MIXED_DAY))
    await flushPromises()

    expect(document.activeElement).toBe(longitude)
  })

  it('aborts the in-flight request on unmount and ignores its late outcome', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    const signal = pending[0]!.request.signal

    view.unmount()
    wrapper = undefined
    pending[0]!.settle(evaluated(MIXED_DAY))
    await flushPromises()

    expect(signal.aborted).toBe(true)
  })
})

describe('LocationConsultation point replacement', () => {
  const OTHER_DAY = ready([window('2026-10-21T10:00:00Z', 'favorable')])
  const otherPoint = 'Punto consultado: latitude 43,3623, lonxitude -8,4115'
  const selectedPoint = 'Punto consultado: latitude 42,8806, lonxitude -8,5457'
  const temporaryFailure = 'Non foi posible valorar a predición neste momento. Téntao de novo.'
  const lateOutcomes: Array<[string, () => Response]> = [
    ['success', () => evaluated(MIXED_DAY)],
    ['refusal', () => refused(422, 'outside_galicia')],
    ['failure', () => new Response('nope', { status: 500 })],
  ]

  it('replaces an in-flight point at once, aborting its request and loading the new one', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')

    await confirm(view, '43,3623', '-8,4115')

    expect(pending).toHaveLength(2)
    expect(pending[0]!.request.signal.aborted).toBe(true)
    expect(pending[1]!.request.signal.aborted).toBe(false)
    expect(await pending[1]!.request.json()).toEqual({ ...OTHER, durationHours: 2 })
    expect(view.get('[data-confirmed-point]').text()).toBe(otherPoint)
    expect(status(view)).toBe('Consultando a valoración meteorolóxica do punto.')
    expect(view.find('ol').exists()).toBe(false)
  })

  it.each([
    ['the replaced point settles first', [0, 1]],
    ['the replaced point settles last', [1, 0]],
  ])('shows only the new point when %s', async (_, order) => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    await confirm(view, '43,3623', '-8,4115')
    const responses = [evaluated(MIXED_DAY), evaluated(OTHER_DAY, OTHER)]

    for (const index of order) {
      pending[index]!.settle(responses[index]!)
      await flushPromises()
    }

    expect(rows(view)).toHaveLength(1)
    expect(status(view)).toBe('Valoración cargada: 1 xanela candidata en total.')
    expect(view.get('[data-confirmed-point]').text()).toBe(otherPoint)
  })

  it.each(lateOutcomes)('ignores a late %s of the replaced point while the new one loads, fails and retries', async (_, late) => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    await confirm(view, '43,3623', '-8,4115')

    pending[1]!.settle(evaluated({ status: 'temporary_failure' }, OTHER))
    await flushPromises()
    pending[0]!.settle(late())
    await flushPromises()
    expect(status(view)).toBe(temporaryFailure)
    expect(view.get('[data-retry]').attributes('aria-disabled')).toBeUndefined()
    expect(view.find('ol').exists()).toBe(false)

    await view.get('[data-retry]').trigger('click')
    await flushPromises()
    expect(pending).toHaveLength(3)
    expect(await pending[2]!.request.json()).toEqual({ ...OTHER, durationHours: 2 })
    expect(status(view)).toBe('Consultando a valoración meteorolóxica do punto.')
  })

  it.each(lateOutcomes)('ignores a late %s of a replaced retry', async (_, late) => {
    fetchSpy.mockResolvedValueOnce(evaluated({ status: 'temporary_failure' }))
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    const pending = controlledRequests()
    await view.get('[data-retry]').trigger('click')
    await flushPromises()

    await confirm(view, '43,3623', '-8,4115')
    pending[0]!.settle(late())
    await flushPromises()

    expect(pending[0]!.request.signal.aborted).toBe(true)
    expect(view.find('[data-retry]').exists()).toBe(false)
    expect(status(view)).toBe('Consultando a valoración meteorolóxica do punto.')
    expect(view.find('ol').exists()).toBe(false)
    pending[1]!.settle(evaluated({ status: 'temporary_failure' }, OTHER))
    await flushPromises()
    expect(view.get('[data-retry]').attributes('aria-disabled')).toBeUndefined()
  })

  it('gives a point confirmed again its own consultation', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    await confirm(view, '43,3623', '-8,4115')
    await confirm(view, '42,8806', '-8,5457')

    pending[0]!.settle(evaluated(MIXED_DAY))
    await flushPromises()
    expect(view.find('ol').exists()).toBe(false)
    expect(status(view)).toBe('Consultando a valoración meteorolóxica do punto.')

    pending[2]!.settle(evaluated(MIXED_DAY))
    pending[1]!.settle(evaluated(OTHER_DAY, OTHER))
    await flushPromises()
    expect(pending.map(({ request }) => request.signal.aborted)).toEqual([true, true, false])
    expect(rows(view)).toHaveLength(4)
    expect(view.get('[data-confirmed-point]').text()).toBe(selectedPoint)
  })

  it('keeps an ongoing consultation when an invalid draft is submitted', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')

    await confirm(view, '', '200')

    expect(pending).toHaveLength(1)
    expect(pending[0]!.request.signal.aborted).toBe(false)
    expect(document.activeElement).toBe(view.get('#location-latitude').element)
    expect(view.get('[data-confirmed-point]').text()).toBe(selectedPoint)
    pending[0]!.settle(evaluated(MIXED_DAY))
    await flushPromises()
    expect(rows(view)).toHaveLength(4)
  })

  it('keeps the loading point when the fields are only edited', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')

    await view.get('#location-latitude').setValue('43,3623')
    pending[0]!.settle(evaluated(MIXED_DAY))
    await flushPromises()

    expect(pending).toHaveLength(1)
    expect(view.get('[data-confirmed-point]').text()).toBe(selectedPoint)
    expect(rows(view)).toHaveLength(4)
  })

  it('keeps focus where it is when replaced and current consultations settle', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    await confirm(view, '43,3623', '-8,4115')
    const longitude = view.get('#location-longitude').element as HTMLInputElement
    longitude.focus()

    pending[0]!.settle(evaluated(MIXED_DAY))
    pending[1]!.settle(evaluated({ status: 'temporary_failure' }, OTHER))
    await flushPromises()

    expect(document.activeElement).toBe(longitude)
  })

  it('aborts replaced and current requests on unmount and ignores both outcomes', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    await confirm(view, '43,3623', '-8,4115')

    view.unmount()
    wrapper = undefined
    pending[1]!.settle(evaluated(OTHER_DAY, OTHER))
    pending[0]!.settle(evaluated(MIXED_DAY))
    await flushPromises()

    expect(pending.map(({ request }) => request.signal.aborted)).toEqual([true, true])
  })
})

describe('LocationConsultation duration', () => {
  const loading = 'Consultando a valoración meteorolóxica do punto.'
  const selectedPoint = 'Punto consultado: latitude 42,8806, lonxitude -8,5457'
  const otherPoint = 'Punto consultado: latitude 43,3623, lonxitude -8,4115'

  function day(hours: number): Fields {
    return ready([
      window('2026-10-21T10:00:00Z', 'favorable', undefined, hours),
      window('2026-10-21T11:00:00Z', 'mixed', limit('wind', 'mixed'), hours),
    ])
  }

  async function chooseDuration(view: VueWrapper, hours: string) {
    await view.get('#location-duration').setValue(hours)
    await flushPromises()
  }

  const duration = (view: VueWrapper) => (view.get('#location-duration').element as HTMLSelectElement).value
  const sent = async (request: Request) => request.clone().json()

  it('offers exactly 2, 4 or 6 hours in a labelled native control that defaults to 2', () => {
    const view = mountConsultation()

    const select = view.get('#location-duration')
    expect(select.element.tagName).toBe('SELECT')
    expect(view.get('label[for="location-duration"]').text()).toBe('Duración das xanelas')
    expect(select.findAll('option').map((option) => [option.attributes('value'), option.text()]))
      .toEqual([['2', '2 horas'], ['4', '4 horas'], ['6', '6 horas']])
    expect(duration(view)).toBe('2')
  })

  it('requests nothing when the duration changes before any confirmation and uses it for the first one', async () => {
    fetchSpy.mockResolvedValue(evaluated(day(4), SELECTED, 4))
    const view = mountConsultation()

    await chooseDuration(view, '6')
    await chooseDuration(view, '4')
    expect(fetchSpy).not.toHaveBeenCalled()
    expect(status(view)).toBe('')

    await confirm(view, '42,8806', '-8,5457')
    expect(fetchSpy).toHaveBeenCalledTimes(1)
    expect(await sent(fetchSpy.mock.calls[0]![0])).toEqual({ ...SELECTED, durationHours: 4 })
    expect(rows(view)).toHaveLength(2)
  })

  it.each([2, 4, 6])('presents a %i-hour consultation with that duration in its heading, windows and horizon text', async (hours) => {
    fetchSpy.mockResolvedValueOnce(evaluated(day(hours), SELECTED, hours))
    const view = mountConsultation()
    await chooseDuration(view, String(hours))

    await confirm(view, '42,8806', '-8,5457')

    expect(view.get('#candidates-heading').text()).toBe(`Tramos do día ${hours} h`)
    const end = String(12 + hours).padStart(2, '0')
    expect(rows(view)).toEqual([
      `12:00–${end}:00 Favorable`,
      `13:00–${String(13 + hours).padStart(2, '0')}:00 Mixta Factor limitante: vento`,
    ])
    expect(status(view)).toBe('Valoración cargada: 2 xanelas candidatas en total.')

    fetchSpy.mockResolvedValueOnce(evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...RUN_BEARING }, SELECTED, hours))
    await confirm(view, '42,8806', '-8,5457')
    expect(status(view)).toBe(`A predición non chega para valorar un tramo completo de ${hours} horas.`)
    expect(duration(view)).toBe(String(hours))
  })

  it.each([
    ['a valid', '43,3623', '-8,4115', false],
    ['an invalid', '', '200', true],
  ])('consults the confirmed point at the new duration despite %s unconfirmed draft', async (_, latitude, longitude, submitDraft) => {
    fetchSpy.mockResolvedValueOnce(evaluated(day(2)))
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    await view.get('#location-latitude').setValue(latitude)
    await view.get('#location-longitude').setValue(longitude)
    if (submitDraft) {
      await view.get('[data-coordinate-form]').trigger('submit')
      await flushPromises()
    }
    const pending = controlledRequests()

    await chooseDuration(view, '4')

    expect(pending).toHaveLength(1)
    expect(await sent(pending[0]!.request)).toEqual({ ...SELECTED, durationHours: 4 })
    expect(view.get('[data-confirmed-point]').text()).toBe(selectedPoint)
    expect(view.find('ol').exists()).toBe(false)
    expect(view.find('[data-consultation-context]').exists()).toBe(false)
    expect(status(view)).toBe(loading)
    expect(duration(view)).toBe('4')
    pending[0]!.settle(evaluated(day(4), SELECTED, 4))
    await flushPromises()
    expect(view.get('#candidates-heading').text()).toBe('Tramos do día 4 h')
  })

  it.each([
    ['in request order', [0, 1, 2]],
    ['in reverse order', [2, 1, 0]],
  ])('shows only the latest duration when 2, 4 and 6 hours settle %s', async (_, order) => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    await chooseDuration(view, '4')
    await chooseDuration(view, '6')
    const hours = [2, 4, 6]

    for (const index of order) {
      pending[index]!.settle(evaluated(day(hours[index]!), SELECTED, hours[index]!))
      await flushPromises()
    }

    expect(pending.map(({ request }) => request.signal.aborted)).toEqual([true, true, false])
    expect(view.get('#candidates-heading').text()).toBe('Tramos do día 6 h')
    expect(view.get(`${candidateRow} time:last-of-type`).attributes('datetime')).toBe('2026-10-21T16:00:00Z')
  })

  it('gives a duration chosen again its own consultation', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    await chooseDuration(view, '4')
    await chooseDuration(view, '2')

    pending[0]!.settle(evaluated(day(2)))
    await flushPromises()
    expect(view.find('ol').exists()).toBe(false)
    expect(status(view)).toBe(loading)

    pending[2]!.settle(evaluated(day(2)))
    pending[1]!.settle(evaluated(day(4), SELECTED, 4))
    await flushPromises()
    expect(pending.map(({ request }) => request.signal.aborted)).toEqual([true, true, false])
    expect(view.get('#candidates-heading').text()).toBe('Tramos do día 2 h')
  })

  it('keeps only the latest of interleaved point and duration changes', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    await chooseDuration(view, '4')
    await confirm(view, '43,3623', '-8,4115')
    await chooseDuration(view, '6')

    expect(await Promise.all(pending.map(({ request }) => sent(request)))).toEqual([
      { ...SELECTED, durationHours: 2 },
      { ...SELECTED, durationHours: 4 },
      { ...OTHER, durationHours: 4 },
      { ...OTHER, durationHours: 6 },
    ])
    pending[3]!.settle(evaluated({ status: 'temporary_failure' }, OTHER, 6))
    pending[2]!.settle(evaluated(day(4), OTHER, 4))
    pending[1]!.settle(refused(422, 'outside_galicia'))
    pending[0]!.settle(evaluated(day(2)))
    await flushPromises()

    expect(view.get('[data-confirmed-point]').text()).toBe(otherPoint)
    expect(status(view)).toBe('Non foi posible valorar a predición neste momento. Téntao de novo.')
    expect(view.find('ol').exists()).toBe(false)
    await view.get('[data-retry]').trigger('click')
    await flushPromises()
    expect(await sent(pending[4]!.request)).toEqual({ ...OTHER, durationHours: 6 })
  })

  it('retries a timed-out consultation at the latest duration, ignoring the replaced one', async () => {
    vi.useFakeTimers()
    try {
      const signals: AbortSignal[] = []
      fetchSpy.mockImplementation((request) => new Promise((_, reject) => {
        signals.push(request.signal)
        request.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
      }))
      const view = mountConsultation()
      await confirm(view, '42,8806', '-8,5457')
      await view.get('#location-duration').setValue('6')

      await vi.advanceTimersByTimeAsync(10_000)

      expect(signals.map((signal) => signal.aborted)).toEqual([true, true])
      expect(status(view)).toBe('O servizo tardou demasiado en responder. Téntao de novo.')
      expect(duration(view)).toBe('6')
      fetchSpy.mockResolvedValueOnce(evaluated(day(6), SELECTED, 6))
      await view.get('[data-retry]').trigger('click')
      await vi.advanceTimersByTimeAsync(0)
      expect(await sent(fetchSpy.mock.calls[2]![0])).toEqual({ ...SELECTED, durationHours: 6 })
      expect(view.get('#candidates-heading').text()).toBe('Tramos do día 6 h')
    } finally {
      vi.useRealTimers()
    }
  })

  it('does not consult again when the chosen duration is unchanged', async () => {
    fetchSpy.mockResolvedValueOnce(evaluated(day(2)))
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')

    await view.get('#location-duration').trigger('change')
    await flushPromises()

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    expect(rows(view)).toHaveLength(2)
  })

  it('keeps focus on the duration control while its consultations are replaced and settle', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    const select = view.get('#location-duration').element as HTMLSelectElement
    select.focus()

    await chooseDuration(view, '4')
    pending[1]!.settle(evaluated({ status: 'temporary_failure' }, SELECTED, 4))
    pending[0]!.settle(evaluated(day(2)))
    await flushPromises()

    expect(document.activeElement).toBe(select)
    expect(view.get('#location-duration').element).toBe(select)
    expect(view.get('[data-retry]').attributes('aria-disabled')).toBeUndefined()
  })

  it('hides a started retry when the duration replaces its consultation', async () => {
    fetchSpy.mockResolvedValueOnce(evaluated({ status: 'temporary_failure' }))
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    const pending = controlledRequests()
    await view.get('[data-retry]').trigger('click')
    await flushPromises()

    await chooseDuration(view, '4')
    pending[0]!.settle(evaluated({ status: 'temporary_failure' }))
    await flushPromises()

    expect(pending[0]!.request.signal.aborted).toBe(true)
    expect(view.find('[data-retry]').exists()).toBe(false)
    expect(status(view)).toBe(loading)
  })

  it('aborts every duration consultation on unmount and ignores their outcomes', async () => {
    const pending = controlledRequests()
    const view = mountConsultation()
    await confirm(view, '42,8806', '-8,5457')
    await chooseDuration(view, '6')

    view.unmount()
    wrapper = undefined
    pending[1]!.settle(evaluated(day(6), SELECTED, 6))
    pending[0]!.settle(evaluated(day(2)))
    await flushPromises()

    expect(pending.map(({ request }) => request.signal.aborted)).toEqual([true, true])
  })
})
