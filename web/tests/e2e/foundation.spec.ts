import AxeBuilder from '@axe-core/playwright'
import { expect, type Locator, type Page, type TestInfo, test } from '@playwright/test'

import { evaluateAxeViolations } from '../support/accessibility'
import { type BrowserConsoleError, unexpectedConsoleErrors } from '../support/console'
import { type BrowserHTTPResponse, unexpectedHTTPResponses } from '../support/network'
import { resolveScenario } from '../support/scenario'

const entries = [
  {
    path: '/',
    catalogue: '/rutas/',
    language: 'gl',
    presentation: 'Información meteorolóxica para escoller rutas de sendeirismo e entender as condicións previstas.',
    link: 'Ir ao catálogo de rutas',
    title: 'Rutas de sendeirismo',
    durationLabel: 'Duración máxima',
    durationKey: 'a',
    loading: 'Cargando as rutas.',
    error: 'Non foi posible cargar as rutas. Téntao de novo.',
    more: 'Hai máis rutas no catálogo que non se amosan aquí.',
    filteredEmpty: 'Non hai rutas que se axusten á duración máxima escollida.',
    loadMore: 'Cargar máis',
    retry: 'Reintentar',
    showMap: 'Mostrar mapa',
    resetArea: 'Ver toda Galicia',
    mapLinks: ['scne.es', 'Política de datos do IGN'],
    loadingMore: 'Cargando máis rutas.',
    moreError: 'Non foi posible cargar máis rutas. Téntao de novo.',
    noMore: 'Non hai máis rutas.',
    names: ['Fervenza do Toxa', 'Camiño Longo'],
    fallbackNameLanguage: null,
    facts: ['3 h 40 min', '12,3 km', '846 m'],
  },
  {
    path: '/es/',
    catalogue: '/es/rutas/',
    language: 'es',
    presentation: 'Información meteorológica para elegir rutas de senderismo y entender las condiciones previstas.',
    link: 'Ir al catálogo de rutas',
    title: 'Rutas de senderismo',
    durationLabel: 'Duración máxima',
    durationKey: 'h',
    loading: 'Cargando las rutas.',
    error: 'No ha sido posible cargar las rutas. Inténtalo de nuevo.',
    more: 'Hay más rutas en el catálogo que no se muestran aquí.',
    filteredEmpty: 'No hay rutas que se ajusten a la duración máxima elegida.',
    loadMore: 'Cargar más',
    retry: 'Reintentar',
    showMap: 'Mostrar mapa',
    resetArea: 'Ver toda Galicia',
    mapLinks: ['scne.es', 'Política de datos del IGN'],
    loadingMore: 'Cargando más rutas.',
    moreError: 'No ha sido posible cargar más rutas. Inténtalo de nuevo.',
    noMore: 'No hay más rutas.',
    names: ['Cascada del Toxa', 'Camiño Longo'],
    fallbackNameLanguage: 'gl',
    facts: ['3 h 40 min', '12,3 km', '846 m'],
  },
]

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

