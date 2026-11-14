/**
 * Test-owned browser fixture for the location pages.
 *
 * Each test receives its own `location` fixture, installed on the browser
 * context before navigation. It fixes the browser clock, answers the three
 * location endpoints from ordered per-endpoint scripts matched by method,
 * exact path and parsed payload, and aborts and reports every other API
 * request. Console and runtime errors, failed requests, unsuccessful
 * responses and requests leaving the site fail the test unless narrowly
 * expected: a scripted refusal admits its own response, and anything else
 * must identify the exact response or aborted request. Cleanup releases holds, drains handlers
 * within a bound, removes listeners and routes and checks once more.
 */
import { isDeepStrictEqual } from 'node:util'

import { test as base, type BrowserContext, type ConsoleMessage, type Request, type Response, type Route, type WebError } from '@playwright/test'

import type {
  GeographicNameResolutionApiError,
  GeographicNameResolutionRequest,
  GeographicNameSearchApiError,
  GeographicNameSearchRequest,
  GeographicNameSearchResponse,
  LocationApiError,
  LocationEvaluationRequest,
  LocationEvaluationResponse,
  ResolvedGeographicName,
} from '../../generated/types.gen'
import { fixedNow, type LocationAnswer } from './location-answers'
import { type LocationCartography, serveLocationCartography } from './location-map-fixtures'
import type { BrowserHTTPResponse } from './network'

export const evaluationPath = '/api/v1/location-evaluations'
export const searchPath = '/api/v1/geographic-name-searches'
export const resolutionPath = '/api/v1/geographic-name-resolutions'

/** An answer withheld until the test releases it. */
export type Hold = {
  /** Settles once the page has made the held request. */
  readonly requested: Promise<void>
  /** Settles once the answer was delivered, or its delivery failed. */
  readonly settled: Promise<void>
  release(): void
}

/**
 * Failures a test provokes on purpose: responses by status and exact URL, and
 * the exact request objects the page itself cancelled. One that never happens also fails.
 */
export type ExpectedFailures = { responses?: BrowserHTTPResponse[], abortedRequests?: Request[] }

type Signal = { promise: Promise<void>, resolve: () => void }
type OwnedHold = Hold & { readonly observed: Signal, readonly released: Signal, readonly delivered: Signal }
type Entry = { payload: unknown, answer: LocationAnswer<unknown>, hold?: OwnedHold }

function signal(): Signal {
  let resolve!: () => void
  const promise = new Promise<void>((done) => { resolve = done })
  return { promise, resolve }
}

function parsedPayload(request: Request): unknown {
  try {
    return JSON.parse(request.postData() ?? '')
  } catch {
    return undefined
  }
}

