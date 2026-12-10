/**
 * K2: the name journey with the keyboard alone while the map is unavailable
 * (AC 1, 2, 3, 12, 13, 14), in each localized page at a desktop and a narrow
 * width. The map loads on opening and fails on the fixture's style 500, and
 * its retry control is reached by keyboard without taking focus first; the rest is the HTML alternative: a search submitted with Enter
 * that is refused as busy and retried from its own button, a result chosen
 * with the arrow keys and never by focus alone, a resolution that fails and
 * is retried, and the prepared point confirmed from the coordinate form.
 * Each step asserts the announced status and the focused control; Axe checks
 * the search error, the results, the resolution error and the reviewed point
 * against the WCAG 2.2 AA tags and must report no violation. These are
 * automated checks in emulated Chromium, not a manual screen-reader review.
 * Expected text is literal, never read from the locale resources; the
 * refusals are scripted API answers.
 */
import AxeBuilder from '@axe-core/playwright'
import { expect, type Locator, type Page, type Request, type TestInfo } from '@playwright/test'

import { resolutionRefusal, searchRefusal } from '../support/location-answers'
import { nameChoices, namedEvaluation, nameResolution, nameSearch } from '../support/location-name-answers'
import { evaluationPath, resolutionPath, searchPath, test, type LocationFixture } from '../support/location-fixtures'

const viewports = [
  { name: 'desktop', size: { width: 1280, height: 800 }, hasTouch: false },
  { name: '375 px', size: { width: 375, height: 812 }, hasTouch: true },
] as const

// Monte Pindo, the second result of the essential search, as the scenario data defines it.
const chosen = { source: 'ngbe', id: '2641210' } as const
const fragment = '#lat=42.8891&lon=-9.1244&durationHours=2'

// Reviewed locale text of the controls and announcements the journey reads.
const locales = [
  {
    code: 'gl',
    path: '/localizacions/',
    mapFailed: 'Non foi posible mostrar o mapa. A consulta segue dispoñible nesta páxina.',
    mapRetry: 'Reintentar mapa',
    searchLabel: 'Nome do lugar',
    searchRetry: 'Buscar de novo',
    searching: 'Buscando lugares.',
    busy: 'O servizo de busca está ocupado neste momento. Téntao de novo nuns segundos ou escribe as coordenadas.',
    found: 'Atopáronse 2 lugares.',
    results: 'Resultados da busca',
    population: 'O Pindo — Poboación (CartoCiudad), concello de Carnota',
    feature: 'Monte Pindo — Orografía ou área xeográfica, NGBE 4.1.2',
    resolving: 'Obtendo o punto do lugar escollido.',
    sourceFailed: 'Non foi posible consultar a fonte do lugar escollido. Téntao de novo ou escribe as coordenadas.',
    resolutionRetry: 'Obter o punto de novo',
    resolved: 'Preparouse o punto do lugar escollido. Aínda non se consultou o tempo.',
    review: ['Nome', 'Monte Pindo', 'Concello', 'Carnota', 'Latitude', '42.8891', 'Lonxitude', '-9.1244'],
    latitude: 'Latitude',
    longitude: 'Lonxitude',
    confirm: 'Consultar o punto',
    loading: 'Consultando a valoración meteorolóxica do punto.',
    loaded: 'Valoración cargada: 5 xanelas candidatas en total.',
    confirmed: 'Punto consultado: latitude 42.8891, lonxitude -9.1244',
    candidates: 'Xanelas candidatas de 2 horas',
  },
  {
    code: 'es',
    path: '/es/localizaciones/',
    mapFailed: 'No ha sido posible mostrar el mapa. La consulta sigue disponible en esta página.',
    mapRetry: 'Reintentar mapa',
    searchLabel: 'Nombre del lugar',
    searchRetry: 'Buscar de nuevo',
    searching: 'Buscando lugares.',
    busy: 'El servicio de búsqueda está ocupado en este momento. Inténtalo de nuevo en unos segundos o escribe las coordenadas.',
    found: 'Se han encontrado 2 lugares.',
    results: 'Resultados de la búsqueda',
    population: 'O Pindo — Población (CartoCiudad), municipio de Carnota',
    feature: 'Monte Pindo — Orografía o área geográfica, NGBE 4.1.2',
    resolving: 'Obteniendo el punto del lugar elegido.',
    sourceFailed: 'No ha sido posible consultar la fuente del lugar elegido. Inténtalo de nuevo o escribe las coordenadas.',
    resolutionRetry: 'Obtener el punto de nuevo',
    resolved: 'Se ha preparado el punto del lugar elegido. Todavía no se ha consultado el tiempo.',
    review: ['Nombre', 'Monte Pindo', 'Municipio', 'Carnota', 'Latitud', '42.8891', 'Longitud', '-9.1244'],
    latitude: 'Latitud',
    longitude: 'Longitud',
    confirm: 'Consultar el punto',
    loading: 'Consultando la valoración meteorológica del punto.',
    loaded: 'Valoración cargada: 5 ventanas candidatas en total.',
    confirmed: 'Punto consultado: latitud 42.8891, longitud -9.1244',
    candidates: 'Ventanas candidatas de 2 horas',
  },
] as const

