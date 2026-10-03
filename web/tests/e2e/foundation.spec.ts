import AxeBuilder from '@axe-core/playwright'
import { expect, type Page, type TestInfo, test } from '@playwright/test'

import { evaluateAxeViolations } from '../support/accessibility'
import { type BrowserConsoleError, unexpectedConsoleErrors } from '../support/console'
import { type BrowserHTTPResponse, unexpectedHTTPResponses } from '../support/network'
import { resolveScenario } from '../support/scenario'

const homes = [
  {
    path: '/es/',
    language: 'es',
    presentation: 'Información meteorológica para planificar actividades al aire libre con mayor seguridad.',
    available: 'El servicio está disponible.',
    unavailable: 'El servicio no está disponible en este momento.',
  },
]

const entries = [
  {
    path: '/',
    catalogue: '/rutas/',
    language: 'gl',
    presentation: 'Información meteorolóxica para escoller rutas de sendeirismo e entender as condicións previstas.',
    link: 'Ir ao catálogo de rutas',
    title: 'Rutas de sendeirismo',
    loading: 'Cargando as rutas.',
    error: 'Non foi posible cargar as rutas. Téntao de novo.',
    more: 'Hai máis rutas no catálogo que non se amosan aquí.',
    names: ['Fervenza do Toxa', 'Camiño Longo'],
    facts: ['3 h 40 min', '12,3 km', '846 m'],
  },
]

const readinessPath = '/api/v1/health/ready'
const listPath = '/api/v1/routes'
const scenario = resolveScenario(process.env.E2E_SCENARIO)

// Deterministic first page so ready-state cards do not depend on seeded routes.
const firstPage = {
  items: [
    {
      id: 'ruta-toxa',
      name: { gl: 'Fervenza do Toxa', es: 'Cascada del Toxa' },
      shortDescription: { gl: 'Descrición', es: 'Descripción' },
      distanceMeters: 12345,
      ascentMeters: 845.6,
      intendedDurationMinutes: 220,
      bbox: [-8.2, 42.6, -8.1, 42.7],
    },
    {
      id: 'ruta-longa',
      name: { gl: 'Camiño Longo' },
      shortDescription: { gl: 'Descrición' },
      distanceMeters: 30000,
      ascentMeters: 1200,
      intendedDurationMinutes: 721,
      bbox: [-8.4, 42.5, -8.2, 42.7],
    },
  ],
  nextCursor: 'opaque-continuation',
}

type FailureLog = {
  consoleErrors: BrowserConsoleError[]
  failedRequests: string[]
  unsuccessfulResponses: BrowserHTTPResponse[]
  listRequests: URL[]
}

function observe(page: Page): FailureLog {
  const log: FailureLog = { consoleErrors: [], failedRequests: [], unsuccessfulResponses: [], listRequests: [] }
  page.on('console', (message) => {
    if (message.type() === 'error') {
      log.consoleErrors.push({ text: message.text(), url: message.location().url })
    }
  })
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.pathname === listPath) {
      log.listRequests.push(url)
    }
  })
  page.on('requestfailed', (request) => log.failedRequests.push(request.url()))
  page.on('response', (response) => {
    if (response.status() >= 400) {
      log.unsuccessfulResponses.push({ status: response.status(), url: response.url() })
    }
  })
  return log
}

// Answers at most the given number of list requests in order; any further
// request reaches the managed API and is caught by the request count.
async function interceptList(page: Page, answers: ReadonlyArray<{ status: number; body: unknown }>) {
  let next = 0
  await page.route((url) => url.pathname === listPath, async (route) => {
    const answer = answers[next++]!
    await route.fulfill({ status: answer.status, json: answer.body })
  }, { times: answers.length })
}

async function blockingAxeViolations(page: Page, testInfo: TestInfo) {
  const accessibility = await new AxeBuilder({ page }).analyze()
  return evaluateAxeViolations(testInfo, accessibility.violations)
}

