import { readFile } from 'node:fs/promises'

import { expect, type Page, test } from '@playwright/test'

import { type BrowserConsoleError } from '../support/console'
import { serveBlankCartography } from '../support/detail-map-fixtures'
import { type BrowserHTTPResponse } from '../support/network'
import { parseSmokeManifest, scenarioTag, type SmokeRoute } from '../support/scenario'

// Real catalogue smoke: the managed API reads routes that the Go owner
// TestRouteExperienceCatalogueBrowserSmoke published for this run. No list
// request is intercepted; the map loads on a blank style and is never used.

const listPath = '/api/v1/routes'
const durationFacts = { 220: '3 h 40 min', 250: '4 h 10 min' }

const locales = [
  {
    catalogue: '/rutas/',
    language: 'gl' as const,
    durationLabel: 'Duración máxima',
    durationKey: 'a',
    loaded: 'Rutas cargadas.',
    areaDurationEmpty: 'Non hai rutas na zona indicada que se axusten á duración máxima escollida.',
  },
  {
    catalogue: '/es/rutas/',
    language: 'es' as const,
    durationLabel: 'Duración máxima',
    durationKey: 'h',
    loaded: 'Rutas cargadas.',
    areaDurationEmpty: 'No hay rutas en la zona indicada que se ajusten a la duración máxima elegida.',
  },
]

type Observation = {
  consoleErrors: BrowserConsoleError[]
  pageErrors: string[]
  failedRequests: string[]
  unsuccessfulResponses: BrowserHTTPResponse[]
  listResponses: { search: string; status: number }[]
}

// Maps load on opening; the IGN style is answered with a blank one so the
// smoke stays within the deployed site and observes no failed request.
test.beforeEach(({ page }) => serveBlankCartography(page))

function observe(page: Page): Observation {
  const observation: Observation = { consoleErrors: [], pageErrors: [], failedRequests: [], unsuccessfulResponses: [], listResponses: [] }
  page.on('console', (message) => {
    if (message.type() === 'error') {
      observation.consoleErrors.push({ text: message.text(), url: message.location().url })
    }
  })
  page.on('pageerror', (error) => observation.pageErrors.push(error.message))
  page.on('requestfailed', (request) => observation.failedRequests.push(request.url()))
  page.on('response', (response) => {
    const url = new URL(response.url())
    if (url.pathname === listPath) {
      observation.listResponses.push({ search: url.search, status: response.status() })
    }
    if (response.status() >= 400) {
      observation.unsuccessfulResponses.push({ status: response.status(), url: response.url() })
    }
  })
  return observation
}

async function ownedManifest() {
  const path = process.env.E2E_SMOKE_MANIFEST
  if (path === undefined) {
    throw new Error('The smoke scenario requires E2E_SMOKE_MANIFEST.')
  }
  return parseSmokeManifest(await readFile(path, 'utf8'))
}

for (const locale of locales) {
  const shownName = (route: SmokeRoute) => route.name[locale.language] ?? route.name.gl

  test(`smoke: ${locale.catalogue} lists the owned routes of a linked area and filters four hours by keyboard`, { tag: scenarioTag('smoke') }, async ({ page }) => {
    const manifest = await ownedManifest()
    const observation = observe(page)
    const area = `bbox=${manifest.area}`

    await page.goto(`${locale.catalogue}?bbox=${manifest.area}`)

    const items = page.getByRole('main').getByRole('listitem')
    const links = items.getByRole('link')
    await expect(links).toHaveText(manifest.routes.map(shownName))
    for (const [index, route] of manifest.routes.entries()) {
      await expect(links.nth(index)).toHaveAttribute('href', `${locale.catalogue}${route.id}/`)
      await expect(items.nth(index).locator('dd').first()).toHaveText(durationFacts[route.intendedDurationMinutes as 220 | 250])
      // A name without a reviewed translation keeps its Galician language.
      if (route.name[locale.language] === undefined) {
        await expect(links.nth(index)).toHaveAttribute('lang', 'gl')
      } else {
        await expect(links.nth(index)).not.toHaveAttribute('lang')
      }
    }

    const select = page.getByLabel(locale.durationLabel)
    await select.focus()
    await page.keyboard.press(locale.durationKey)
    await expect(page.getByRole('main').getByRole('status').first()).toHaveText(locale.areaDurationEmpty)
    await page.keyboard.press(locale.durationKey)

    await expect(links).toHaveText([shownName(manifest.short)])
    await expect(page.getByRole('main').getByRole('status').first()).toHaveText(locale.loaded)
    await expect(select).toBeFocused()

    // Chromium joins type-ahead keys within one second and opens the picker
    // for Home or arrows on macOS, so "any duration" is chosen directly.
    await select.selectOption('')
    await expect(links).toHaveText(manifest.routes.map(shownName))

    expect(observation.listResponses).toEqual([
      { search: `?limit=20&${area}`, status: 200 },
      { search: `?limit=20&${area}&maxDurationMinutes=120`, status: 200 },
      { search: `?limit=20&${area}&maxDurationMinutes=240`, status: 200 },
      { search: `?limit=20&${area}`, status: 200 },
    ])
    expect(observation.pageErrors).toEqual([])
    expect(observation.consoleErrors).toEqual([])
    expect(observation.failedRequests).toEqual([])
    expect(observation.unsuccessfulResponses).toEqual([])
  })
}
