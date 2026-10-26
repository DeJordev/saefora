import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { requestLocationEvaluation } from '../app/locationexperience/location-request'
import type { LocationDurationHours } from '../generated/types.gen'

const SELECTED = { latitude: 42.8806, longitude: -8.5457 }
const CONSULTED_AT = '2026-10-21T09:12:00Z'
const FORECAST = {
  model: 'WRF',
  grid: '1km',
  referenceTime: '2026-10-21T00:00:00Z',
  runAgeSeconds: 33120,
  warnings: [],
}
const POINT = {
  forecastCoordinate: { latitude: 42.88, longitude: -8.55 },
  effectivePoints: [{ variable: 'air_temperature', coordinate: { latitude: 42.881, longitude: -8.549 } }],
}

type Fields = Record<string, unknown>

function indicators(category: string) {
  return ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => ({ indicator, category, absences: [] }))
}

function limiter(indicator: string, category: string): Fields {
  const base = { indicator, category, pointOrder: 1, instant: '2026-10-21T11:00:00Z' }
  switch (indicator) {
    case 'precipitation':
      return { ...base, value: 1.4 }
    case 'wind':
      return { ...base, value: 38, windDirectionDegrees: 270 }
    case 'temperature':
      return { ...base, value: 2.5 }
    default:
      return { ...base, sunrise: '2026-10-21T07:21:00Z', sunset: '2026-10-21T18:24:00Z' }
  }
}

function candidate(start: string, category: string, limit?: Fields): Fields {
  return lasting(2, start, category, limit)
}

function lasting(hours: number, start: string, category: string, limit?: Fields): Fields {
  const end = new Date(Date.parse(start) + hours * 3_600_000).toISOString().replace('.000Z', 'Z')
  const window: Fields = {
    start, end, category, indicators: indicators(category), snowAbsences: [], snowReadings: [], warnings: [],
  }
  if (limit !== undefined) {
    window.limitingCondition = limit
  }
  return window
}

function ready(candidates: Fields[]): Fields {
  return { status: 'ready', policyVersion: 'hiking-2026-10', forecast: FORECAST, point: POINT, candidates }
}

const READY = ready([
  candidate('2026-10-21T10:00:00Z', 'favorable'),
  candidate('2026-10-21T11:00:00Z', 'mixed', limiter('wind', 'mixed')),
  candidate('2026-10-21T12:00:00Z', 'unfavorable', limiter('precipitation', 'unfavorable')),
  candidate('2026-10-21T13:00:00Z', 'incomplete'),
])

function body(evaluation: Fields, overrides: Fields = {}): Fields {
  return { selected: SELECTED, durationHours: 2, consultedAt: CONSULTED_AT, evaluation, ...overrides }
}

function json(status: number, payload: unknown): Response {
  return new Response(JSON.stringify(payload), { status, headers: { 'Content-Type': 'application/json' } })
}

// Settles only when the request signal aborts, as a real fetch would.
function pendingUntilAborted(request: Request): Promise<Response> {
  return new Promise((_, reject) => {
    request.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
  })
}

let fetchSpy: ReturnType<typeof vi.fn<(request: Request) => Promise<Response>>>

function respondWith(response: () => Response) {
  fetchSpy.mockImplementation(async () => response())
}

function consult(signal = new AbortController().signal) {
  return requestLocationEvaluation(SELECTED, signal)
}

function consultFor(durationHours: LocationDurationHours, signal = new AbortController().signal) {
  return requestLocationEvaluation(SELECTED, signal, durationHours)
}