function firstPageURL(page: Page): string {
  return new URL(`${listPath}?limit=20`, page.url()).toString()
}

for (const entry of entries) {
  test(`ready: ${entry.path} opens its accessible localized catalogue`, async ({ page }, testInfo) => {
    test.skip(scenario !== 'ready', 'This assertion belongs to the ready scenario; the runner asserts it in that pass.')
    const log = observe(page)
    await interceptList(page, [{ status: 200, body: firstPage }])

    await page.goto(entry.path)

    await expect(page).toHaveURL(new URL(entry.catalogue, page.url()).toString())
    await expect(page.locator('html')).toHaveAttribute('lang', entry.language)
    await expect(page.locator('header')).toHaveCount(1)
    await expect(page.locator('main')).toHaveCount(1)
    await expect(page.locator('footer')).toHaveCount(1)
    await expect(page.getByRole('heading', { level: 1, name: entry.title })).toBeVisible()
    const links = page.getByRole('main').getByRole('listitem').getByRole('link')
    await expect(links).toHaveText(entry.names)
    await expect(links.first()).toHaveAttribute('href', `${entry.catalogue}ruta-toxa/`)
    await expect(page.getByRole('main').getByRole('listitem').first().locator('dd')).toHaveText(entry.facts)
    await expect(page.getByText(entry.more)).toBeVisible()
    await expect(page.getByRole('button')).toHaveCount(0)

    await page.keyboard.press('Tab')
    await expect(links.first()).toBeFocused()

    expect(log.listRequests.map((url) => url.search)).toEqual(['?limit=20'])
    expect(await blockingAxeViolations(page, testInfo)).toEqual([])
    expect(unexpectedConsoleErrors(log.consoleErrors)).toEqual([])
    expect(log.failedRequests).toEqual([])
    expect(unexpectedHTTPResponses(log.unsuccessfulResponses)).toEqual([])
  })

  test(`ready: ${entry.catalogue} recovers from a failed first page by keyboard retry`, async ({ page }, testInfo) => {
    test.skip(scenario !== 'ready', 'This assertion belongs to the ready scenario; the runner asserts it in that pass.')
    const log = observe(page)
    await interceptList(page, [
      { status: 500, body: { status: 'error' } },
      { status: 200, body: firstPage },
    ])

    await page.goto(entry.catalogue)

    await expect(page.getByRole('status')).toHaveText(entry.error)
    await expect(page.getByRole('main')).not.toContainText('error')
    await expect(page.getByRole('list')).toHaveCount(0)
    expect(await blockingAxeViolations(page, testInfo)).toEqual([])

    await page.getByRole('button').focus()
    await page.keyboard.press('Enter')

    await expect(page.getByRole('main').getByRole('listitem').getByRole('link')).toHaveText(entry.names)
    await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
    // The induced 500 is the only tolerated failure, matched by its resource.
    const inducedFailure = { status: 500, url: firstPageURL(page) }
    expect(log.listRequests).toHaveLength(2)
    expect(log.unsuccessfulResponses).toEqual([inducedFailure])
    expect(unexpectedHTTPResponses(log.unsuccessfulResponses, [inducedFailure])).toEqual([])
    expect(unexpectedConsoleErrors(log.consoleErrors, inducedFailure.url)).toEqual([])
    expect(log.failedRequests).toEqual([])
  })

  test.describe('without JavaScript', () => {
    test.use({ javaScriptEnabled: false })

    test(`ready: ${entry.path} offers an ordinary link to the catalogue shell`, async ({ page }) => {
      test.skip(scenario !== 'ready', 'This assertion belongs to the ready scenario; the runner asserts it in that pass.')
      const log = observe(page)

      await page.goto(entry.path)

      await expect(page).toHaveURL(new URL(entry.path, page.url()).toString())
      await expect(page.locator('html')).toHaveAttribute('lang', entry.language)
      await expect(page.locator('link[rel="canonical"]'))
        .toHaveAttribute('href', `https://saefora.com${entry.catalogue}`)
      await expect(page.getByText(entry.presentation)).toBeVisible()
      const link = page.getByRole('link', { name: entry.link })
      await expect(link).toHaveAttribute('href', entry.catalogue)

      await link.click()

      await expect(page).toHaveURL(new URL(entry.catalogue, page.url()).toString())
      await expect(page.getByRole('status')).toHaveText(entry.loading)
      expect(log.listRequests).toEqual([])
      expect(unexpectedHTTPResponses(log.unsuccessfulResponses)).toEqual([])
    })
  })

  test(`unavailable: ${entry.path} shows safe catalogue feedback without diagnostics`, async ({ page }, testInfo) => {
    test.skip(scenario !== 'unavailable', 'This assertion belongs to the unavailable scenario; the runner asserts it in that pass.')
    const log = observe(page)

    await page.goto(entry.path)

    await expect(page).toHaveURL(new URL(entry.catalogue, page.url()).toString())
    await expect(page.locator('html')).toHaveAttribute('lang', entry.language)
    await expect(page.getByRole('status')).toHaveText(entry.error)
    await expect(page.getByRole('button')).toBeVisible()
    await expect(page.getByRole('list')).toHaveCount(0)
    expect(await blockingAxeViolations(page, testInfo)).toEqual([])
    // The managed API's generic list 500 is contractual in this scenario.
    const contractualListResponse = { status: 500, url: firstPageURL(page) }
    expect(log.unsuccessfulResponses).toEqual([contractualListResponse])
    expect(unexpectedConsoleErrors(log.consoleErrors, contractualListResponse.url)).toEqual([])
    expect(log.failedRequests).toEqual([])
  })
}

