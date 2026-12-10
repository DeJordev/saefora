/**
 * Test-owned browser fixtures for the route catalogue list.
 *
 * Each test receives its own `catalogue` fixture, installed before navigation:
 * it observes console, page, request and response failures and answers route
 * list requests from an explicit ordered script. Every list request must match
 * the next scripted query exactly (path, filters, page size and cursor); any
 * other or extra list request is aborted and reported. The IGN style the
 * catalogue map loads on opening is answered with a background-only style.
 * Held responses resolve
 * only through an explicit release, and the fixture releases every hold and
 * removes its routes when the test ends, so no scenario state outlives a test.
 */
import AxeBuilder from '@axe-core/playwright'
import { test as base, expect, type Locator, type Page, type Request, type Route, type TestInfo } from '@playwright/test'

import { evaluateAxeViolations } from './accessibility'
import { abortedCartography, serveBlankCartography } from './detail-map-fixtures'
import type { BrowserConsoleError } from './console'
import type { BrowserHTTPResponse } from './network'

export const listPath = '/api/v1/routes'

/** Localized catalogue text and entry paths, mirroring the reviewed locale resources. */
export const catalogueLocales = [
  {
    path: '/',
    catalogue: '/rutas/',
    homeLink: 'Escoller unha ruta',
    language: 'gl',
    title: 'Rutas de sendeirismo',
    durationLabel: 'Duración máxima',
    durationOptions: ['Calquera duración', 'Ata 2 h', 'Ata 4 h', 'Ata 6 h', 'Ata 8 h'],
    // Type-ahead key for the limits, which changes a closed native select on
    // every desktop platform, unlike arrow keys.
    durationKey: 'a',
    loading: 'Cargando as rutas.',
    empty: 'Aínda non hai rutas dispoñibles no catálogo.',
    error: 'Non foi posible cargar as rutas. Téntao de novo.',
    loaded: 'Rutas cargadas.',
    more: 'Hai máis rutas no catálogo que non se amosan aquí.',
    filteredEmpty: 'Non hai rutas que se axusten á duración máxima escollida.',
    loadMore: 'Cargar máis',
    retry: 'Reintentar',
    loadingMore: 'Cargando máis rutas.',
    moreError: 'Non foi posible cargar máis rutas. Téntao de novo.',
    noMore: 'Non hai máis rutas.',
    searchArea: 'Buscar nesta zona',
    resetArea: 'Ver toda Galicia',
    mapLinks: ['scne.es', 'Política de datos do IGN'],
    names: ['Fervenza do Toxa', 'Camiño Longo'],
    fallbackNameLanguage: null,
    facts: ['3 h 40 min', '12,3 km', '846 m'],
  },
  {
    path: '/es/',
    catalogue: '/es/rutas/',
    homeLink: 'Elegir una ruta',
    language: 'es',
    title: 'Rutas de senderismo',
    durationLabel: 'Duración máxima',
    durationOptions: ['Cualquier duración', 'Hasta 2 h', 'Hasta 4 h', 'Hasta 6 h', 'Hasta 8 h'],
    durationKey: 'h',
    loading: 'Cargando las rutas.',
    empty: 'Todavía no hay rutas disponibles en el catálogo.',
    error: 'No ha sido posible cargar las rutas. Inténtalo de nuevo.',
    loaded: 'Rutas cargadas.',
    more: 'Hay más rutas en el catálogo que no se muestran aquí.',
    filteredEmpty: 'No hay rutas que se ajusten a la duración máxima elegida.',
    loadMore: 'Cargar más',
    retry: 'Reintentar',
    loadingMore: 'Cargando más rutas.',
    moreError: 'No ha sido posible cargar más rutas. Inténtalo de nuevo.',
    noMore: 'No hay más rutas.',
    searchArea: 'Buscar en esta zona',
    resetArea: 'Ver toda Galicia',
    mapLinks: ['scne.es', 'Política de datos del IGN'],
    names: ['Cascada del Toxa', 'Camiño Longo'],
    fallbackNameLanguage: 'gl',
    facts: ['3 h 40 min', '12,3 km', '846 m'],
  },
] as const

export type CatalogueLocale = (typeof catalogueLocales)[number]

// Realistic summaries: bilingual and Galician-only names, so the Spanish
// interface shows the Galician editorial fallback with its language.
const toxa = {
  id: 'ruta-toxa',
  name: { gl: 'Fervenza do Toxa', es: 'Cascada del Toxa' },
  shortDescription: { gl: 'Descrición', es: 'Descripción' },
  distanceMeters: 12345,
  ascentMeters: 845.6,
  intendedDurationMinutes: 220,
  bbox: [-8.2, 42.6, -8.1, 42.7],
}