const secondPage = {
  items: [
    {
      id: 'ruta-terceira',
      name: { gl: 'Ruta Terceira' },
      shortDescription: { gl: 'Descrición' },
      distanceMeters: 5000,
      ascentMeters: 90,
      intendedDurationMinutes: 95,
      bbox: [-8.3, 42.6, -8.2, 42.7],
    },
  ],
  nextCursor: 'second-continuation',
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

// Answers at most the given number of list requests in order, each after its
// optional hold settles; any further request reaches the managed API and is
// caught by the request count.
async function interceptList(
  page: Page,
  answers: ReadonlyArray<{ status: number; body: unknown; hold?: Promise<void> }>,
) {
  let next = 0
  await page.route((url) => url.pathname === listPath, async (route) => {
    const answer = answers[next++]!
    await answer.hold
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

// The list status precedes the link notices and the map's own status, which
// are separate live regions inside the same main landmark.
function listStatus(page: Page): Locator {
  return page.getByRole('main').getByRole('status').first()
}

// The continuation control is renamed to the retry label after a failed page.
function continuation(page: Page, entry: { loadMore: string; retry: string }): Locator {
  return page.getByRole('button', { name: new RegExp(`^(${entry.loadMore}|${entry.retry})$`) })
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
    if (entry.fallbackNameLanguage === null) {
      await expect(links.nth(1)).not.toHaveAttribute('lang')
    } else {
      await expect(links.nth(1)).toHaveAttribute('lang', entry.fallbackNameLanguage)
    }
    await expect(page.getByRole('main').getByRole('listitem').first().locator('dd')).toHaveText(entry.facts)
    await expect(page.getByText(entry.more)).toBeVisible()
    await expect(continuation(page, entry)).toHaveText(entry.loadMore)
    await expect(page.getByRole('button', { name: entry.retry, exact: true })).toHaveCount(0)

    // The inactive map block sits between the duration control and the cards.
    await page.keyboard.press('Tab')
    await expect(page.getByLabel(entry.durationLabel)).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: entry.showMap })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: entry.resetArea })).toBeFocused()
    for (const name of entry.mapLinks) {
      await page.keyboard.press('Tab')
      await expect(page.getByRole('link', { name })).toBeFocused()
    }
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

    await expect(listStatus(page)).toHaveText(entry.error)
    await expect(page.getByRole('main')).not.toContainText('error')
    await expect(page.getByRole('list')).toHaveCount(0)
    expect(await blockingAxeViolations(page, testInfo)).toEqual([])

    await page.getByRole('button', { name: entry.retry, exact: true }).focus()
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

  test(`ready: ${entry.catalogue} applies keyboard duration choices on the server`, async ({ page }, testInfo) => {
    test.skip(scenario !== 'ready', 'This assertion belongs to the ready scenario; the runner asserts it in that pass.')
    const log = observe(page)
    await interceptList(page, [
      { status: 200, body: firstPage },
      { status: 200, body: { items: [] } },
      { status: 200, body: { items: [firstPage.items[0]] } },
    ])

    await page.goto(entry.catalogue)
    const links = page.getByRole('main').getByRole('listitem').getByRole('link')
    await expect(links).toHaveText(entry.names)
    const select = page.getByLabel(entry.durationLabel)
    await select.focus()

    // Type-ahead changes a closed native select on every desktop platform,
    // unlike arrow keys, which open the picker on macOS.
    await page.keyboard.press(entry.durationKey)

    await expect(listStatus(page)).toHaveText(entry.filteredEmpty)
    await expect(page.getByRole('list')).toHaveCount(0)
    await expect(page.getByText(entry.more)).toHaveCount(0)
    await expect(select).toBeFocused()
    expect(await blockingAxeViolations(page, testInfo)).toEqual([])

    await page.keyboard.press(entry.durationKey)

    await expect(links).toHaveText([entry.names[0]!])
    await expect(page.getByText(entry.more)).toHaveCount(0)
    await expect(select).toBeFocused()
    expect(log.listRequests.map((url) => url.search))
      .toEqual(['?limit=20', '?limit=20&maxDurationMinutes=120', '?limit=20&maxDurationMinutes=240'])
    expect(unexpectedConsoleErrors(log.consoleErrors)).toEqual([])
    expect(log.failedRequests).toEqual([])
    expect(unexpectedHTTPResponses(log.unsuccessfulResponses)).toEqual([])
  })

  test(`ready: ${entry.catalogue} appends pages by keyboard and retries a failed page`, async ({ page }, testInfo) => {
    test.skip(scenario !== 'ready', 'This assertion belongs to the ready scenario; the runner asserts it in that pass.')
    const log = observe(page)
    let releaseFailure!: () => void
    const failureHold = new Promise<void>((resolve) => {
      releaseFailure = resolve
    })
    await interceptList(page, [
      { status: 200, body: firstPage },
      { status: 500, body: { status: 'error' }, hold: failureHold },
      { status: 200, body: secondPage },
      { status: 200, body: { items: [] } },
    ])

    await page.goto(entry.catalogue)
    const links = page.getByRole('main').getByRole('listitem').getByRole('link')
    await expect(links).toHaveText(entry.names)
    const button = continuation(page, entry)
    await button.focus()

    await page.keyboard.press('Enter')
    await expect(listStatus(page)).toHaveText(entry.loadingMore)
    await page.keyboard.press('Enter')
    await expect(links).toHaveText(entry.names)
    await expect(button).toBeFocused()
    releaseFailure()

    await expect(listStatus(page)).toHaveText(entry.moreError)
    await expect(button).toHaveText(entry.retry)
    await expect(button).toBeFocused()
    await expect(links).toHaveText(entry.names)
    expect(await blockingAxeViolations(page, testInfo)).toEqual([])

    await page.keyboard.press('Enter')

    await expect(links).toHaveText([...entry.names, 'Ruta Terceira'])
    await expect(links.nth(2)).toBeFocused()
    await expect(button).toHaveText(entry.loadMore)

    await button.focus()
    await page.keyboard.press('Enter')

    await expect(listStatus(page)).toHaveText(entry.noMore)
    await expect(listStatus(page)).toBeFocused()
    await expect(button).toHaveCount(0)
    await expect(links).toHaveCount(3)
    expect(await blockingAxeViolations(page, testInfo)).toEqual([])
    expect(log.listRequests.map((url) => url.search)).toEqual([
      '?limit=20',
      '?limit=20&cursor=opaque-continuation',
      '?limit=20&cursor=opaque-continuation',
      '?limit=20&cursor=second-continuation',
    ])
    // The induced 500 is the only tolerated failure, matched by its resource.
    const inducedFailure = { status: 500, url: new URL(`${listPath}?limit=20&cursor=opaque-continuation`, page.url()).toString() }
    expect(log.unsuccessfulResponses).toEqual([inducedFailure])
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
      await expect(listStatus(page)).toHaveText(entry.loading)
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
    await expect(listStatus(page)).toHaveText(entry.error)
    await expect(page.getByRole('button', { name: entry.retry, exact: true })).toBeVisible()
    await expect(page.getByRole('list')).toHaveCount(0)
    expect(await blockingAxeViolations(page, testInfo)).toEqual([])
    // The managed API's generic list 500 is contractual in this scenario.
    const contractualListResponse = { status: 500, url: firstPageURL(page) }
    expect(log.unsuccessfulResponses).toEqual([contractualListResponse])
    expect(unexpectedConsoleErrors(log.consoleErrors, contractualListResponse.url)).toEqual([])
    expect(log.failedRequests).toEqual([])
  })
}
