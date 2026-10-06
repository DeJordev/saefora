/**
 * Test-owned browser fixtures for the generated route detail pages.
 *
 * The detail runner serves a real generated release whose fixture API answers
 * only generation and the route guard. Each test receives its own `detail`
 * fixture, installed before navigation, which answers every browser API
 * request from explicit ordered scripts: route list requests by exact query
 * and evaluation requests by route id. Anything unscripted is aborted and
 * reported. Held responses resolve only through an explicit release; the
 * fixture releases every hold, settles its handlers and removes its routes
 * when the test ends, then fails on any unexpected browser failure.
 */
import AxeBuilder from '@axe-core/playwright'
import { test as base, expect, type Locator, type Page, type Request, type Route, type TestInfo } from '@playwright/test'

import { evaluationAnswer, replacedRoute, staticRoute } from '../e2e/route-detail-evaluation-fixtures.mjs'
import { evaluateAxeViolations } from './accessibility'
import type { BrowserHTTPResponse } from './network'

/** A route reviewed in Spanish, and one published only in Galician. */
export const reviewedRoute = replacedRoute
export const galicianOnlyRoute = staticRoute

const listPath = '/api/v1/routes'
const evaluationPattern = /^\/api\/v1\/routes\/([^/]+)\/evaluation$/

const points = [1, 2, 3].map((order) => ({
  order,
  latitude: 42.6 + order / 100,
  longitude: -8.2 + order / 100,
  altitudeMeters: 300 + order * 50,
  forecastCoordinate: { latitude: 42.6 + order / 100, longitude: -8.2 + order / 100 },
  effectivePoints: [{ variable: 'air_temperature', coordinate: { latitude: 42.6 + order / 100, longitude: -8.2 + order / 100 } }],
}))

const observation = (indicator: string, category: string, pointOrder: number, instant: string, extra: object) =>
  ({ indicator, category, pointOrder, instant, ...extra })
const known = (indicator: string, category: string, worstObservation: object, absences: object[] = []) =>
  ({ indicator, category, worstKnown: category, worstObservation, absences })
const daylight = known('daylight', 'favorable', observation('daylight', 'favorable', 1, '2026-10-05T12:00:00Z', {
  sunrise: '2026-10-05T06:15:00Z', sunset: '2026-10-05T17:45:00Z',
}))
const calm = [
  known('precipitation', 'favorable', observation('precipitation', 'favorable', 1, '2026-10-05T09:00:00Z', { value: 0 })),
  known('wind', 'favorable', observation('wind', 'favorable', 2, '2026-10-05T11:00:00Z', { value: 12, windDirectionDegrees: 225 })),
  known('temperature', 'favorable', observation('temperature', 'favorable', 1, '2026-10-05T08:00:00Z', { value: 14.5 })),
  daylight,
]
const windLimit = observation('wind', 'mixed', 1, '2026-10-05T12:00:00Z', { value: 38 })
const rainLimit = observation('precipitation', 'unfavorable', 3, '2026-10-05T13:00:00Z', { value: 6.2 })
const window = (start: string, end: string, category: string, extra: object = {}) =>
  ({ start, end, category, indicators: calm, snowAbsences: [], snowReadings: [], warnings: [], ...extra })

const favourable = window('2026-10-05T08:00:00Z', '2026-10-05T12:00:00Z', 'favorable', {
  snowReadings: [{ pointOrder: 2, instant: '2026-10-05T10:00:00Z', levelMeters: 900 }],
  warnings: [{ code: 'snow_level_near_point', pointOrder: 2, instant: '2026-10-05T10:00:00Z', lowestLevelMeters: 900 }],
})
const mixed = window('2026-10-05T09:00:00Z', '2026-10-05T13:00:00Z', 'mixed', {
  limitingCondition: windLimit,
  indicators: [calm[0], known('wind', 'mixed', windLimit), calm[2], calm[3]],
})
const unfavourable = window('2026-10-05T10:00:00Z', '2026-10-05T14:00:00Z', 'unfavorable', {
  limitingCondition: rainLimit,
  indicators: [known('precipitation', 'unfavorable', rainLimit), calm[1], calm[2], calm[3]],
})
// One precipitation value is missing, so the window has no category or limit.
const incomplete = window('2026-10-05T11:00:00Z', '2026-10-05T15:00:00Z', 'incomplete', {
  indicators: [
    {
      ...known('precipitation', 'favorable', observation('precipitation', 'favorable', 1, '2026-10-05T11:00:00Z', { value: 0.2 }), [
        { indicator: 'precipitation', pointOrder: 2, instant: '2026-10-05T12:00:00Z', cause: 'source_absent' },
      ]),
      category: 'incomplete',
    },
    calm[1], calm[2], calm[3],
  ],
  snowAbsences: [{ indicator: 'snow_level', pointOrder: 1, instant: '2026-10-05T13:00:00Z', cause: 'missing' }],
})
const nextDay = window('2026-10-06T08:00:00Z', '2026-10-06T12:00:00Z', 'favorable')