const longa = {
  id: 'ruta-longa',
  name: { gl: 'Camiño Longo' },
  shortDescription: { gl: 'Descrición' },
  distanceMeters: 30000,
  ascentMeters: 1200,
  intendedDurationMinutes: 721,
  bbox: [-8.4, 42.5, -8.2, 42.7],
}

const terceira = {
  id: 'ruta-terceira',
  name: { gl: 'Ruta Terceira' },
  shortDescription: { gl: 'Descrición' },
  distanceMeters: 5000,
  ascentMeters: 90,
  intendedDurationMinutes: 95,
  bbox: [-8.3, 42.6, -8.2, 42.7],
}

/** First page of the unfiltered catalogue, with a continuation. */
export const firstPage = { items: [toxa, longa], nextCursor: 'opaque-continuation' }
/** Page after `firstPage`, with a further continuation. */
export const secondPage = { items: [terceira], nextCursor: 'second-continuation' }
/** Last page of a filtered list holding only the 220-minute route. */
export const toxaOnlyPage = { items: [toxa] }
/** Last page of a filtered list holding only the 95-minute route. */
export const shortOnlyPage = { items: [terceira] }
export const emptyPage = { items: [] }
export const serverError = { status: 'error' }

/** Query of one list request, as decoded search parameters. */
export type ListQuery = Record<string, string>

/** Builds the query the catalogue must send; the page size is always 20. */
export function listQuery(filters: { maxDurationMinutes?: number; cursor?: string } = {}): ListQuery {
  const query: ListQuery = { limit: '20' }
  if (filters.maxDurationMinutes !== undefined) {
    query.maxDurationMinutes = String(filters.maxDurationMinutes)
  }
  if (filters.cursor !== undefined) {
    query.cursor = filters.cursor
  }
  return query
}

/** Absolute URL of a list request, for matching induced failures precisely. */
export function listURL(page: Page, query: ListQuery): string {
  const url = new URL(listPath, page.url())
  for (const [name, value] of Object.entries(query)) {
    url.searchParams.set(name, value)
  }
  return url.toString()
}

/** A response withheld until the test releases it. */
export type Hold = { readonly settled: Promise<void>; release(): void }

export type ListAnswer = { query: ListQuery; status?: number; body: unknown; hold?: Hold }

/** A request the browser reported as failed, such as one the page aborted. */
type FailedRequest = { url: string; errorText: string }

type Observation = {
  consoleErrors: BrowserConsoleError[]
  pageErrors: string[]
  failedRequests: FailedRequest[]
  unsuccessfulResponses: BrowserHTTPResponse[]
  unmatchedListRequests: string[]
  perRouteRequests: string[]
  handlerErrors: string[]
}

/** Failures a test explicitly induced; anything else fails `expectClean`. */
export type InducedFailures = {
  responses?: BrowserHTTPResponse[]
  abortedRequests?: string[]
}

