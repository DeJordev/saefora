// @vitest-environment node
import { EventEmitter } from 'node:events'

import type { BrowserContext, Request } from '@playwright/test'
import { describe, expect, it } from 'vitest'

import {
  evaluationAnswer,
  evaluationRefusal,
  evaluationRequest,
  fixedNow,
  nameSelections,
  resolutionAnswer,
  searchAnswer,
  searchRequest,
} from './support/location-answers'
import { evaluationPath, LocationFixture, resolutionPath, searchPath } from './support/location-fixtures'
import { defaultStyleURL } from './support/location-map-fixtures'

const origin = 'http://127.0.0.1:4173'
const evaluationURL = `${origin}${evaluationPath}`
const unavailable = 'Failed to load resource: the server responded with a status of 503 (Service Unavailable)'

type FakeRequest = ReturnType<typeof request>
type Fulfilment = { status: number, json?: unknown, body?: string }
type FakeRoute = { request: () => FakeRequest, fulfill: (response: Fulfilment) => Promise<void>, abort: (reason: string) => Promise<void> }
type Installed = { matches: (url: URL) => boolean, handle: (route: FakeRoute) => Promise<void> }

function request(url: string, method = 'GET', body: string | null = null) {
  return { url: () => url, method: () => method, postData: () => body, failure: () => ({ errorText: 'net::ERR_ABORTED' }) }
}

function post(path: string, payload: unknown) {
  return request(`${origin}${path}`, 'POST', JSON.stringify(payload))
}

// Emits the same observations as BrowserContext and dispatches requests to
// the installed routes, without launching a browser. The real Chromium proof
// verifies the event data.
async function installedFixture(options: { drainMs?: number } = {}) {
  const events = new EventEmitter()
  const state = { routes: [] as Installed[], removed: false, fixedTime: undefined as unknown, removal: async () => {} }
  const context = Object.assign(events, {
    route: async (matches: Installed['matches'], handle: Installed['handle']) => { state.routes.push({ matches, handle }) },
    unrouteAll: async () => {
      state.removed = true
      await state.removal()
    },
    clock: { setFixedTime: async (time: unknown) => { state.fixedTime = time } },
  }) as unknown as BrowserContext
  const fixture = new LocationFixture(context, origin, options)
  await fixture.install()

  /** Sends one request through the route that owns its URL and returns what the route did with it. */
  function send(sent: FakeRequest, behaviour: Partial<FakeRoute> = {}) {
    const outcome = { fulfilled: [] as Fulfilment[], aborted: [] as string[] }
    const owner = state.routes.find(({ matches }) => matches(new URL(sent.url())))
    if (owner === undefined) throw new Error(`no route owns ${sent.url()}`)
    const handled = owner.handle({
      request: () => sent,
      fulfill: async (response) => { outcome.fulfilled.push(response) },
      abort: async (reason) => { outcome.aborted.push(reason) },
      ...behaviour,
    })
    return { outcome, handled }
  }
  return { events, fixture, state, send }
}

function consoleError(events: EventEmitter, text: string, url: string) {
  events.emit('console', { type: () => 'error', text: () => text, location: () => ({ url }) })
}

function response(events: EventEmitter, status: number, url: string) {
  events.emit('response', { status: () => status, url: () => url })
}