for (const home of homes) {
  test(`ready: ${home.path} renders its localized available shell accessibly`, async ({ page }, testInfo) => {
    test.skip(scenario !== 'ready', 'This assertion belongs to the ready scenario; the runner asserts it in that pass.')
    const log = observe(page)

    await page.goto(home.path)

    await expect(page.locator('html')).toHaveAttribute('lang', home.language)
    await expect(page.locator('header')).toHaveCount(1)
    await expect(page.locator('main')).toHaveCount(1)
    await expect(page.locator('footer')).toHaveCount(1)
    await expect(page.getByText(home.presentation)).toBeVisible()
    await expect(page.getByText(home.available)).toBeVisible()

    expect(await blockingAxeViolations(page, testInfo)).toEqual([])
    expect(unexpectedConsoleErrors(log.consoleErrors)).toEqual([])
    expect(log.failedRequests).toEqual([])
    expect(unexpectedHTTPResponses(log.unsuccessfulResponses)).toEqual([])
  })

  test(`unavailable: ${home.path} renders localized safe feedback without diagnostics`, async ({ page }, testInfo) => {
    test.skip(scenario !== 'unavailable', 'This assertion belongs to the unavailable scenario; the runner asserts it in that pass.')
    const log = observe(page)

    await page.goto(home.path)

    await expect(page.locator('html')).toHaveAttribute('lang', home.language)
    await expect(page.getByText(home.presentation)).toBeVisible()
    await expect(page.getByText(home.unavailable)).toBeVisible()
    await expect(page.getByText(home.available)).not.toBeVisible()
    // The readiness `503` is contractual in this scenario, so it is tolerated by
    // the resource it came from and still proven exactly by the response below.
    const readinessURL = new URL(readinessPath, page.url()).toString()
    const contractualReadinessResponse = { status: 503, url: readinessURL }
    expect(await blockingAxeViolations(page, testInfo)).toEqual([])
    expect(unexpectedConsoleErrors(log.consoleErrors, readinessURL)).toEqual([])
    expect(log.failedRequests).toEqual([])
    expect(log.unsuccessfulResponses).toEqual([contractualReadinessResponse])
    expect(unexpectedHTTPResponses(log.unsuccessfulResponses, [contractualReadinessResponse])).toEqual([])
  })
}