/** A ready evaluation with every category on its first day and a second day. */
export const interpretedEvaluation = {
  status: 'ready',
  policyVersion: 'hiking-v1',
  forecast: { model: 'WRF', grid: '1km', referenceTime: '2026-10-05T00:00:00Z', runAgeSeconds: 25_920, warnings: [] },
  points,
  // Out of order on purpose: the page must present them chronologically.
  candidates: [incomplete, nextDay, unfavourable, favourable, mixed],
}

/** The current publication of a generated route with the given evaluation. */
export function readyAnswer(route: { id: string }, evaluation: object = interpretedEvaluation) {
  return evaluationAnswer(route, { status: 200, evaluation })
}

/** A response withheld until the test releases it. */
export type Hold = { readonly settled: Promise<void>; release(): void }

type ListAnswer = { query: Record<string, string>; body: unknown }
type EvaluationAnswer = { routeId: string; status: number; body: unknown; hold?: Hold }

/** Failures a test explicitly induced; anything else fails `expectClean`. */
export type InducedFailures = { responses?: BrowserHTTPResponse[] }

export class DetailFixture {
  readonly #page: Page
  readonly #holds: Hold[] = []
  readonly #lists: ListAnswer[] = []
  readonly #evaluations: EvaluationAnswer[] = []
  readonly #handling: Promise<void>[] = []
  readonly #failedRequests = new Set<Request>()
  readonly #observed = {
    consoleErrors: [] as { text: string; url: string }[],
    pageErrors: [] as string[],
    failedRequests: [] as string[],
    unsuccessfulResponses: [] as BrowserHTTPResponse[],
    unscripted: [] as string[],
    handlerErrors: [] as string[],
  }

  #listsAnswered = 0
  #evaluationsAnswered = 0
  #induced: InducedFailures = {}

  constructor(page: Page) {
    this.#page = page
    page.on('console', (message) => {
      if (message.type() === 'error') this.#observed.consoleErrors.push({ text: message.text(), url: message.location().url })
    })
    page.on('pageerror', (error) => this.#observed.pageErrors.push(error.message))
    page.on('requestfailed', (request) => {
      this.#failedRequests.add(request)
      this.#observed.failedRequests.push(`${request.url()} ${request.failure()?.errorText ?? ''}`)
    })
    page.on('response', (response) => {
      if (response.status() >= 400) this.#observed.unsuccessfulResponses.push({ status: response.status(), url: response.url() })
    })
  }

  /** Routes every browser API request through the scripts; call before navigating. */
  async install(): Promise<void> {
    await this.#page.route((url) => url.pathname.startsWith('/api/'), (route) => {
      const handling = this.#answer(route)
      this.#handling.push(handling)
      return handling
    })
  }

  #next(request: Request): { status: number; body: unknown; hold?: Hold } | undefined {
    const url = new URL(request.url())
    const list = this.#lists[this.#listsAnswered]
    if (request.method() === 'GET' && url.pathname === listPath && list && sameQuery(url, list.query)) {
      this.#listsAnswered++
      return { status: 200, body: list.body }
    }
    const evaluation = this.#evaluations[this.#evaluationsAnswered]
    if (request.method() === 'GET' && evaluation && evaluationPattern.exec(url.pathname)?.[1] === evaluation.routeId && url.search === '') {
      this.#evaluationsAnswered++
      return evaluation
    }
    return undefined
  }

  async #answer(route: Route): Promise<void> {
    const request = route.request()
    const answer = this.#next(request)
    if (answer === undefined) {
      this.#observed.unscripted.push(`${request.method()} ${request.url()}`)
      await route.abort('blockedbyclient')
      return
    }
    await answer.hold?.settled
    try {
      await route.fulfill({ status: answer.status, json: answer.body, headers: { 'cache-control': 'no-store' } })
    } catch (error) {
      // A request the page aborted meanwhile cannot be fulfilled; the abort is
      // reported as a failed request. Anything else is a defect.
      if (!this.#failedRequests.has(request)) this.#observed.handlerErrors.push(String(error))
    }
  }

  /** Appends one route list answer, matched by its exact query. */
  answerList(query: Record<string, string>, body: unknown): void {
    this.#lists.push({ query, body })
  }

  /** Appends one evaluation answer for a route, optionally held. */
  answerEvaluation(routeId: string, answer: { status: number; body: unknown }, hold?: Hold): void {
    this.#evaluations.push({ routeId, ...answer, hold })
  }

  /** Number of evaluation requests answered so far. */
  get evaluationRequests(): number {
    return this.#evaluationsAnswered
  }

  /** Creates a hold that this fixture releases at the latest when the test ends. */
  hold(): Hold {
    let release!: () => void
    const settled = new Promise<void>((resolve) => {
      release = resolve
    })
    const hold = { settled, release }
    this.#holds.push(hold)
    return hold
  }

  /** Runs Axe and returns blocking violations, attaching non-blocking ones. */
  async blockingAxeViolations(testInfo: TestInfo) {
    const accessibility = await new AxeBuilder({ page: this.#page }).analyze()
    return evaluateAxeViolations(testInfo, accessibility.violations)
  }

  /** Asserts every script was consumed and no failure occurred beyond the induced ones. */
  expectClean(induced: InducedFailures = {}): void {
    this.#induced = induced
    const observed = this.#observed
    const responses = induced.responses ?? []
    expect(observed.unscripted, 'unscripted API requests').toEqual([])
    expect(this.#listsAnswered, 'scripted list answers requested').toBe(this.#lists.length)
    expect(this.#evaluationsAnswered, 'scripted evaluation answers requested').toBe(this.#evaluations.length)
    expect(observed.handlerErrors, 'API route handler errors').toEqual([])
    expect(observed.pageErrors, 'page errors').toEqual([])
    expect(observed.unsuccessfulResponses, 'unsuccessful responses').toEqual(responses)
    const unexpected = observed.consoleErrors.filter((error) => !responses.some((response) =>
      error.url === response.url && error.text.startsWith(`Failed to load resource: the server responded with a status of ${response.status} `)))
    expect(unexpected, 'console errors').toEqual([])
    expect(observed.failedRequests, 'failed requests').toEqual([])
  }

  /** Releases holds, settles handlers and verifies observations through cleanup. */
  async dispose(): Promise<void> {
    for (const hold of this.#holds) hold.release()
    try {
      await Promise.all(this.#handling)
    } finally {
      await this.#page.unrouteAll({ behavior: 'wait' })
    }
    this.expectClean(this.#induced)
  }
}

function sameQuery(url: URL, expected: Record<string, string>): boolean {
  const actual = Object.fromEntries(url.searchParams)
  const names = new Set([...Object.keys(actual), ...Object.keys(expected)])
  return [...names].every((name) => actual[name] === expected[name])
}

/** Playwright test with a per-test detail fixture installed before navigation. */
export const test = base.extend<{ detail: DetailFixture }>({
  detail: [async ({ page }, use) => {
    const fixture = new DetailFixture(page)
    await fixture.install()
    try {
      await use(fixture)
    } finally {
      await fixture.dispose()
    }
  }, { timeout: 10_000 }],
})

export { expect }

/** The evaluation summary section of a detail page. */
export function summary(page: Page): Locator {
  return page.locator('section[aria-labelledby="route-evaluation-title"]')
}

/** The candidate rows of the selected day, in presented order. */
export function candidates(page: Page): Locator {
  return summary(page).getByRole('list', { name: /^(Xanelas|Ventanas) candidatas$/ }).locator(':scope > li')
}

/** The independent condition disclosures of the shown candidates. */
export function disclosures(page: Page): Locator {
  return candidates(page).locator(':scope > details')
}