describe('location API scripts', () => {
  it('fixes the browser clock and answers a matching request with its scripted answer', async () => {
    const { fixture, state, send } = await installedFixture()
    const answer = evaluationAnswer(evaluationRequest(4))
    fixture.answerEvaluation(evaluationRequest(4), answer)

    const { outcome, handled } = send(post(evaluationPath, evaluationRequest(4)))
    await handled

    expect(state.fixedTime).toBe(fixedNow)
    expect(outcome.aborted).toEqual([])
    expect(outcome.fulfilled).toEqual([expect.objectContaining({ status: 200, json: answer.body })])
    expect(() => fixture.expectClean()).not.toThrow()
  })

  it('answers each endpoint from its own ordered script', async () => {
    const { fixture, send } = await installedFixture()
    const { population, ngbe } = nameSelections()
    fixture.answerResolution(population, resolutionAnswer(population))
    fixture.answerResolution(ngbe, resolutionAnswer(ngbe))
    fixture.answerSearch(searchRequest(), searchAnswer())

    const early = send(post(resolutionPath, ngbe))
    const search = send(post(searchPath, searchRequest()))
    const first = send(post(resolutionPath, population))
    const second = send(post(resolutionPath, ngbe))
    await Promise.all([early.handled, search.handled, first.handled, second.handled])

    expect(early.outcome.aborted).toEqual(['blockedbyclient'])
    expect(search.outcome.fulfilled[0]?.json).toEqual(searchAnswer().body)
    expect(first.outcome.fulfilled[0]?.json).toEqual(resolutionAnswer(population).body)
    expect(second.outcome.fulfilled[0]?.json).toEqual(resolutionAnswer(ngbe).body)
    expect(() => fixture.expectClean()).toThrow(/unscripted API requests/)
  })

  it.each([
    ['another duration', post(evaluationPath, evaluationRequest(6))],
    ['another coordinate', post(evaluationPath, { ...evaluationRequest(), latitude: 43 })],
    ['an extra field', post(evaluationPath, { ...evaluationRequest(), refresh: true })],
    ['a body that is not JSON', request(evaluationURL, 'POST', 'latitude=42.8806')],
    ['no body', request(evaluationURL, 'POST')],
    ['another method', request(evaluationURL, 'GET')],
    ['a query string', request(`${evaluationURL}?durationHours=2`, 'POST', JSON.stringify(evaluationRequest()))],
    ['an endpoint without a script', post(searchPath, searchRequest())],
    ['an unknown API path', request(`${origin}/api/v1/routes`)],
  ])('aborts %s without consuming the scripted answer', async (_, sent) => {
    const { fixture, send } = await installedFixture()
    fixture.answerEvaluation(evaluationRequest(), evaluationAnswer(evaluationRequest()))

    const { outcome, handled } = send(sent)
    await handled

    expect(outcome).toEqual({ fulfilled: [], aborted: ['blockedbyclient'] })
    expect(() => fixture.expectClean()).toThrow(/unscripted API requests[^]*scripted answers never requested/)
  })

  it('rejects a request beyond the scripted ones', async () => {
    const { fixture, send } = await installedFixture()
    fixture.answerEvaluation(evaluationRequest(), evaluationAnswer(evaluationRequest()))

    await send(post(evaluationPath, evaluationRequest())).handled
    const extra = send(post(evaluationPath, evaluationRequest()))
    await extra.handled

    expect(extra.outcome.aborted).toEqual(['blockedbyclient'])
    expect(() => fixture.expectClean()).toThrow(/unscripted API requests/)
  })

  it('rejects a test that scripted nothing unless it declares API silence', async () => {
    const silent = await installedFixture()
    expect(() => silent.fixture.expectClean()).toThrow(/no scripted answer/)

    silent.fixture.expectNoApiRequests()
    expect(() => silent.fixture.expectClean()).not.toThrow()

    await silent.send(post(evaluationPath, evaluationRequest())).handled
    expect(() => silent.fixture.expectClean()).toThrow(/unscripted API requests/)
  })

  it('rejects a fixture that was never installed', () => {
    const fixture = new LocationFixture(new EventEmitter() as unknown as BrowserContext, origin)
    fixture.expectNoApiRequests()
    expect(() => fixture.expectClean()).toThrow(/never installed/)
  })
})