beforeEach(() => {
  fetchSpy = vi.fn<(request: Request) => Promise<Response>>()
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('requestLocationEvaluation request', () => {
  it('posts the selected coordinate and a 2-hour duration as same-origin JSON', async () => {
    respondWith(() => json(200, body(READY)))

    await consult()

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    const request = fetchSpy.mock.calls[0]![0]
    const url = new URL(request.url, window.location.href)
    expect(request.method).toBe('POST')
    expect(url.origin).toBe(window.location.origin)
    expect(url.pathname).toBe('/api/v1/location-evaluations')
    expect(url.search).toBe('')
    expect(request.headers.get('Content-Type')).toBe('application/json')
    expect(JSON.parse(await request.text())).toEqual({ latitude: 42.8806, longitude: -8.5457, durationHours: 2 })
  })

  it.each([2, 4, 6] as const)('posts a requested %d-hour duration', async (durationHours) => {
    respondWith(() => json(200, body(ready([lasting(durationHours, '2026-10-21T10:00:00Z', 'favorable')]), { durationHours })))

    await consultFor(durationHours)

    const request = fetchSpy.mock.calls[0]![0]
    expect(JSON.parse(await request.text())).toEqual({ latitude: 42.8806, longitude: -8.5457, durationHours })
  })

  it('does not start a request for an already cancelled consultation', async () => {
    const controller = new AbortController()
    controller.abort()

    await expect(consult(controller.signal)).resolves.toEqual({ kind: 'aborted' })
    expect(fetchSpy).not.toHaveBeenCalled()
  })
})

describe('requestLocationEvaluation recognition', () => {
  it('returns a recognized ready evaluation unchanged', async () => {
    const payload = body(READY)
    respondWith(() => json(200, payload))

    await expect(consult()).resolves.toEqual({ kind: 'evaluated', response: payload })
  })

  it.each([
    ['precipitation', 'mixed'],
    ['wind', 'unfavorable'],
    ['temperature', 'mixed'],
    ['daylight', 'unfavorable'],
  ])('recognizes a %s principal limiter of a %s window', async (indicator, category) => {
    const payload = body(ready([candidate('2026-10-21T10:00:00Z', category, limiter(indicator, category))]))
    respondWith(() => json(200, payload))

    await expect(consult()).resolves.toEqual({ kind: 'evaluated', response: payload })
  })

  it('recognizes a wind limiter without direction and a daylight limiter without solar times', async () => {
    const wind = limiter('wind', 'mixed')
    delete wind.windDirectionDegrees
    const daylight = limiter('daylight', 'unfavorable')
    delete daylight.sunrise
    delete daylight.sunset
    const payload = body(ready([
      candidate('2026-10-21T10:00:00Z', 'mixed', wind),
      candidate('2026-10-21T23:00:00Z', 'unfavorable', daylight),
    ]))
    respondWith(() => json(200, payload))

    await expect(consult()).resolves.toEqual({ kind: 'evaluated', response: payload })
  })

  it.each([
    ['no usable run', { status: 'no_forecast', reason: 'no_usable_run' }],
    ['no horizon', { ...ready([]), status: 'no_forecast', reason: 'no_horizon' }],
    ['insufficient horizon', { ...ready([]), status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration' }],
    ['a temporary failure', { status: 'temporary_failure' }],
  ])('recognizes %s as its own evaluated outcome', async (_, evaluation) => {
    const payload = body(evaluation)
    respondWith(() => json(200, payload))

    const outcome = await consult()

    expect(outcome).toEqual({ kind: 'evaluated', response: payload })
    expect(outcome.kind === 'evaluated' && outcome.response.evaluation.status).toBe(evaluation.status)
  })

  const favorable = candidate('2026-10-21T10:00:00Z', 'favorable')
  const withLimit = (limit: Fields) => body(ready([candidate('2026-10-21T10:00:00Z', 'mixed', limit)]))
  it.each([
    ['another latitude', body(READY, { selected: { latitude: 42.8807, longitude: -8.5457 } })],
    ['another longitude', body(READY, { selected: { latitude: 42.8806, longitude: 8.5457 } })],
    ['swapped axes', body(READY, { selected: { latitude: -8.5457, longitude: 42.8806 } })],
    ['no selected coordinate', body(READY, { selected: undefined })],
    ['another duration', body(READY, { durationHours: 4 })],
    ['an impossible consultation date', body(READY, { consultedAt: '2026-02-30T09:12:00Z' })],
    ['a local consultation time', body(READY, { consultedAt: '2026-10-21T09:12:00+02:00' })],
    ['an unknown status', body({ status: 'pending' })],
    ['an unknown no-forecast reason', body({ status: 'no_forecast', reason: 'no_promoted_run' })],
    ['an insufficient horizon without its reason', body({ ...ready([]), status: 'insufficient_horizon' })],
    ['a ready evaluation without candidates', body(ready([]))],
    ['an empty outcome with candidates', body({ ...ready([favorable]), status: 'no_forecast', reason: 'no_horizon' })],
    ['a temporary failure with candidates', body({ status: 'temporary_failure', candidates: [favorable] })],
    ['a no usable run with a forecast', body({ status: 'no_forecast', reason: 'no_usable_run', forecast: FORECAST })],
    ['an empty policy version', body({ ...READY, policyVersion: '' })],
    ['a forecast without model', body({ ...READY, forecast: { ...FORECAST, model: '' } })],
    ['a negative run age', body({ ...READY, forecast: { ...FORECAST, runAgeSeconds: -1 } })],
    ['an invalid run reference', body({ ...READY, forecast: { ...FORECAST, referenceTime: 'yesterday' } })],
    ['an unknown run warning', body({ ...READY, forecast: { ...FORECAST, warnings: [{ code: 'late', ageSeconds: 1 }] } })],
    ['an unknown category', body(ready([candidate('2026-10-21T10:00:00Z', 'good')]))],
    ['a start off the hour', body(ready([candidate('2026-10-21T10:30:00Z', 'favorable')]))],
    ['a three-hour window', body(ready([{ ...favorable, end: '2026-10-21T13:00:00Z' }]))],
    ['an invalid end', body(ready([{ ...favorable, end: '2026-10-21T12:00' }]))],
    ['candidates out of order', body(ready([
      candidate('2026-10-21T11:00:00Z', 'favorable'), candidate('2026-10-21T10:00:00Z', 'favorable'),
    ]))],
    ['a repeated candidate start', body(ready([favorable, favorable]))],
    ['a mixed window without limiter', body(ready([candidate('2026-10-21T10:00:00Z', 'mixed')]))],
    ['a favorable window with a limiter', body(ready([candidate('2026-10-21T10:00:00Z', 'favorable', limiter('wind', 'mixed'))]))],
    ['an incomplete window with a limiter', body(ready([
      candidate('2026-10-21T10:00:00Z', 'incomplete', limiter('wind', 'unfavorable')),
    ]))],
    ['a limiter of another category', withLimit(limiter('wind', 'unfavorable'))],
    ['a limiter of an unknown indicator', withLimit({ ...limiter('wind', 'mixed'), indicator: 'snow_level' })],
    ['a limiter at a second point', withLimit({ ...limiter('wind', 'mixed'), pointOrder: 2 })],
    ['a limiter with an invalid instant', withLimit({ ...limiter('wind', 'mixed'), instant: '2026-10-21' })],
    ['a limiter with a textual value', withLimit({ ...limiter('temperature', 'mixed'), value: '2.5' })],
    ['a limiter without value', withLimit({ ...limiter('precipitation', 'mixed'), value: undefined })],
    ['a limiter with a textual wind direction', withLimit({ ...limiter('wind', 'mixed'), windDirectionDegrees: 'W' })],
    ['a mixed daylight limiter without solar times', withLimit({ ...limiter('daylight', 'mixed'), sunrise: undefined, sunset: undefined })],
    ['a daylight limiter with only a sunrise', withLimit({ ...limiter('daylight', 'mixed'), sunset: undefined })],
    ['a non-object limiter', withLimit('wind' as unknown as Fields)],
    ['a list body', [body(READY)]],
    ['a null evaluation', body(null as unknown as Fields)],
  ])('treats a response with %s as unexpected', async (_, payload) => {
    respondWith(() => json(200, payload))

    await expect(consult()).resolves.toEqual({ kind: 'failed', cause: 'unexpected_response' })
  })

  it('treats a malformed 200 body as unexpected', async () => {
    respondWith(() => new Response('{"selected":', { status: 200, headers: { 'Content-Type': 'application/json' } }))

    await expect(consult()).resolves.toEqual({ kind: 'failed', cause: 'unexpected_response' })
  })
})

describe('requestLocationEvaluation evidence recognition', () => {
  // A mixed window whose evidence fills every optional field at the location's only point.
  function evidenced(): Fields {
    return {
      ...candidate('2026-10-21T11:00:00Z', 'mixed', limiter('wind', 'mixed')),
      indicators: [
        {
          indicator: 'precipitation', category: 'incomplete', worstKnown: 'favorable',
          worstObservation: { ...limiter('precipitation', 'favorable'), value: 0 },
          absences: [{ indicator: 'precipitation', pointOrder: 1, instant: '2026-10-21T12:00:00Z', cause: 'source_absent' }],
        },
        { indicator: 'wind', category: 'mixed', worstKnown: 'mixed', worstObservation: limiter('wind', 'mixed'), absences: [] },
        {
          indicator: 'temperature', category: 'favorable', worstKnown: 'favorable',
          worstObservation: limiter('temperature', 'favorable'), absences: [],
        },
        {
          indicator: 'daylight', category: 'favorable', worstKnown: 'favorable',
          worstObservation: limiter('daylight', 'favorable'),
          absences: [{ indicator: 'daylight', pointOrder: 1, solarDate: '2026-10-22', cause: 'not_attempted' }],
        },
      ],
      snowAbsences: [{ indicator: 'snow_level', pointOrder: 1, instant: '2026-10-21T12:00:00Z', cause: 'attempt_failed' }],
      snowReadings: [{ pointOrder: 1, instant: '2026-10-21T11:00:00Z', levelMeters: 1450 }],
      warnings: [{ code: 'snow_level_near_point', pointOrder: 1, instant: '2026-10-21T11:00:00Z', lowestLevelMeters: 1200 }],
    }
  }

  function secondCandidateWith(change: (window: Fields) => Fields): Fields {
    return body(ready([candidate('2026-10-21T10:00:00Z', 'favorable'), change(evidenced())]))
  }

  function readingAt(pointOrder: number) {
    return (window: Fields) => ({ ...window, snowReadings: [{ pointOrder, instant: '2026-10-21T11:00:00Z', levelMeters: 1450 }] })
  }

  it('returns complete single-point evidence unchanged', async () => {
    const payload = body(ready([candidate('2026-10-21T10:00:00Z', 'favorable'), evidenced()]))
    respondWith(() => json(200, payload))

    await expect(consult()).resolves.toEqual({ kind: 'evaluated', response: payload })
  })

  it.each([
    ['without indicators', (window: Fields) => ({ ...window, indicators: undefined })],
    ['with three indicators', (window: Fields) => ({ ...window, indicators: (window.indicators as Fields[]).slice(0, 3) })],
    ['with an unknown absence cause', (window: Fields) => ({
      ...window, snowAbsences: [{ indicator: 'snow_level', pointOrder: 1, instant: '2026-10-21T12:00:00Z', cause: 'offline' }],
    })],
    ['without warnings', (window: Fields) => ({ ...window, warnings: undefined })],
    ['with a null snow absence list', (window: Fields) => ({ ...window, snowAbsences: null })],
    ['with a non-finite snow level', (window: Fields) => ({
      ...window, snowReadings: [{ pointOrder: 1, instant: '2026-10-21T11:00:00Z', levelMeters: null }],
    })],
    ['with a snow reading at a second point', readingAt(2)],
    ['with a worst observation at a second point', (window: Fields) => ({
      ...window,
      indicators: (window.indicators as Fields[]).map((indicator, index) => (index === 1
        ? { ...indicator, worstObservation: { ...limiter('wind', 'mixed'), pointOrder: 2 } }
        : indicator)),
    })],
  ])('treats a second candidate %s as unexpected', async (_, change) => {
    respondWith(() => json(200, secondCandidateWith(change)))

    await expect(consult()).resolves.toEqual({ kind: 'failed', cause: 'unexpected_response' })
  })

  it('accepts the same response once its second candidate reads at the location point', async () => {
    const payload = secondCandidateWith(readingAt(1))
    respondWith(() => json(200, payload))

    await expect(consult()).resolves.toEqual({ kind: 'evaluated', response: payload })
  })
})

describe('requestLocationEvaluation provenance recognition', () => {
  const ALL_VARIABLES = ['air_temperature', 'hourly_precipitation', 'wind_speed', 'wind_direction', 'snow_level']
    .map((variable, index) => ({ variable, coordinate: { latitude: 42.88 + index / 1000, longitude: -8.55 } }))
  const withPoint = (point: unknown) => body({ ...READY, point })
  const effective = (...items: unknown[]) => withPoint({ ...POINT, effectivePoints: items })
  const located = (coordinate: unknown) => effective({ variable: 'wind_speed', coordinate })

  it.each([
    ['every variable at its own coordinate', effective(...ALL_VARIABLES)],
    ['no effective coordinate', effective()],
    ['an effective coordinate equal to the queried one', effective({ variable: 'snow_level', coordinate: POINT.forecastCoordinate })],
    ['a point beside a horizon without candidates', body({ ...ready([]), status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration' })],
  ])('accepts %s', async (_, payload) => {
    respondWith(() => json(200, payload))

    await expect(consult()).resolves.toEqual({ kind: 'evaluated', response: payload })
  })

  it.each([
    ['no point', withPoint(undefined)],
    ['a non-object point', withPoint('42.88,-8.55')],
    ['no queried coordinate', withPoint({ ...POINT, forecastCoordinate: undefined })],
    ['a textual queried latitude', withPoint({ ...POINT, forecastCoordinate: { latitude: '42.88', longitude: -8.55 } })],
    ['a queried latitude beyond 90', withPoint({ ...POINT, forecastCoordinate: { latitude: 91, longitude: -8.55 } })],
    ['a queried longitude beyond 180', withPoint({ ...POINT, forecastCoordinate: { latitude: 42.88, longitude: -181 } })],
    ['no effective list', withPoint({ forecastCoordinate: POINT.forecastCoordinate })],
    ['an unknown variable', effective({ variable: 'humidity', coordinate: { latitude: 42.88, longitude: -8.55 } })],
    ['a repeated variable', effective(ALL_VARIABLES[0], ALL_VARIABLES[0])],
    ['an effective point without coordinate', effective({ variable: 'wind_speed' })],
    ['a non-finite effective latitude', located({ latitude: null, longitude: -8.55 })],
    ['an effective longitude beyond 180', located({ latitude: 42.88, longitude: 180.5 })],
    ['a point on a run-less outcome', body({ status: 'temporary_failure', point: POINT })],
    ['a point without a usable run', body({ status: 'no_forecast', reason: 'no_usable_run', point: POINT })],
  ])('treats %s as unexpected', async (_, payload) => {
    respondWith(() => json(200, payload))

    await expect(consult()).resolves.toEqual({ kind: 'failed', cause: 'unexpected_response' })
  })
})

describe('requestLocationEvaluation duration recognition', () => {
  it.each([
    ['4-hour windows', 4, ready([
      lasting(4, '2026-10-21T10:00:00Z', 'favorable'),
      lasting(4, '2026-10-21T11:00:00Z', 'mixed', limiter('wind', 'mixed')),
    ])],
    ['6-hour windows across midnight', 6, ready([
      lasting(6, '2026-10-21T21:00:00Z', 'incomplete'),
      lasting(6, '2026-10-21T22:00:00Z', 'unfavorable', limiter('daylight', 'unfavorable')),
    ])],
    ['6-hour windows across the October daylight-saving change', 6, ready([
      lasting(6, '2026-10-24T23:00:00Z', 'favorable'),
      lasting(6, '2026-10-25T00:00:00Z', 'favorable'),
      lasting(6, '2026-10-25T01:00:00Z', 'favorable'),
    ])],
    ['a 4-hour horizon shortfall', 4, { ...ready([]), status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration' }],
    ['a 6-hour empty horizon', 6, { ...ready([]), status: 'no_forecast', reason: 'no_horizon' }],
    ['a 6-hour run absence', 6, { status: 'no_forecast', reason: 'no_usable_run' }],
    ['a 4-hour temporary failure', 4, { status: 'temporary_failure' }],
  ] as const)('recognizes %s for the requested duration', async (_, durationHours, evaluation) => {
    const payload = body(evaluation, { durationHours })
    respondWith(() => json(200, payload))

    await expect(consultFor(durationHours)).resolves.toEqual({ kind: 'evaluated', response: payload })
  })

  it.each([
    ['a 2-hour answer to a 4-hour request', 4, body(READY)],
    ['a 6-hour answer to a 2-hour request', 2, body(ready([lasting(6, '2026-10-21T10:00:00Z', 'favorable')]), { durationHours: 6 })],
    ['a 4-hour answer to a 6-hour request', 6, body({ status: 'temporary_failure' }, { durationHours: 4 })],
    ['2-hour windows in a 4-hour answer', 4, body(READY, { durationHours: 4 })],
    ['one 4-hour window among 6-hour windows', 6, body(ready([
      lasting(6, '2026-10-21T10:00:00Z', 'favorable'),
      lasting(4, '2026-10-21T11:00:00Z', 'favorable'),
      lasting(6, '2026-10-21T12:00:00Z', 'favorable'),
    ]), { durationHours: 6 })],
    ['a textual duration', 4, body(ready([lasting(4, '2026-10-21T10:00:00Z', 'favorable')]), { durationHours: '4' })],
    ['another coordinate with the requested duration', 6, body(ready([lasting(6, '2026-10-21T10:00:00Z', 'favorable')]), {
      durationHours: 6, selected: { latitude: 42.8807, longitude: -8.5457 },
    })],
  ] as const)('treats %s as unexpected', async (_, durationHours, payload) => {
    respondWith(() => json(200, payload))

    await expect(consultFor(durationHours)).resolves.toEqual({ kind: 'failed', cause: 'unexpected_response' })
  })

  it.each([4, 6] as const)('classifies a refusal of a %d-hour request by its code', async (durationHours) => {
    respondWith(() => json(503, { code: 'busy' }))

    await expect(consultFor(durationHours)).resolves.toEqual({ kind: 'refused', code: 'busy' })
  })
})

describe('requestLocationEvaluation refusals and failures', () => {
  it.each([
    [400, 'invalid_request'],
    [422, 'outside_galicia'],
    [503, 'eligibility_unavailable'],
    [503, 'busy'],
  ] as const)('classifies %d %s as a refusal', async (status, code) => {
    respondWith(() => json(status, { code }))

    await expect(consult()).resolves.toEqual({ kind: 'refused', code })
  })

  it.each([
    ['a 422 busy', () => json(422, { code: 'busy' })],
    ['a 503 outside_galicia', () => json(503, { code: 'outside_galicia' })],
    ['a 400 without code', () => json(400, {})],
    ['a 500 health error', () => json(500, { status: 'error', message: 'internal' })],
    ['a 404', () => json(404, { code: 'invalid_request' })],
    ['a 502 HTML page', () => new Response('<html>Bad gateway at 10.0.0.7</html>', { status: 502 })],
  ])('treats %s as unexpected without exposing it', async (_, response) => {
    respondWith(response)

    await expect(consult()).resolves.toEqual({ kind: 'failed', cause: 'unexpected_response' })
  })

  it('classifies a transport failure without exposing its message', async () => {
    fetchSpy.mockRejectedValue(new TypeError('fetch http://10.0.0.7/api failed'))

    await expect(consult()).resolves.toEqual({ kind: 'failed', cause: 'network' })
  })
})

describe('requestLocationEvaluation lifecycle', () => {
  it('times out after ten seconds and aborts the transport', async () => {
    vi.useFakeTimers()
    fetchSpy.mockImplementation(pendingUntilAborted)
    let settled = false
    const outcome = consult().finally(() => { settled = true })

    await vi.advanceTimersByTimeAsync(9_999)
    expect(settled).toBe(false)
    await vi.advanceTimersByTimeAsync(1)

    await expect(outcome).resolves.toEqual({ kind: 'failed', cause: 'timeout' })
    expect(fetchSpy.mock.calls[0]![0].signal.aborted).toBe(true)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('reports a caller cancellation and aborts the transport', async () => {
    vi.useFakeTimers()
    fetchSpy.mockImplementation(pendingUntilAborted)
    const controller = new AbortController()
    const outcome = consult(controller.signal)
    await vi.advanceTimersByTimeAsync(0)

    controller.abort()

    await expect(outcome).resolves.toEqual({ kind: 'aborted' })
    expect(fetchSpy.mock.calls[0]![0].signal.aborted).toBe(true)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('lets cancellation win over a transport that succeeds afterwards', async () => {
    const controller = new AbortController()
    let succeed: (response: Response) => void = () => {}
    fetchSpy.mockImplementation(() => new Promise<Response>((resolve) => { succeed = resolve }))
    const outcome = consult(controller.signal)
    await vi.waitFor(() => expect(fetchSpy).toHaveBeenCalled())

    controller.abort()
    succeed(json(200, body(READY)))

    await expect(outcome).resolves.toEqual({ kind: 'aborted' })
  })

  it('lets the deadline win over a transport that succeeds afterwards', async () => {
    vi.useFakeTimers()
    let succeed: (response: Response) => void = () => {}
    fetchSpy.mockImplementation(() => new Promise<Response>((resolve) => { succeed = resolve }))
    const outcome = consult()
    await vi.advanceTimersByTimeAsync(10_000)

    succeed(json(200, body(READY)))

    await expect(outcome).resolves.toEqual({ kind: 'failed', cause: 'timeout' })
  })

  it.each([4, 6] as const)('times out a %d-hour consultation and releases its resources', async (durationHours) => {
    vi.useFakeTimers()
    fetchSpy.mockImplementation(pendingUntilAborted)
    const controller = new AbortController()
    const outcome = consultFor(durationHours, controller.signal)
    await vi.advanceTimersByTimeAsync(10_000)

    await expect(outcome).resolves.toEqual({ kind: 'failed', cause: 'timeout' })
    expect(fetchSpy.mock.calls[0]![0].signal.aborted).toBe(true)
    expect(vi.getTimerCount()).toBe(0)
  })

  it.each([4, 6] as const)('lets cancellation win over a later %d-hour success', async (durationHours) => {
    vi.useFakeTimers()
    const controller = new AbortController()
    let succeed: (response: Response) => void = () => {}
    fetchSpy.mockImplementation(() => new Promise<Response>((resolve) => { succeed = resolve }))
    const outcome = consultFor(durationHours, controller.signal)
    await vi.advanceTimersByTimeAsync(0)

    controller.abort()
    succeed(json(200, body(ready([lasting(durationHours, '2026-10-21T10:00:00Z', 'favorable')]), { durationHours })))

    await expect(outcome).resolves.toEqual({ kind: 'aborted' })
    expect(vi.getTimerCount()).toBe(0)
  })

  it.each([
    ['an evaluation', () => fetchSpy.mockResolvedValue(json(200, body(READY)))],
    ['a refusal', () => fetchSpy.mockResolvedValue(json(422, { code: 'outside_galicia' }))],
    ['an unexpected response', () => fetchSpy.mockResolvedValue(json(500, {}))],
    ['a transport failure', () => fetchSpy.mockRejectedValue(new TypeError('offline'))],
  ])('releases its deadline and caller listener after %s', async (_, arrange) => {
    vi.useFakeTimers()
    arrange()
    const controller = new AbortController()

    await consult(controller.signal)

    expect(vi.getTimerCount()).toBe(0)
    controller.abort()
    expect(fetchSpy.mock.calls[0]![0].signal.aborted).toBe(false)
  })
})
