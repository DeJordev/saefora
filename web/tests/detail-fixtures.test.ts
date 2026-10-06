// @vitest-environment node
import { EventEmitter } from 'node:events'

import type { Page } from '@playwright/test'
import { describe, expect, it } from 'vitest'

import { readyAnswer, reviewedRoute } from './support/detail-evaluations'
import { DetailFixture } from './support/detail-fixtures'

const origin = 'http://127.0.0.1'
const evaluationURL = `${origin}/api/v1/routes/${reviewedRoute.id}/evaluation`
const listURL = `${origin}/api/v1/routes?limit=20`
const unavailable = 'Failed to load resource: the server responded with a status of 503 (Service Unavailable)'

type FakeRoute = { request: () => { url: () => string; method: () => string }; fulfill?: () => Promise<void>; abort?: (reason: string) => Promise<void> }

// Emits the same observations as Page and captures the route handler, without
// launching a browser. Real Chromium scenarios verify the event data.
async function installedFixture() {
  const events = new EventEmitter()
  const page = events as unknown as Page
  const state = { removed: false, answer: undefined as unknown as (route: FakeRoute) => Promise<void> }
  page.route = (async (_url: unknown, handler: (route: FakeRoute) => Promise<void>) => { state.answer = handler }) as Page['route']
  page.unrouteAll = async () => { state.removed = true }
  const fixture = new DetailFixture(page)
  await fixture.install()
  return { events, fixture, state }
}

function route(url: string, outcome: { fulfilled?: string[]; aborted?: string[] } = {}, method = 'GET'): FakeRoute {
  return {
    request: () => ({ url: () => url, method: () => method }),
    fulfill: async () => { outcome.fulfilled?.push(url) },
    abort: async (reason) => { outcome.aborted?.push(reason) },
  }
}

function failedRequest(events: EventEmitter, url: string, errorText: string) {
  events.emit('requestfailed', { url: () => url, failure: () => ({ errorText }) })
}

describe('detail API scripts', () => {
  it('answers scripted evaluations in order and aborts every other API request', async () => {
    const { fixture, state } = await installedFixture()
    fixture.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
    const outcome = { fulfilled: [] as string[], aborted: [] as string[] }

    await state.answer(route(`${origin}/api/v1/routes/00000000-0000-4000-8000-0000000000ff/evaluation`, outcome))
    await state.answer(route(`${evaluationURL}?refresh=1`, outcome))
    await state.answer(route(evaluationURL, outcome, 'POST'))
    await state.answer(route(evaluationURL, outcome))
    await state.answer(route(evaluationURL, outcome))

    expect(outcome.fulfilled).toEqual([evaluationURL])
    expect(outcome.aborted).toEqual(['blockedbyclient', 'blockedbyclient', 'blockedbyclient', 'blockedbyclient'])
    expect(fixture.evaluationRequests).toBe(1)
    expect(() => fixture.expectClean()).toThrow(/unscripted API requests/)
  })

  it('answers a list request only with its exact query', async () => {
    const { fixture, state } = await installedFixture()
    fixture.answerList({ limit: '20' }, { items: [] })
    const outcome = { fulfilled: [] as string[], aborted: [] as string[] }

    await state.answer(route(`${listURL}&maxDurationMinutes=240`, outcome))
    await state.answer(route(listURL, outcome))

    expect(outcome.fulfilled).toEqual([listURL])
    expect(() => fixture.expectClean()).toThrow(/unscripted API requests/)
  })

  it('rejects a scripted answer that was never requested', async () => {
    const { fixture } = await installedFixture()
    fixture.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute))
    expect(() => fixture.expectClean()).toThrow(/scripted evaluation answers requested/)
  })
})