describe('location observations', () => {
  it.each([
    ['a console error', /console errors/, (events: EventEmitter) => consoleError(events, 'Unexpected application failure', `${origin}/_nuxt/entry.js`)],
    ['a runtime error', /page errors/, (events: EventEmitter) => events.emit('weberror', { error: () => new Error('Unexpected runtime failure') })],
    ['an unsuccessful response', /unsuccessful responses/, (events: EventEmitter) => response(events, 404, `${origin}/missing.js`)],
    ['a failed request', /failed requests/, (events: EventEmitter) => events.emit('requestfailed', request(`${origin}/_nuxt/entry.js`))],
    ['a request that left the site', /external requests/, (_: EventEmitter, send: Awaited<ReturnType<typeof installedFixture>>['send']) => send(request('https://example.org/track')).handled],
  ])('rejects %s nobody expected', async (_, problem, emit) => {
    const { events, fixture, send } = await installedFixture()
    fixture.expectNoApiRequests()
    await emit(events, send)
    expect(() => fixture.expectClean()).toThrow(problem)
  })

  it('ignores console messages that are not errors', async () => {
    const { events, fixture } = await installedFixture()
    fixture.expectNoApiRequests()
    events.emit('console', { type: () => 'warning', text: () => 'Slow frame', location: () => ({ url: origin }) })
    expect(() => fixture.expectClean()).not.toThrow()
  })

  async function refused() {
    const installed = await installedFixture()
    installed.fixture.answerEvaluation(evaluationRequest(), evaluationRefusal('busy'))
    await installed.send(post(evaluationPath, evaluationRequest())).handled
    response(installed.events, 503, evaluationURL)
    return installed
  }

  it('admits the response and resource diagnostic of a scripted refusal', async () => {
    const { events, fixture } = await refused()
    consoleError(events, unavailable, evaluationURL)
    expect(() => fixture.expectClean()).not.toThrow()
  })

  it.each([
    ['an unrelated console error at the refused URL', 'Unexpected application failure', evaluationURL],
    ['a diagnostic with another status', unavailable.replace('503', '500'), evaluationURL],
    ['a diagnostic at another URL', unavailable, `${origin}${searchPath}`],
  ])('still rejects %s', async (_, text, url) => {
    const { events, fixture } = await refused()
    consoleError(events, text, url)
    expect(() => fixture.expectClean()).toThrow(/console errors/)
  })

  it('still rejects another status at the refused URL', async () => {
    const { events, fixture } = await refused()
    response(events, 500, evaluationURL)
    expect(() => fixture.expectClean()).toThrow(/unsuccessful responses/)
  })

  it('admits a failing map style only once its failure was requested and happened', async () => {
    const { events, fixture, send } = await installedFixture()
    fixture.expectNoApiRequests()
    fixture.failMapStyle()
    expect(() => fixture.expectClean()).toThrow(/expected failures that never happened/)

    const { outcome, handled } = send(request(defaultStyleURL))
    await handled
    response(events, 500, defaultStyleURL)

    expect(outcome.fulfilled).toEqual([{ status: 500, body: '' }])
    expect(fixture.cartography.styleRequests).toEqual([defaultStyleURL])
    expect(() => fixture.expectClean()).not.toThrow()
  })

  it('admits only the exact request a test declared as abandoned by the page', async () => {
    const { events, fixture } = await installedFixture()
    fixture.expectNoApiRequests()
    const owned = request(evaluationURL)
    events.emit('requestfailed', owned)
    expect(() => fixture.expectClean()).toThrow(/failed requests/)

    fixture.expectFailures({ abortedRequests: [owned as unknown as Request] })
    expect(() => fixture.expectClean()).not.toThrow()

    const reset = { ...request(evaluationURL), failure: () => ({ errorText: 'net::ERR_CONNECTION_RESET' }) }
    events.emit('requestfailed', reset)
    expect(() => fixture.expectClean()).toThrow(/failed requests/)
  })

  it('rejects a second aborted request at the same declared URL', async () => {
    const { events, fixture } = await installedFixture()
    fixture.expectNoApiRequests()
    const owned = request(evaluationURL)
    events.emit('requestfailed', owned)
    fixture.expectFailures({ abortedRequests: [owned as unknown as Request] })
    events.emit('requestfailed', request(evaluationURL))
    expect(() => fixture.expectClean()).toThrow(/failed requests/)
  })

  it('rejects a declared failure that never happened', async () => {
    const { fixture } = await installedFixture()
    fixture.expectNoApiRequests()
    fixture.expectFailures({ abortedRequests: [request(evaluationURL) as unknown as Request], responses: [{ status: 503, url: evaluationURL }] })
    expect(() => fixture.expectClean()).toThrow(/expected failures that never happened[^]*503[^]*ERR_ABORTED/)
  })
})