type Copy = (typeof locales)[number]

const mapControl = (page: Page) => page.locator('[data-map-control]')
const mapStatus = (page: Page) => page.locator('[data-location-map]').getByRole('status')
const searchStatus = (page: Page) => page.locator('[data-search-status]')
const resolutionStatus = (page: Page) => page.locator('[data-resolution-status]')
const consultationStatus = (page: Page) => page.locator('[data-consultation-status]')
const field = (page: Page, label: string) => page.getByLabel(label, { exact: true })
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const result = (page: Page, copy: Copy, name: string) => page.getByRole('group', { name: copy.results, exact: true }).getByRole('radio', { name, exact: true })

const payloadsTo = (requests: readonly Request[], path: string) => requests
  .filter((request) => new URL(request.url()).pathname === path)
  .map((request) => request.postDataJSON() as unknown)

/** Presses `key` until `target` has focus, failing after a bounded number of steps. */
async function moveFocusTo(page: Page, target: Locator, key: 'Tab' | 'Shift+Tab' = 'Tab'): Promise<void> {
  for (let step = 0; step < 40; step++) {
    if (await target.evaluate((element) => element === document.activeElement)) return
    await page.keyboard.press(key)
  }
  await expect(target).toBeFocused()
}

/** Runs Axe with the WCAG 2.2 AA tags, attaches its full report and requires no violation. */
async function expectNoAxeViolations(page: Page, testInfo: TestInfo, state: string): Promise<void> {
  const report = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze()
  await testInfo.attach(`axe ${state}`, { body: JSON.stringify(report, null, 2), contentType: 'application/json' })
  expect(report.violations, `Axe violations: ${state}`).toEqual([])
}

/** The map failed once on opening: the failure is announced, takes no focus, and its retry is a keyboard stop. */
async function reachFailedMapByKeyboard(page: Page, copy: Copy): Promise<void> {
  await expect(mapStatus(page)).toHaveText(copy.mapFailed)
  await expect(mapControl(page)).toHaveText(copy.mapRetry)
  await expect(mapControl(page)).not.toBeFocused()
  await expect(page.locator('[data-map-canvas]')).toHaveCount(0)
  await moveFocusTo(page, mapControl(page))
}

/** Typing requests nothing; Enter submits once, and the busy refusal is announced with the focus still in the field. */
async function searchRefusedAsBusy(page: Page, location: LocationFixture, copy: Copy, requests: readonly Request[]): Promise<void> {
  location.answerSearch(nameSearch('essential').request, searchRefusal('busy'))
  const name = field(page, copy.searchLabel)
  await moveFocusTo(page, name, 'Shift+Tab')
  await page.keyboard.type('Pindo')
  await expect(name).toHaveValue('Pindo')
  expect(requests.filter((request) => new URL(request.url()).pathname.startsWith('/api/'))).toEqual([])
  await page.keyboard.press('Enter')
  await expect(searchStatus(page)).toHaveText(copy.busy)
  await expect(name).toBeFocused()
}

/** The retry announces its loading, stays focused through settlement and offers both results unchosen. */
async function retrySearch(page: Page, location: LocationFixture, copy: Copy): Promise<void> {
  const hold = location.hold()
  const { request, answer } = nameSearch('essential')
  location.answerSearch(request, answer, hold)
  const retry = button(page, copy.searchRetry)
  await moveFocusTo(page, retry)
  await page.keyboard.press('Enter')
  await hold.requested
  await expect(searchStatus(page)).toHaveText(copy.searching)
  await expect(retry).toHaveAttribute('aria-disabled', 'true')
  await expect(retry).toBeFocused()
  hold.release()
  await hold.settled
  await expect(searchStatus(page)).toHaveText(copy.found)
  await expect(retry).toBeFocused()
  await expect(result(page, copy, copy.population)).not.toBeChecked()
  await expect(result(page, copy, copy.feature)).not.toBeChecked()
}