export class CatalogueFixture {
  readonly #page: Page
  readonly #holds: Hold[] = []
  readonly #observation: Observation = {
    consoleErrors: [],
    pageErrors: [],
    failedRequests: [],
    unsuccessfulResponses: [],
    unmatchedListRequests: [],
    perRouteRequests: [],
    handlerErrors: [],
  }

  readonly #answers: ListAnswer[] = []
  readonly #handling: Promise<void>[] = []
  readonly #failedRequests = new Set<Request>()
  #answered = 0
  #induced: InducedFailures = {}

  constructor(page: Page) {
    this.#page = page
    page.on('console', (message) => {
      if (message.type() === 'error') {
        this.#observation.consoleErrors.push({ text: message.text(), url: message.location().url })
      }
    })
    page.on('request', (request) => {
      if (new URL(request.url()).pathname.startsWith(`${listPath}/`)) {
        this.#observation.perRouteRequests.push(request.url())
      }
    })
    page.on('pageerror', (error) => this.#observation.pageErrors.push(error.message))
    page.on('requestfailed', (request) => {
      this.#failedRequests.add(request)
      // Maps load on opening; abandoning their cartography is not a failure.
      if (abortedCartography(request.url(), request.failure()?.errorText ?? '')) return
      this.#observation.failedRequests.push({ url: request.url(), errorText: request.failure()?.errorText ?? '' })
    })
    page.on('response', (response) => {
      if (response.status() >= 400) {
        this.#observation.unsuccessfulResponses.push({ status: response.status(), url: response.url() })
      }
    })
  }

  /** Installs the list route and answers the map style the page loads on opening; call before navigating. */
  async install(): Promise<void> {
    await serveBlankCartography(this.#page)
    await this.#page.route((url) => url.pathname === listPath, (route) => {
      const handling = this.#answer(route)
      this.#handling.push(handling)
      return handling
    })
  }

  async #answer(route: Route): Promise<void> {
    const request = route.request()
    const answer = this.#answers[this.#answered]
    if (answer === undefined || !sameQuery(request, answer.query)) {
      this.#observation.unmatchedListRequests.push(request.url())
      await route.abort('blockedbyclient')
      return
    }
    this.#answered++
    await answer.hold?.settled
    try {
      await route.fulfill({ status: answer.status ?? 200, json: answer.body })
    } catch (error) {
      // A request the page aborted meanwhile cannot be fulfilled; the abort
      // itself is reported as a failed request. Anything else is a defect.
      if (!this.#failedRequests.has(request)) {
        this.#observation.handlerErrors.push(String(error))
      }
    }
  }

  /** Waits until every list request received so far has been answered or abandoned. */
  async drain(): Promise<void> {
    await Promise.all(this.#handling)
  }

  /** Appends list answers, consumed in order by matching requests. */
  answerList(...answers: ListAnswer[]): void {
    this.#answers.push(...answers)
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

  /**
   * Asserts that every scripted answer was requested and that no failure
   * occurred beyond the induced ones, which match by status and exact URL.
   */
  expectClean(induced: InducedFailures = {}): void {
    this.#induced = induced
    const observation = this.#observation
    const responses = induced.responses ?? []
    const aborted = induced.abortedRequests ?? []
    expect(observation.perRouteRequests, 'per-route requests from the catalogue').toEqual([])
    expect(observation.unmatchedListRequests, 'list requests outside the script').toEqual([])
    expect(this.#answered, 'scripted list answers requested').toBe(this.#answers.length)
    expect(observation.handlerErrors, 'list route handler errors').toEqual([])
    expect(observation.pageErrors, 'page errors').toEqual([])
    expect(observation.unsuccessfulResponses, 'unsuccessful responses').toEqual(responses)
    const unexpected = observation.consoleErrors.filter((error) => !responses.some((response) =>
      error.url === response.url
      && error.text === `Failed to load resource: the server responded with a status of ${response.status} (Internal Server Error)`,
    ))
    expect(unexpected, 'console errors').toEqual([])
    expect(observation.failedRequests, 'failed requests')
      .toEqual(aborted.map((url) => ({ url, errorText: 'net::ERR_ABORTED' })))
  }

  /** Releases holds, settles handlers and verifies observations through cleanup. */
  async dispose(): Promise<void> {
    for (const hold of this.#holds) {
      hold.release()
    }
    try {
      await this.drain()
    } finally {
      await this.#page.unrouteAll({ behavior: 'wait' })
    }
    this.expectClean(this.#induced)
  }
}

function sameQuery(request: Request, expected: ListQuery): boolean {
  const actual = Object.fromEntries(new URL(request.url()).searchParams)
  const names = new Set([...Object.keys(actual), ...Object.keys(expected)])
  return [...names].every((name) => actual[name] === expected[name])
}

/** Playwright test with a per-test catalogue fixture installed before navigation. */
export const test = base.extend<{ catalogue: CatalogueFixture }>({
  catalogue: [async ({ page }, use) => {
    const fixture = new CatalogueFixture(page)
    await fixture.install()
    try {
      await use(fixture)
    } finally {
      await fixture.dispose()
    }
  }, { timeout: 10_000 }],
})

export { expect }

/** Links of the loaded route cards, in response order. */
export function cardLinks(page: Page): Locator {
  return page.getByRole('main').getByRole('listitem').getByRole('link')
}

// The list status precedes the link notices and the map's own status, which
// are separate live regions inside the same main landmark.
export function listStatus(page: Page): Locator {
  return page.getByRole('main').getByRole('status').first()
}

/** The continuation control, renamed to the retry label after a failed page. */
export function continuation(page: Page, locale: CatalogueLocale): Locator {
  return page.getByRole('button', { name: new RegExp(`^(${locale.loadMore}|${locale.retry})$`) })
}

/** The first-page retry control, shown only after a failed first page. */
export function firstPageRetry(page: Page, locale: CatalogueLocale): Locator {
  return page.getByRole('button', { name: locale.retry, exact: true })
}
