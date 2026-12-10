/**
 * Test-owned browser fixtures for the generated route detail pages.
 *
 * The detail runner serves a real generated release whose fixture API answers
 * only generation and the route guard. Each test receives its own `detail`
 * fixture, installed before navigation, which answers every browser API
 * request from explicit ordered scripts: route list requests by exact query
 * and evaluation requests by route id. Anything unscripted is aborted and
 * reported. The IGN style the route map loads on opening is answered with a
 * background-only style. Held responses resolve only through an explicit release; the
 * fixture releases every hold, settles its handlers and removes its routes
 * when the test ends, then fails on any unexpected browser failure. The
 * answers themselves live in detail-evaluations.ts.
 */
import AxeBuilder from '@axe-core/playwright'
import { test as base, expect, type Locator, type Page, type Request, type Route, type TestInfo } from '@playwright/test'

import { evaluateAxeViolations } from './accessibility'
import { abortedCartography, serveBlankCartography } from './detail-map-fixtures'
import type { BrowserHTTPResponse } from './network'

const listPath = '/api/v1/routes'
const evaluationPattern = /^\/api\/v1\/routes\/([^/]+)\/evaluation$/

/** A response withheld until the test releases it. */
export type Hold = { readonly settled: Promise<void>; release(): void }

type ListAnswer = { query: Record<string, string>; body: unknown }
type EvaluationAnswer = { routeId: string; status: number; body: unknown; hold?: Hold }

/**
 * Failures a test explicitly induced; anything else fails `expectClean`.
 * Responses match by status and exact URL; aborted requests are the exact
 * URLs the page itself cancelled, such as a consultation left behind.
 */
export type InducedFailures = { responses?: BrowserHTTPResponse[]; abortedRequests?: string[] }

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
      // Maps load on opening; abandoning their cartography is not a failure.
      if (abortedCartography(request.url(), request.failure()?.errorText ?? '')) return
      this.#observed.failedRequests.push(`${request.url()} ${request.failure()?.errorText ?? ''}`)
    })
    page.on('response', (response) => {
      if (response.status() >= 400) this.#observed.unsuccessfulResponses.push({ status: response.status(), url: response.url() })
    })
  }

  /**
   * Routes every browser API request through the scripts and answers the map
   * style the page loads on opening; call before navigating.
   */
  async install(): Promise<void> {
    await serveBlankCartography(this.#page)
    await this.#page.route((url) => url.pathname.startsWith('/api/'), (route) => {
      const handling = this.#answer(route)
      this.#handling.push(handling)
      return handling
    })
  }

  #next(request: Request): { status: number; body: unknown; hold?: Hold } | undefined {
    const url = new URL(request.url())
    if (request.method() !== 'GET') return undefined

    const list = this.#lists[this.#listsAnswered]
    if (url.pathname === listPath && list && sameQuery(url, list.query)) {
      this.#listsAnswered++
      return { status: 200, body: list.body }
    }
    const evaluation = this.#evaluations[this.#evaluationsAnswered]
    if (evaluation && evaluationPattern.exec(url.pathname)?.[1] === evaluation.routeId && url.search === '') {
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
    expect(observed.failedRequests, 'failed requests')
      .toEqual((induced.abortedRequests ?? []).map((url) => `${url} net::ERR_ABORTED`))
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

/** The compact selector rows of the shown candidates, in presented order. */
export function candidateButtons(page: Page): Locator {
  return candidates(page).locator(':scope > button')
}

/** The single detail panel with the conditions of the selected candidate. */
export function conditionsPanel(page: Page): Locator {
  return summary(page).locator('[data-candidate-panel]')
}

/** Which shown candidate rows are selected, in presented order. */
export function selection(page: Page): Promise<boolean[]> {
  return candidateButtons(page).evaluateAll((rows) => rows.map((row) => row.getAttribute('aria-pressed') === 'true'))
}