/** Focus alone chooses nothing; the arrow key chooses the second result, whose resolution fails and keeps the focus. */
async function chooseFeatureAndFail(page: Page, location: LocationFixture, copy: Copy, requests: readonly Request[]): Promise<void> {
  const hold = location.hold()
  location.answerResolution(chosen, resolutionRefusal('source_unavailable'), hold)
  const population = result(page, copy, copy.population)
  const feature = result(page, copy, copy.feature)
  await page.keyboard.press('Tab')
  await expect(population).toBeFocused()
  await expect(population).not.toBeChecked()
  expect(payloadsTo(requests, resolutionPath)).toEqual([])

  await page.keyboard.press('ArrowDown')
  await hold.requested
  await expect(resolutionStatus(page)).toHaveText(copy.resolving)
  await expect(feature).toBeChecked()
  await expect(feature).toBeFocused()
  hold.release()
  await hold.settled
  await expect(resolutionStatus(page)).toHaveText(copy.sourceFailed)
  await expect(feature).toBeFocused()
  await expect(page.locator('[data-resolution-review]')).toHaveCount(0)
  await expect(field(page, copy.latitude)).toHaveValue('')
  await expect(field(page, copy.longitude)).toHaveValue('')
}

/** The resolution retry is the next control; its success prepares the fields, keeps the focus and consults nothing. */
async function retryResolution(page: Page, location: LocationFixture, copy: Copy, requests: readonly Request[]): Promise<void> {
  location.answerResolution(chosen, nameResolution(chosen))
  const retry = button(page, copy.resolutionRetry)
  await page.keyboard.press('Tab')
  await expect(retry).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(resolutionStatus(page)).toHaveText(copy.resolved)
  await expect(retry).toBeFocused()
  await expect(page.locator('[data-resolution-review] dt, [data-resolution-review] dd')).toHaveText([...copy.review])
  await expect(field(page, copy.latitude)).toHaveValue('42.8891')
  await expect(field(page, copy.longitude)).toHaveValue('-9.1244')
  await expect(page.locator('[data-confirmed-point]')).toHaveCount(0)
  expect(payloadsTo(requests, evaluationPath)).toEqual([])
}

/** Only the confirmation button consults the prepared point; focus stays on it while loading and with the result. */
async function confirmByKeyboard(page: Page, location: LocationFixture, copy: Copy): Promise<void> {
  const hold = location.hold()
  const { request, answer } = namedEvaluation(chosen)
  location.answerEvaluation(request, answer, hold)
  const confirm = button(page, copy.confirm)
  await moveFocusTo(page, confirm)
  await page.keyboard.press('Enter')
  await hold.requested
  await expect(consultationStatus(page)).toHaveText(copy.loading)
  await expect(confirm).toBeFocused()
  hold.release()
  await hold.settled
  await expect(consultationStatus(page)).toHaveText(copy.loaded)
  await expect(page.locator('[data-confirmed-point]')).toHaveText(copy.confirmed)
  await expect(page.getByRole('heading', { name: copy.candidates, exact: true })).toBeVisible()
  await expect(confirm).toBeFocused()
  await expect(page).toHaveURL(new RegExp(`${copy.path}${fragment}$`))
}

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size, hasTouch: viewport.hasTouch })

    for (const copy of locales) {
      test(`K2 ${copy.code}: ${copy.path} searches, chooses, retries and confirms a named point with the keyboard alone while the map is unavailable`, async ({ page, location }, testInfo) => {
        const requests: Request[] = []
        page.on('request', (request) => requests.push(request))
        location.failMapStyle()
        await page.goto(copy.path)
        await expect(page.locator('html')).toHaveAttribute('lang', copy.code)

        await reachFailedMapByKeyboard(page, copy)
        await searchRefusedAsBusy(page, location, copy, requests)
        await expectNoAxeViolations(page, testInfo, 'search error')
        await retrySearch(page, location, copy)
        await expectNoAxeViolations(page, testInfo, 'results')
        await chooseFeatureAndFail(page, location, copy, requests)
        await expectNoAxeViolations(page, testInfo, 'resolution error')
        await retryResolution(page, location, copy, requests)
        await expectNoAxeViolations(page, testInfo, 'reviewed point')
        await confirmByKeyboard(page, location, copy)

        const search = nameSearch('essential').request
        expect(payloadsTo(requests, searchPath)).toEqual([search, search])
        expect(nameChoices('essential')[1]).toEqual(chosen)
        expect(payloadsTo(requests, resolutionPath)).toEqual([chosen, chosen])
        expect(payloadsTo(requests, evaluationPath)).toEqual([namedEvaluation(chosen).request])
        expect(requests.filter((request) => /pindo/i.test(request.url()))).toEqual([])
        // The failed map is never retried on its own and stays one keyboard step away.
        await expect(mapStatus(page)).toHaveText(copy.mapFailed)
        await expect(mapControl(page)).toHaveText(copy.mapRetry)
        await expect(page.locator('[data-map-canvas]')).toHaveCount(0)
        expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
        expect(location.cartography.foreign).toEqual([])
        location.expectClean()
      })
    }
  })
}