const responseKey = ({ status, url }: BrowserHTTPResponse) => `${status} ${url}`
const requestKey = (request: Request) => `${request.url()} ${request.failure()?.errorText ?? ''}`
const without = (values: readonly string[], excluded: readonly string[]) => values.filter((value) => !excluded.includes(value))
export class LocationFixture {
  readonly #context: BrowserContext
  readonly #origin: string
  readonly #drainMs: number
  readonly #scripts = new Map<string, { entries: Entry[], answered: number }>()
  readonly #holds: OwnedHold[] = []
  readonly #handling: Promise<void>[] = []
  readonly #failed = new Set<Request>()
  readonly #expected = { responses: [] as BrowserHTTPResponse[], abortedRequests: [] as Request[] }
  readonly #observed = {
    consoleErrors: [] as { text: string, url: string }[],
    pageErrors: [] as string[],
    failedRequests: [] as Request[],
    unsuccessfulResponses: [] as BrowserHTTPResponse[],
    unscripted: [] as string[],
    handlerErrors: [] as { request: Request, text: string }[],
  }

  #cartography: LocationCartography | undefined
  #apiSilenceExpected = false

  readonly #onConsole = (message: ConsoleMessage) => {
    if (message.type() === 'error') this.#observed.consoleErrors.push({ text: message.text(), url: message.location().url })
  }
  readonly #onWebError = (webError: WebError) => this.#observed.pageErrors.push(webError.error().message)
  readonly #onRequestFailed = (request: Request) => {
    this.#failed.add(request)
    this.#observed.failedRequests.push(request)
  }
  readonly #onResponse = (response: Response) => {
    if (response.status() >= 400) this.#observed.unsuccessfulResponses.push({ status: response.status(), url: response.url() })
  }

  /** `origin` is the site under test; cleanup waits at most `drainMs` for handlers still running. */
  constructor(context: BrowserContext, origin: string, { drainMs = 5_000 }: { drainMs?: number } = {}) {
    this.#context = context
    this.#origin = new URL(origin).origin
    this.#drainMs = drainMs
  }

  /** Fixes the clock and takes ownership of API and external requests; call before navigating. */
  async install(): Promise<void> {
    await this.#context.clock.setFixedTime(fixedNow)
    this.#context.on('console', this.#onConsole)
    this.#context.on('weberror', this.#onWebError)
    this.#context.on('requestfailed', this.#onRequestFailed)
    this.#context.on('response', this.#onResponse)
    this.#cartography = await serveLocationCartography(this.#context, this.#origin)
    await this.#context.route((url) => url.origin === this.#origin && url.pathname.startsWith('/api/'), (route) => {
      const handling = this.#answer(route)
      this.#handling.push(handling)
      return handling
    })
  }

  #next(request: Request): Entry | undefined {
    const url = new URL(request.url())
    const script = this.#scripts.get(url.pathname)
    const entry = script?.entries[script.answered]
    if (script === undefined || entry === undefined || request.method() !== 'POST' || url.search !== '') return undefined
    if (!isDeepStrictEqual(parsedPayload(request), entry.payload)) return undefined
    script.answered++
    return entry
  }

  async #answer(route: Route): Promise<void> {
    const request = route.request()
    const entry = this.#next(request)
    if (entry === undefined) {
      this.#observed.unscripted.push(`${request.method()} ${request.url()} ${request.postData() ?? ''}`.trimEnd())
      await route.abort('blockedbyclient')
      return
    }
    const { answer, hold } = entry
    hold?.observed.resolve()
    await hold?.released.promise
    try {
      await route.fulfill({ status: answer.status, json: answer.body, headers: { 'cache-control': 'no-store' } })
      if (answer.status >= 400) this.#expected.responses.push({ status: answer.status, url: request.url() })
    } catch (error) {
      // Tolerated only for a request the page abandoned, once it is reported as failed.
      this.#observed.handlerErrors.push({ request, text: String(error) })
    } finally {
      hold?.delivered.resolve()
    }
  }

  #script(path: string, payload: unknown, answer: LocationAnswer<unknown>, hold?: Hold): void {
    const owned = this.#holds.find((candidate) => candidate === hold)
    if (hold !== undefined && owned === undefined) throw new Error('cannot script the hold of another fixture')
    const script = this.#scripts.get(path) ?? { entries: [], answered: 0 }
    script.entries.push({ payload, answer, hold: owned })
    this.#scripts.set(path, script)
  }

  /** Appends the answer to the next evaluation request, which must carry exactly `request`. */
  answerEvaluation(request: LocationEvaluationRequest, answer: LocationAnswer<LocationEvaluationResponse | LocationApiError>, hold?: Hold): void {
    this.#script(evaluationPath, request, answer, hold)
  }

  /** Appends the answer to the next name search, which must carry exactly `request`. */
  answerSearch(request: GeographicNameSearchRequest, answer: LocationAnswer<GeographicNameSearchResponse | GeographicNameSearchApiError>, hold?: Hold): void {
    this.#script(searchPath, request, answer, hold)
  }

  /** Appends the answer to the next name resolution, which must carry exactly `request`. */
  answerResolution(request: GeographicNameResolutionRequest, answer: LocationAnswer<ResolvedGeographicName | GeographicNameResolutionApiError>, hold?: Hold): void {
    this.#script(resolutionPath, request, answer, hold)
  }

  /** Creates a hold that this fixture releases at the latest when the test ends. */
  hold(): Hold {
    const [observed, released, delivered] = [signal(), signal(), signal()]
    const hold = { requested: observed.promise, settled: delivered.promise, release: released.resolve, observed, released, delivered }
    this.#holds.push(hold)
    return hold
  }

  /** Declares that this test makes no API request, so scripting nothing is intended. */
  expectNoApiRequests(): void {
    this.#apiSilenceExpected = true
  }

  /** Declares failures the test provokes beyond its scripted refusals. */
  expectFailures({ responses = [], abortedRequests = [] }: ExpectedFailures): void {
    this.#expected.responses.push(...responses)
    this.#expected.abortedRequests.push(...abortedRequests)
  }

  /** Makes the map style answer 500 from now on and expects that failure to happen. */
  failMapStyle(): void {
    const cartography = this.cartography
    cartography.failStyle = true
    this.#expected.responses.push({ status: 500, url: cartography.styleURL })
  }

  /** What the pages asked of other hosts, including the answered map style requests. */
  get cartography(): LocationCartography {
    if (this.#cartography === undefined) throw new Error('the location fixture was never installed')
    return this.#cartography
  }

  #scriptProblems(): [string, readonly unknown[]][] {
    const scripts = [...this.#scripts]
    const scripted = scripts.reduce((count, [, script]) => count + script.entries.length, 0)
    return [
      ['fixture never installed', this.#cartography === undefined ? ['call install() before navigating'] : []],
      ['no scripted answer', scripted === 0 && !this.#apiSilenceExpected ? ['script an answer or call expectNoApiRequests()'] : []],
      ['unscripted API requests', this.#observed.unscripted],
      ['scripted answers never requested', scripts.flatMap(([path, { entries, answered }]) => answered < entries.length ? [`${path}: ${entries.length - answered}`] : [])],
      ['API route handler errors', this.#observed.handlerErrors.filter(({ request }) => !this.#expected.abortedRequests.includes(request) || !this.#failed.has(request) || request.failure()?.errorText !== 'net::ERR_ABORTED').map(({ text }) => text)],
    ]
  }

  #observationProblems(): [string, readonly unknown[]][] {
    const observed = this.#observed
    const expected = this.#expected
    const expectedResponses = expected.responses.map(responseKey)
    const responses = observed.unsuccessfulResponses.map(responseKey)
    const aborted = observed.failedRequests.filter((request) => request.failure()?.errorText === 'net::ERR_ABORTED')
    return [
      ['page errors', observed.pageErrors],
      ['unsuccessful responses', without(responses, expectedResponses)],
      ['console errors', observed.consoleErrors.filter((error) => !expected.responses.some((response) =>
        error.url === response.url && error.text.startsWith(`Failed to load resource: the server responded with a status of ${response.status} `)))],
      ['failed requests', observed.failedRequests.filter((request) => !expected.abortedRequests.includes(request) || !aborted.includes(request)).map(requestKey)],
      ['external requests', this.#cartography?.foreign ?? []],
      ['expected failures that never happened', [...without(expectedResponses, responses), ...expected.abortedRequests.filter((request) => !aborted.includes(request)).map((request) => `${request.url()} net::ERR_ABORTED`)]],
    ]
  }

  #problems(): string[] {
    return [...this.#scriptProblems(), ...this.#observationProblems()]
      .filter(([, values]) => values.length > 0)
      .map(([label, values]) => `${label}: ${JSON.stringify(values)}`)
  }

  /** Throws unless every script was consumed and nothing failed beyond the expected failures. */
  expectClean(): void {
    this.#raise(this.#problems())
  }

  #raise(problems: string[]): void {
    if (problems.length > 0) throw new Error(`location fixture problems:\n${problems.join('\n')}`)
  }

  async #drain(): Promise<string[]> {
    let timer: ReturnType<typeof setTimeout> | undefined
    const expired = new Promise<'expired'>((resolve) => { timer = setTimeout(() => resolve('expired'), this.#drainMs) })
    const settled = await Promise.race([Promise.allSettled(this.#handling), expired])
    clearTimeout(timer)
    if (settled === 'expired') return [`API route handlers still pending after ${this.#drainMs} ms`]
    return settled.flatMap((result) => result.status === 'rejected' ? [`API route handler rejected: ${String(result.reason)}`] : [])
  }

  /**
   * Releases holds, drains handlers, removes listeners and routes and checks a
   * last time. Cleanup failures are reported with the observed problems.
   */
  async dispose(): Promise<void> {
    for (const hold of this.#holds) hold.release()
    const cleanup = await this.#drain()
    try {
      await this.#context.unrouteAll({ behavior: 'ignoreErrors' })
    } catch (error) {
      cleanup.push(`route removal failed: ${String(error)}`)
    }
    this.#context.off('console', this.#onConsole)
    this.#context.off('weberror', this.#onWebError)
    this.#context.off('requestfailed', this.#onRequestFailed)
    this.#context.off('response', this.#onResponse)
    this.#raise([...this.#problems(), ...cleanup])
  }
}

/** Playwright test with a per-test location fixture installed before navigation. */
export const test = base.extend<{ location: LocationFixture }>({
  location: [async ({ context, baseURL }, use) => {
    if (!baseURL) throw new Error('the location fixture needs the site origin as baseURL')
    const fixture = new LocationFixture(context, baseURL)
    await fixture.install()
    try {
      await use(fixture)
    } finally {
      await fixture.dispose()
    }
  }, { timeout: 10_000 }],
})
