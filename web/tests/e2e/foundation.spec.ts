import AxeBuilder from '@axe-core/playwright'
import { expect, type Locator, type Page, type TestInfo, test } from '@playwright/test'

import { evaluateAxeViolations } from '../support/accessibility'
import { type BrowserConsoleError, unexpectedConsoleErrors } from '../support/console'
import { type BrowserHTTPResponse, unexpectedHTTPResponses } from '../support/network'
import { scenarioTag } from '../support/scenario'

const entries = [
  {
    path: '/',
    catalogue: '/rutas/',
    language: 'gl',
    presentation: 'Consulta o tempo previsto para saír camiñar por Galicia e mira que condicións atoparás en cada tramo.',
    link: 'Escoller unha ruta',
    loading: 'Cargando as rutas.',
    error: 'Non foi posible cargar as rutas. Téntao de novo.',
    retry: 'Reintentar',
  },
  {
    path: '/es/',
    catalogue: '/es/rutas/',
    language: 'es',
    presentation: 'Consulta el tiempo previsto para salir a caminar por Galicia y mira qué condiciones encontrarás en cada tramo.',
    link: 'Elegir una ruta',
    loading: 'Cargando las rutas.',
    error: 'No ha sido posible cargar las rutas. Inténtalo de nuevo.',
    retry: 'Reintentar',
  },
]

const listPath = '/api/v1/routes'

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

for (const entry of entries) {
  test.describe('without JavaScript', () => {
    test.use({ javaScriptEnabled: false })

    test(`ready: ${entry.path} offers an ordinary link to the catalogue shell`, { tag: scenarioTag('ready') }, async ({ page }) => {
      const log = observe(page)

      await page.goto(entry.path)

      await expect(page).toHaveURL(new URL(entry.path, page.url()).toString())
      await expect(page.locator('html')).toHaveAttribute('lang', entry.language)
      await expect(page.locator('link[rel="canonical"]'))
        .toHaveAttribute('href', `https://saefora.com${entry.path}`)
      await expect(page.getByText(entry.presentation)).toBeVisible()
      const link = page.getByRole('main').getByRole('link', { name: entry.link })
      await expect(link).toHaveAttribute('href', entry.catalogue)

      await link.click()

      await expect(page).toHaveURL(new URL(entry.catalogue, page.url()).toString())
      await expect(listStatus(page)).toHaveText(entry.loading)
      expect(log.listRequests).toEqual([])
      expect(unexpectedHTTPResponses(log.unsuccessfulResponses)).toEqual([])
    })
  })

  test(`unavailable: ${entry.path} stays home without the API and its catalogue entry shows safe feedback without diagnostics`, { tag: scenarioTag('unavailable') }, async ({ page }, testInfo) => {
    const log = observe(page)

    await page.goto(entry.path)
    await expect(page.getByText(entry.presentation)).toBeVisible()
    await expect(page).toHaveURL(new URL(entry.path, page.url()).toString())
    expect(log.listRequests).toEqual([])
    expect(await blockingAxeViolations(page, testInfo)).toEqual([])

    await page.getByRole('main').getByRole('link', { name: entry.link }).click()

    await expect(page).toHaveURL(new URL(entry.catalogue, page.url()).toString())
    await expect(page.locator('html')).toHaveAttribute('lang', entry.language)
    await expect(listStatus(page)).toHaveText(entry.error)
    await expect(page.getByRole('button', { name: entry.retry, exact: true })).toBeVisible()
    await expect(page.getByRole('main').getByRole('list')).toHaveCount(0)
    expect(await blockingAxeViolations(page, testInfo)).toEqual([])
    // The managed API's generic list 500 is contractual in this scenario.
    const contractualListResponse = { status: 500, url: firstPageURL(page) }
    expect(log.unsuccessfulResponses).toEqual([contractualListResponse])
    expect(unexpectedConsoleErrors(log.consoleErrors, contractualListResponse.url)).toEqual([])
    expect(log.failedRequests).toEqual([])
  })
}
