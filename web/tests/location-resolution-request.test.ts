import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { requestGeographicNameResolution, type NameSelection } from '../app/locationexperience/name-resolution-request'

type Fields = Record<string, unknown>

const POPULATION_SELECTION: NameSelection = { source: 'cartociudad_population', id: '0001503' }
const NGBE_SELECTION: NameSelection = { source: 'ngbe', id: '000123' }
const POPULATION: Fields = {
  source: 'cartociudad_population',
  id: '0001503',
  name: 'Santiago de Compostela',
  kind: { code: 'population' },
  municipality: 'Santiago de Compostela',
  province: 'A Coruña',
  coordinate: { latitude: 42.8782, longitude: -8.5448 },
}
const NGBE: Fields = {
  source: 'ngbe',
  id: '000123',
  name: 'Monte Pindo',
  kind: { code: 'ngbe', ngbeCode: '2.1.8' },
  coordinate: { latitude: 42.8806, longitude: -9.1234 },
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

// Ignores cancellation and settles only when the test says so.
function controlledTransport() {
  let settle: (response: Response) => void = () => {}
  fetchSpy.mockImplementation(() => new Promise<Response>((resolve) => { settle = resolve }))
  return (response: Response) => settle(response)
}

let fetchSpy: ReturnType<typeof vi.fn<(request: Request) => Promise<Response>>>

function resolve(selection: NameSelection = NGBE_SELECTION, signal = new AbortController().signal) {
  return requestGeographicNameResolution(selection, signal)
}

beforeEach(() => {
  fetchSpy = vi.fn<(request: Request) => Promise<Response>>()
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('requestGeographicNameResolution request', () => {
  it('posts only the selected source and id once as same-origin JSON', async () => {
    fetchSpy.mockResolvedValue(json(200, NGBE))
    const candidate = { ...NGBE_SELECTION, name: 'Monte Pindo', coordinate: NGBE.coordinate, rank: 1 }

    await resolve(candidate as NameSelection)

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    const request = fetchSpy.mock.calls[0]![0]
    const url = new URL(request.url, window.location.href)
    expect(request.method).toBe('POST')
    expect(url.origin).toBe(window.location.origin)
    expect(url.pathname).toBe('/api/v1/geographic-name-resolutions')
    expect(url.search).toBe('')
    expect(request.headers.get('Content-Type')).toBe('application/json')
    expect(JSON.parse(await request.text())).toEqual({ source: 'ngbe', id: '000123' })
  })

  it('keeps leading zeros in a population identifier', async () => {
    fetchSpy.mockResolvedValue(json(200, POPULATION))

    await resolve(POPULATION_SELECTION)

    expect(JSON.parse(await fetchSpy.mock.calls[0]![0].text())).toEqual({ source: 'cartociudad_population', id: '0001503' })
  })

  it.each([
    ['an unknown source', { source: 'nominatim', id: '1' }],
    ['a numeric id', { source: 'ngbe', id: 123 }],
    ['an empty id', { source: 'cartociudad_population', id: '' }],
    ['a non-digit NGBE id', { source: 'ngbe', id: 'a123' }],
    ['a 21-digit NGBE id', { source: 'ngbe', id: '1'.repeat(21) }],
    ['a population id with a slash', { source: 'cartociudad_population', id: '15/078' }],
    ['a 65-character population id', { source: 'cartociudad_population', id: 'a'.repeat(65) }],
    ['a missing selection', null],
  ])('refuses %s as invalid without a request', async (_, selection) => {
    await expect(resolve(selection as NameSelection)).resolves.toEqual({ kind: 'refused', code: 'invalid_request' })
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it.each([
    ['a 20-digit NGBE id', { source: 'ngbe', id: '0'.repeat(20) }],
    ['a 64-character population id', { source: 'cartociudad_population', id: 'a'.repeat(64) }],
    ['a punctuated population id', { source: 'cartociudad_population', id: 'pop_1.2:3-4' }],
  ] as const)('accepts %s', async (_, selection) => {
    fetchSpy.mockResolvedValue(json(200, { ...(selection.source === 'ngbe' ? NGBE : POPULATION), id: selection.id }))

    await expect(resolve(selection)).resolves.toMatchObject({ kind: 'resolved' })
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it('does not start a request for an already cancelled resolution', async () => {
    const controller = new AbortController()
    controller.abort()

    await expect(resolve(NGBE_SELECTION, controller.signal)).resolves.toEqual({ kind: 'aborted' })
    expect(fetchSpy).not.toHaveBeenCalled()
  })
})

describe('requestGeographicNameResolution recognition', () => {
  it.each([
    ['a population', POPULATION_SELECTION, POPULATION],
    ['an NGBE item', NGBE_SELECTION, NGBE],
    ['a point outside Galicia', NGBE_SELECTION, { ...NGBE, coordinate: { latitude: 40.4168, longitude: -3.7038 } }],
    ['a point on the axis bounds', NGBE_SELECTION, { ...NGBE, coordinate: { latitude: -90, longitude: 180 } }],
    ['a point on one zero axis', NGBE_SELECTION, { ...NGBE, coordinate: { latitude: 0, longitude: -8.5 } }],
  ])('recognizes %s with its supplied metadata', async (_, selection, body) => {
    fetchSpy.mockResolvedValue(json(200, body))

    await expect(resolve(selection)).resolves.toEqual({ kind: 'resolved', name: body })
  })

  it.each([
    ['a different id', { ...NGBE, id: '123' }],
    ['a different source', { ...POPULATION, id: '000123' }],
    ['the 0,0 point', { ...NGBE, coordinate: { latitude: 0, longitude: 0 } }],
    ['a missing point', { ...NGBE, coordinate: undefined }],
    ['a latitude out of range', { ...NGBE, coordinate: { latitude: 90.1, longitude: -8 } }],
    ['a longitude out of range', { ...NGBE, coordinate: { latitude: 42, longitude: -180.1 } }],
    ['a textual latitude', { ...NGBE, coordinate: { latitude: '42.8', longitude: -8 } }],
    ['an NGBE item with a population kind', { ...NGBE, kind: { code: 'population' } }],
    ['an NGBE class without code', { ...NGBE, kind: { code: 'ngbe' } }],
    ['a malformed NGBE class', { ...NGBE, kind: { code: 'ngbe', ngbeCode: '2..8' } }],
    ['an empty name', { ...NGBE, name: '' }],
    ['a missing name', { ...NGBE, name: undefined }],
    ['an empty municipality', { ...NGBE, municipality: '' }],
    ['a numeric province', { ...NGBE, province: 15 }],
    ['a missing body', null],
  ])('treats a success with %s as unexpected as a whole', async (_, body) => {
    fetchSpy.mockResolvedValue(json(200, body))

    await expect(resolve()).resolves.toEqual({ kind: 'failed', cause: 'unexpected_response' })
  })

  it('treats a population with an NGBE kind as unexpected', async () => {
    fetchSpy.mockResolvedValue(json(200, { ...POPULATION, kind: NGBE.kind }))

    await expect(resolve(POPULATION_SELECTION)).resolves.toEqual({ kind: 'failed', cause: 'unexpected_response' })
  })

  it.each([
    [400, 'invalid_request'],
    [404, 'result_unavailable'],
    [503, 'source_unavailable'],
    [503, 'busy'],
  ] as const)('classifies %d %s as a refusal', async (status, code) => {
    fetchSpy.mockResolvedValue(json(status, { code }))

    await expect(resolve()).resolves.toEqual({ kind: 'refused', code })
  })

  it.each([
    ['a 201 with a valid name', () => json(201, NGBE)],
    ['a 404 busy', () => json(404, { code: 'busy' })],
    ['a 400 result_unavailable', () => json(400, { code: 'result_unavailable' })],
    ['a 503 invalid_request', () => json(503, { code: 'invalid_request' })],
    ['a 422 outside_galicia', () => json(422, { code: 'outside_galicia' })],
    ['a 404 without code', () => json(404, {})],
    ['a 500 error', () => json(500, { status: 'error' })],
    ['a 502 HTML page', () => new Response('<html>Bad gateway at 10.0.0.7</html>', { status: 502 })],
    ['an unreadable 200 body', () => new Response('{"source":', { status: 200, headers: { 'Content-Type': 'application/json' } })],
  ])('treats %s as unexpected without exposing it', async (_, response) => {
    fetchSpy.mockResolvedValue(response())

    await expect(resolve()).resolves.toEqual({ kind: 'failed', cause: 'unexpected_response' })
  })

  it('classifies a rejected transport without exposing its message', async () => {
    fetchSpy.mockRejectedValue(new TypeError('fetch http://10.0.0.7/api failed'))

    await expect(resolve()).resolves.toEqual({ kind: 'failed', cause: 'network' })
  })
})

describe('requestGeographicNameResolution lifecycle', () => {
  it('times out after ten seconds and aborts the transport', async () => {
    vi.useFakeTimers()
    fetchSpy.mockImplementation(pendingUntilAborted)
    let settled = false
    const outcome = resolve().finally(() => { settled = true })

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
    const outcome = resolve(NGBE_SELECTION, controller.signal)
    await vi.advanceTimersByTimeAsync(0)

    controller.abort()

    await expect(outcome).resolves.toEqual({ kind: 'aborted' })
    expect(fetchSpy.mock.calls[0]![0].signal.aborted).toBe(true)
    expect(vi.getTimerCount()).toBe(0)
  })

  it.each([
    ['a success', () => json(200, NGBE)],
    ['a refusal', () => json(404, { code: 'result_unavailable' })],
    ['an unexpected response', () => json(500, {})],
  ])('lets cancellation win over %s that a transport ignoring it delivers later', async (_, response) => {
    vi.useFakeTimers()
    const settle = controlledTransport()
    const controller = new AbortController()
    const outcome = resolve(NGBE_SELECTION, controller.signal)
    await vi.advanceTimersByTimeAsync(0)

    controller.abort()
    settle(response())

    await expect(outcome).resolves.toEqual({ kind: 'aborted' })
    expect(vi.getTimerCount()).toBe(0)
  })

  it('lets the deadline win over a success a transport ignoring it delivers later', async () => {
    vi.useFakeTimers()
    const settle = controlledTransport()
    const outcome = resolve()
    await vi.advanceTimersByTimeAsync(10_000)

    settle(json(200, NGBE))

    await expect(outcome).resolves.toEqual({ kind: 'failed', cause: 'timeout' })
    expect(vi.getTimerCount()).toBe(0)
  })

  it.each([
    ['a success', () => fetchSpy.mockResolvedValue(json(200, NGBE))],
    ['a refusal', () => fetchSpy.mockResolvedValue(json(503, { code: 'busy' }))],
    ['an unexpected response', () => fetchSpy.mockResolvedValue(json(500, {}))],
    ['a transport failure', () => fetchSpy.mockRejectedValue(new TypeError('offline'))],
  ])('releases its deadline and caller listener after %s', async (_, arrange) => {
    vi.useFakeTimers()
    arrange()
    const controller = new AbortController()

    await resolve(NGBE_SELECTION, controller.signal)

    expect(vi.getTimerCount()).toBe(0)
    controller.abort()
    expect(fetchSpy.mock.calls[0]![0].signal.aborted).toBe(false)
  })

  it('makes only the resolution request and writes no browser storage', async () => {
    fetchSpy.mockResolvedValue(json(200, NGBE))
    const setItem = vi.spyOn(Storage.prototype, 'setItem')

    await resolve()

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    expect(new URL(fetchSpy.mock.calls[0]![0].url, window.location.href).pathname).toBe('/api/v1/geographic-name-resolutions')
    expect(setItem).not.toHaveBeenCalled()
    setItem.mockRestore()
  })
})
