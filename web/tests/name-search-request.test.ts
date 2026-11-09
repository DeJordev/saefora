import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { requestGeographicNameSearch } from '../app/locationexperience/name-search-request'

type Fields = Record<string, unknown>

const POPULATION: Fields = {
  source: 'cartociudad_population',
  id: '0001503',
  name: 'Santiago de Compostela',
  kind: { code: 'population' },
  municipality: 'Santiago de Compostela',
  province: 'A Coruña',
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

function found(results: unknown[], mayBeIncomplete = false): Response {
  return json(200, { results, mayBeIncomplete })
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

function search(text = 'Pindo', signal = new AbortController().signal) {
  return requestGeographicNameSearch(text, signal)
}

beforeEach(() => {
  fetchSpy = vi.fn<(request: Request) => Promise<Response>>()
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('requestGeographicNameSearch request', () => {
  it('posts the trimmed text once as same-origin JSON without a query string', async () => {
    fetchSpy.mockResolvedValue(found([]))

    await search('  Monte Pindo ')

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    const request = fetchSpy.mock.calls[0]![0]
    const url = new URL(request.url, window.location.href)
    expect(request.method).toBe('POST')
    expect(url.origin).toBe(window.location.origin)
    expect(url.pathname).toBe('/api/v1/geographic-name-searches')
    expect(url.search).toBe('')
    expect(request.headers.get('Content-Type')).toBe('application/json')
    expect(JSON.parse(await request.text())).toEqual({ text: 'Monte Pindo' })
  })

  it('keeps accents and composition exactly as typed', async () => {
    fetchSpy.mockResolvedValue(found([]))
    const decomposed = 'Ribeira Sacra Oúrense'

    await search(decomposed)

    expect(JSON.parse(await fetchSpy.mock.calls[0]![0].text())).toEqual({ text: decomposed })
  })

  it.each([
    ['two code points', 'Óa'],
    ['two astral code points', '𝔸𝔹'],
    ['one hundred code points', 'á'.repeat(100)],
  ])('accepts %s', async (_, text) => {
    fetchSpy.mockResolvedValue(found([]))

    await expect(search(text)).resolves.toEqual({ kind: 'found', response: { results: [], mayBeIncomplete: false } })
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it.each([
    ['empty text', ''],
    ['blank text', ' \t　 '],
    ['one code point after trimming', '  a  '],
    ['one astral code point', '𝔸'],
    ['101 code points', 'á'.repeat(101)],
    ['a control character', 'Pin\u0007do'],
    ['an inner line break', 'Monte\nPindo'],
    ['an unpaired surrogate', 'Pindo\ud800'],
  ])('refuses %s as invalid without a request', async (_, text) => {
    await expect(search(text)).resolves.toEqual({ kind: 'refused', code: 'invalid_request' })
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('does not start a request for an already cancelled search', async () => {
    const controller = new AbortController()
    controller.abort()

    await expect(search('Pindo', controller.signal)).resolves.toEqual({ kind: 'aborted' })
    expect(fetchSpy).not.toHaveBeenCalled()
  })
})

describe('requestGeographicNameSearch recognition', () => {
  it('returns mixed results in server order with their optional metadata', async () => {
    const bare = { source: 'cartociudad_population', id: 'pop:7', name: 'Pindo', kind: { code: 'population' } }
    fetchSpy.mockResolvedValue(found([NGBE, POPULATION, bare]))

    await expect(search()).resolves.toEqual({
      kind: 'found',
      response: { results: [NGBE, POPULATION, bare], mayBeIncomplete: false },
    })
  })

  it('keeps leading zeros in source identifiers', async () => {
    fetchSpy.mockResolvedValue(found([POPULATION, NGBE]))

    const outcome = await search()

    expect(outcome.kind === 'found' && outcome.response.results.map((result) => result.id)).toEqual(['0001503', '000123'])
  })

  it.each([
    ['an empty complete list', [], false],
    ['an empty incomplete list', [], true],
    ['an incomplete list', [NGBE], true],
    ['ten results', Array.from({ length: 10 }, (_, index) => ({ ...NGBE, id: String(index) })), false],
  ])('recognizes %s as a success', async (_, results, mayBeIncomplete) => {
    fetchSpy.mockResolvedValue(found(results, mayBeIncomplete))

    await expect(search()).resolves.toEqual({ kind: 'found', response: { results, mayBeIncomplete } })
  })

  it.each([
    ['a missing body', null],
    ['missing incompleteness', { results: [] }],
    ['textual incompleteness', { results: [], mayBeIncomplete: 'false' }],
    ['missing results', { mayBeIncomplete: false }],
    ['eleven results', { results: Array.from({ length: 11 }, () => NGBE), mayBeIncomplete: true }],
  ])('rejects an envelope with %s', async (_, payload) => {
    fetchSpy.mockResolvedValue(json(200, payload))

    await expect(search()).resolves.toEqual({ kind: 'failed', cause: 'unexpected_response' })
  })

  it.each([
    ['an unknown source', { ...NGBE, source: 'nominatim' }],
    ['a population with an NGBE kind', { ...POPULATION, kind: NGBE.kind }],
    ['an NGBE item with a population kind', { ...NGBE, kind: { code: 'population' } }],
    ['a population with a point', { ...POPULATION, coordinate: NGBE.coordinate }],
    ['an NGBE item without a point', { ...NGBE, coordinate: undefined }],
    ['an NGBE point out of range', { ...NGBE, coordinate: { latitude: 91, longitude: -8 } }],
    ['an NGBE point with a textual latitude', { ...NGBE, coordinate: { latitude: '42.8', longitude: -8 } }],
    ['an NGBE class without code', { ...NGBE, kind: { code: 'ngbe' } }],
    ['a malformed NGBE class', { ...NGBE, kind: { code: 'ngbe', ngbeCode: '2..8' } }],
    ['a numeric NGBE id', { ...NGBE, id: 123 }],
    ['a non-digit NGBE id', { ...NGBE, id: 'a123' }],
    ['a 21-digit NGBE id', { ...NGBE, id: '1'.repeat(21) }],
    ['a population id with a slash', { ...POPULATION, id: '15/078' }],
    ['a 65-character population id', { ...POPULATION, id: 'a'.repeat(65) }],
    ['an empty name', { ...POPULATION, name: '' }],
    ['a missing name', { ...POPULATION, name: undefined }],
    ['an empty municipality', { ...POPULATION, municipality: '' }],
    ['a numeric province', { ...NGBE, province: 15 }],
  ])('rejects the whole response for %s', async (_, entry) => {
    fetchSpy.mockResolvedValue(found([POPULATION, entry]))

    await expect(search()).resolves.toEqual({ kind: 'failed', cause: 'unexpected_response' })
  })

  it.each([
    [400, 'invalid_request'],
    [503, 'source_unavailable'],
    [503, 'busy'],
  ] as const)('classifies %d %s as a refusal', async (status, code) => {
    fetchSpy.mockResolvedValue(json(status, { code }))

    await expect(search()).resolves.toEqual({ kind: 'refused', code })
  })

  it.each([
    ['a 201 with a valid list', () => json(201, { results: [NGBE], mayBeIncomplete: false })],
    ['a 202 with a valid empty list', () => json(202, { results: [], mayBeIncomplete: false })],
    ['a 206 with a valid list', () => json(206, { results: [NGBE], mayBeIncomplete: true })],
    ['a 400 busy', () => json(400, { code: 'busy' })],
    ['a 503 invalid_request', () => json(503, { code: 'invalid_request' })],
    ['a 422 outside_galicia', () => json(422, { code: 'outside_galicia' })],
    ['a 400 without code', () => json(400, {})],
    ['a 500 error', () => json(500, { status: 'error' })],
    ['a 502 HTML page', () => new Response('<html>Bad gateway at 10.0.0.7</html>', { status: 502 })],
    ['an unreadable 200 body', () => new Response('{"results":', { status: 200, headers: { 'Content-Type': 'application/json' } })],
  ])('treats %s as unexpected without exposing it', async (_, response) => {
    fetchSpy.mockResolvedValue(response())

    await expect(search()).resolves.toEqual({ kind: 'failed', cause: 'unexpected_response' })
  })

  it('classifies a rejected transport without exposing its message', async () => {
    fetchSpy.mockRejectedValue(new TypeError('fetch http://10.0.0.7/api failed'))

    await expect(search()).resolves.toEqual({ kind: 'failed', cause: 'network' })
  })
})

describe('requestGeographicNameSearch lifecycle', () => {
  it('times out after ten seconds and aborts the transport', async () => {
    vi.useFakeTimers()
    fetchSpy.mockImplementation(pendingUntilAborted)
    let settled = false
    const outcome = search().finally(() => { settled = true })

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
    const outcome = search('Pindo', controller.signal)
    await vi.advanceTimersByTimeAsync(0)

    controller.abort()

    await expect(outcome).resolves.toEqual({ kind: 'aborted' })
    expect(fetchSpy.mock.calls[0]![0].signal.aborted).toBe(true)
    expect(vi.getTimerCount()).toBe(0)
  })

  it.each([
    ['a success', () => found([NGBE])],
    ['a refusal', () => json(503, { code: 'busy' })],
    ['an unexpected response', () => json(500, {})],
  ])('lets cancellation win over %s that a transport ignoring it delivers later', async (_, response) => {
    vi.useFakeTimers()
    const settle = controlledTransport()
    const controller = new AbortController()
    const outcome = search('Pindo', controller.signal)
    await vi.advanceTimersByTimeAsync(0)

    controller.abort()
    settle(response())

    await expect(outcome).resolves.toEqual({ kind: 'aborted' })
    expect(vi.getTimerCount()).toBe(0)
  })

  it('lets the deadline win over a success a transport ignoring it delivers later', async () => {
    vi.useFakeTimers()
    const settle = controlledTransport()
    const outcome = search()
    await vi.advanceTimersByTimeAsync(10_000)

    settle(found([NGBE]))

    await expect(outcome).resolves.toEqual({ kind: 'failed', cause: 'timeout' })
    expect(vi.getTimerCount()).toBe(0)
  })

  it.each([
    ['a success', () => fetchSpy.mockResolvedValue(found([NGBE]))],
    ['a refusal', () => fetchSpy.mockResolvedValue(json(400, { code: 'invalid_request' }))],
    ['an unexpected response', () => fetchSpy.mockResolvedValue(json(500, {}))],
    ['a transport failure', () => fetchSpy.mockRejectedValue(new TypeError('offline'))],
  ])('releases its deadline and caller listener after %s', async (_, arrange) => {
    vi.useFakeTimers()
    arrange()
    const controller = new AbortController()

    await search('Pindo', controller.signal)

    expect(vi.getTimerCount()).toBe(0)
    controller.abort()
    expect(fetchSpy.mock.calls[0]![0].signal.aborted).toBe(false)
  })
})