describe('detail induced failures', () => {
  const induced = { responses: [{ status: 503, url: evaluationURL }] }

  it('accepts the resource diagnostic of an explicitly induced HTTP failure', async () => {
    const { events, fixture } = await installedFixture()
    events.emit('response', { status: () => 503, url: () => evaluationURL })
    events.emit('console', { type: () => 'error', text: () => unavailable, location: () => ({ url: evaluationURL }) })
    expect(() => fixture.expectClean(induced)).not.toThrow()
  })

  it.each([
    ['an unrelated console error at the induced URL', 'Unexpected application failure', evaluationURL],
    ['a diagnostic with another status', unavailable.replace('503', '500'), evaluationURL],
    ['a diagnostic at another URL', unavailable, listURL],
  ])('rejects %s', async (_, text, location) => {
    const { events, fixture } = await installedFixture()
    events.emit('response', { status: () => 503, url: () => evaluationURL })
    events.emit('console', { type: () => 'error', text: () => text, location: () => ({ url: location }) })
    expect(() => fixture.expectClean(induced)).toThrow(/console errors/)
  })

  it('rejects an unsuccessful response that was not induced', async () => {
    const { events, fixture } = await installedFixture()
    events.emit('response', { status: () => 500, url: () => evaluationURL })
    expect(() => fixture.expectClean(induced)).toThrow(/unsuccessful responses/)
  })

  it('accepts only the exact request a test aborted on purpose', async () => {
    const { events, fixture } = await installedFixture()
    failedRequest(events, evaluationURL, 'net::ERR_ABORTED')
    expect(() => fixture.expectClean({ abortedRequests: [evaluationURL] })).not.toThrow()
    expect(() => fixture.expectClean()).toThrow(/failed requests/)
    expect(() => fixture.expectClean({ abortedRequests: [listURL] })).toThrow(/failed requests/)
  })

  it('rejects a failure other than an abort at the induced URL', async () => {
    const { events, fixture } = await installedFixture()
    failedRequest(events, evaluationURL, 'net::ERR_CONNECTION_RESET')
    expect(() => fixture.expectClean({ abortedRequests: [evaluationURL] })).toThrow(/failed requests/)
  })
})

describe('detail fixture cleanup', () => {
  it('rejects errors emitted after the last explicit observation check', async () => {
    const { events, fixture } = await installedFixture()
    fixture.expectClean()
    events.emit('pageerror', new Error('Late application failure'))
    await expect(fixture.dispose()).rejects.toThrow(/page errors/)
  })

  it('releases a held answer and reports its late handler failure', async () => {
    const { fixture, state } = await installedFixture()
    fixture.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute), fixture.hold())
    const pending = state.answer({ ...route(evaluationURL), fulfill: async () => { throw new Error('Late handler failure') } })
    fixture.expectClean()
    await expect(fixture.dispose()).rejects.toThrow(/API route handler errors/)
    await pending
  })

  it('tolerates the fulfilment failure of a request the page itself aborted', async () => {
    const { events, fixture, state } = await installedFixture()
    const hold = fixture.hold()
    fixture.answerEvaluation(reviewedRoute.id, readyAnswer(reviewedRoute), hold)
    const request = { url: () => evaluationURL, method: () => 'GET', failure: () => ({ errorText: 'net::ERR_ABORTED' }) }
    const pending = state.answer({ request: () => request, fulfill: async () => { throw new Error('Route is already handled') } })
    events.emit('requestfailed', request)
    hold.release()
    await pending
    fixture.expectClean({ abortedRequests: [evaluationURL] })
    await expect(fixture.dispose()).resolves.toBeUndefined()
  })

  it('removes its routes even when a pending handler rejects', async () => {
    const { fixture, state } = await installedFixture()
    const pending = state.answer({ ...route(evaluationURL), abort: async () => { throw new Error('Route abort failed') } })
    void pending.catch(() => {}) // dispose owns and reports this rejection.
    await expect(fixture.dispose()).rejects.toThrow('Route abort failed')
    expect(state.removed, 'routes removed after failed handler').toBe(true)
  })
})