describe('location held answers', () => {
  it('signals the held request, withholds its answer until released and signals delivery', async () => {
    const { fixture, send } = await installedFixture()
    const hold = fixture.hold()
    fixture.answerEvaluation(evaluationRequest(), evaluationAnswer(evaluationRequest()), hold)
    const progress: string[] = []
    void hold.requested.then(() => progress.push('requested'))
    void hold.settled.then(() => progress.push('settled'))

    const { outcome, handled } = send(post(evaluationPath, evaluationRequest()))
    await hold.requested
    expect(outcome.fulfilled).toEqual([])
    expect(progress).toEqual(['requested'])

    hold.release()
    await hold.settled
    await handled
    expect(outcome.fulfilled).toHaveLength(1)
    expect(progress).toEqual(['requested', 'settled'])
    expect(() => fixture.expectClean()).not.toThrow()
  })

  it('tolerates delivering late to a request the page abandoned, when declared', async () => {
    const { events, fixture, send } = await installedFixture()
    const hold = fixture.hold()
    fixture.answerEvaluation(evaluationRequest(), evaluationAnswer(evaluationRequest()), hold)
    const sent = post(evaluationPath, evaluationRequest())
    send(sent, { fulfill: async () => { throw new Error('Route is already handled') } })
    await hold.requested

    hold.release()
    await hold.settled
    events.emit('requestfailed', sent)

    expect(() => fixture.expectClean()).toThrow(/failed requests/)
    fixture.expectFailures({ abortedRequests: [sent as unknown as Request] })
    await expect(fixture.dispose()).resolves.toBeUndefined()
  })

  it('rejects a hold created by another fixture', async () => {
    const first = await installedFixture()
    const second = await installedFixture()
    expect(() => second.fixture.answerSearch(searchRequest(), searchAnswer(), first.fixture.hold()))
      .toThrow(/hold of another fixture/)
  })

  it('keeps the scripts and observations of each fixture apart', async () => {
    const first = await installedFixture()
    const second = await installedFixture()
    first.fixture.answerEvaluation(evaluationRequest(), evaluationAnswer(evaluationRequest()))
    second.fixture.expectNoApiRequests()
    first.events.emit('weberror', { error: () => new Error('Only in the first test') })

    const stray = second.send(post(evaluationPath, evaluationRequest()))
    await stray.handled

    expect(stray.outcome.aborted).toEqual(['blockedbyclient'])
    expect(() => first.fixture.expectClean()).toThrow(/page errors[^]*scripted answers never requested|scripted answers never requested[^]*page errors/)
    expect(() => second.fixture.expectClean()).toThrow(/^(?![^]*page errors)[^]*unscripted API requests/)
  })
})

describe('location fixture cleanup', () => {
  it('releases held answers, then removes its routes and listeners', async () => {
    const { events, fixture, state, send } = await installedFixture()
    const hold = fixture.hold()
    fixture.answerEvaluation(evaluationRequest(), evaluationAnswer(evaluationRequest()), hold)
    const { outcome } = send(post(evaluationPath, evaluationRequest()))

    await expect(fixture.dispose()).resolves.toBeUndefined()

    expect(outcome.fulfilled).toHaveLength(1)
    expect(state.removed).toBe(true)
    expect(events.eventNames()).toEqual([])
  })

  it('rejects errors emitted after the last explicit check', async () => {
    const { events, fixture } = await installedFixture()
    fixture.expectNoApiRequests()
    fixture.expectClean()
    events.emit('weberror', { error: () => new Error('Late application failure') })
    await expect(fixture.dispose()).rejects.toThrow(/page errors[^]*Late application failure/)
  })

  it('reports the late delivery failure of a released answer', async () => {
    const { fixture, send } = await installedFixture()
    fixture.answerEvaluation(evaluationRequest(), evaluationAnswer(evaluationRequest()), fixture.hold())
    send(post(evaluationPath, evaluationRequest()), { fulfill: async () => { throw new Error('Late handler failure') } })
    await expect(fixture.dispose()).rejects.toThrow(/API route handler errors[^]*Late handler failure/)
  })

  it('stops waiting for a handler that never settles and still cleans up', async () => {
    const { events, fixture, state, send } = await installedFixture({ drainMs: 5 })
    fixture.answerEvaluation(evaluationRequest(), evaluationAnswer(evaluationRequest()))
    send(post(evaluationPath, evaluationRequest()), { fulfill: () => new Promise<void>(() => {}) })

    await expect(fixture.dispose()).rejects.toThrow(/still pending after 5 ms/)
    expect(state.removed).toBe(true)
    expect(events.eventNames()).toEqual([])
  })

  it('reports errors emitted while routes are being removed', async () => {
    const { events, fixture, state } = await installedFixture()
    fixture.expectNoApiRequests()
    state.removal = async () => { events.emit('weberror', { error: () => new Error('During route removal') }) }
    await expect(fixture.dispose()).rejects.toThrow(/page errors[^]*During route removal/)
    expect(events.eventNames()).toEqual([])
  })

  it('reports a cleanup failure alongside the observed one instead of replacing it', async () => {
    const { events, fixture, state, send } = await installedFixture()
    fixture.expectNoApiRequests()
    state.removal = async () => { throw new Error('Context already closed') }
    events.emit('weberror', { error: () => new Error('Original failure') })
    const rejected = send(request(`${origin}/api/v1/routes`), { abort: async () => { throw new Error('Route abort failed') } })
    void rejected.handled.catch(() => {}) // dispose owns and reports this rejection.

    await expect(fixture.dispose()).rejects.toThrow(/Original failure[^]*Route abort failed[^]*Context already closed/)
    expect(events.eventNames()).toEqual([])
  })
})
