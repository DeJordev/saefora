/**
 * Q1, the essential name journey, in each localized page at a desktop and a
 * narrow width: the processing disclosure and source attribution before any
 * request, a search sent only on submission (the button on desktop, Enter at
 * the narrow width), its loading before the held answer, distinct population
 * and feature results with no default choice, the exact source and
 * identifier of a non-first choice resolved under a held answer, the current
 * metadata and representative-point notice of its review, and weather only
 * after explicit confirmation of the prepared coordinates, without the map.
 * Expected text, coordinates and fragments are written here from the
 * reviewed locale resources and scenario data, never computed with the
 * application's formatters; the answers' admission belongs to server tests.
 */
import { expect, type Page, type Request } from '@playwright/test'

import { nameChoices, namedEvaluation, nameResolution, nameSearch } from '../support/location-name-answers'
import { evaluationPath, resolutionPath, searchPath, test, type LocationFixture } from '../support/location-fixtures'

const viewports = [
  { name: 'desktop', size: { width: 1280, height: 800 }, hasTouch: false, submitWith: 'button' },
  { name: '375 px', size: { width: 375, height: 812 }, hasTouch: true, submitWith: 'Enter' },
] as const

// Monte Pindo, the second result of the essential search, as the scenario data defines it.
const chosen = { source: 'ngbe', id: '2641210' } as const
const fragment = '#lat=42.8891&lon=-9.1244&durationHours=2'

// Reviewed locale text of the controls, announcements and labels the journey reads.
const locales = [
  {
    code: 'gl',
    path: '/localizacions/',
    disclosure: 'Ao premer «Buscar», o texto envíase a CartoCiudad a través do servidor de Sae Fora; ao Nomenclátor Xeográfico Básico de España (NGBE) só chegan os identificadores dos resultados. Ao escoller un resultado, envíanse só a súa fonte e o seu identificador, a través do mesmo servidor, a CartoCiudad ou ao NGBE para obter o punto que o representa. Mentres escribes non se envía nada. Non podemos garantir como conservan as fontes as peticións nin que estean dispoñibles.',
    searchLabel: 'Nome do lugar',
    search: 'Buscar',
    searching: 'Buscando lugares.',
    found: 'Atopáronse 2 lugares.',
    results: 'Resultados da busca',
    resultNotice: 'A lista mostra como moito 10 resultados, na orde en que os entrega a fonte. Escoller un resultado aínda non consulta o tempo.',
    incomplete: 'A busca pode estar incompleta: é posible que falten lugares. Proba cun nome máis concreto.',
    population: 'O Pindo — Poboación (CartoCiudad), concello de Carnota',
    feature: 'Monte Pindo — Orografía ou área xeográfica, NGBE 4.1.2',
    resolving: 'Obtendo o punto do lugar escollido.',
    resolved: 'Preparouse o punto do lugar escollido. Aínda non se consultou o tempo.',
    review: ['Nome', 'Monte Pindo', 'Concello', 'Carnota', 'Latitude', '42.8891', 'Lonxitude', '-9.1244'],
    representative: 'Este é o punto que a fonte usa para representar o lugar. O tempo calcularase só para este punto, non para toda a área que poida abarcar o nome.',
    confirmation: 'Revisa as coordenadas e confírmaas no formulario de coordenadas para consultar o tempo.',
    latitude: 'Latitude',
    longitude: 'Lonxitude',
    confirm: 'Consultar o punto',
    loading: 'Consultando a valoración meteorolóxica do punto.',
    loaded: 'Valoración cargada: 5 xanelas candidatas en total.',
    confirmed: 'Punto consultado: latitude 42.8891, lonxitude -9.1244',
    selected: ['Punto escollido', 'latitude 42.8891, lonxitude -9.1244'],
    candidates: 'Xanelas candidatas de 2 horas',
    weatherSource: 'Cada xanela valórase coa política de sendeirismo a partir de catro indicadores: precipitación, vento, temperatura e luz diúrna. Os datos proceden de MeteoGalicia (MeteoSIX).',
  },
  {
    code: 'es',
    path: '/es/localizaciones/',
    disclosure: 'Al pulsar «Buscar», el texto se envía a CartoCiudad a través del servidor de Sae Fora; al Nomenclátor Geográfico Básico de España (NGBE) solo llegan los identificadores de los resultados. Al elegir un resultado, se envían solo su fuente y su identificador, a través del mismo servidor, a CartoCiudad o al NGBE para obtener el punto que lo representa. Mientras escribes no se envía nada. No podemos garantizar cómo conservan las fuentes las peticiones ni que estén disponibles.',
    searchLabel: 'Nombre del lugar',
    search: 'Buscar',
    searching: 'Buscando lugares.',
    found: 'Se han encontrado 2 lugares.',
    results: 'Resultados de la búsqueda',
    resultNotice: 'La lista muestra como mucho 10 resultados, en el orden en que los entrega la fuente. Elegir un resultado todavía no consulta el tiempo.',
    incomplete: 'La búsqueda puede estar incompleta: es posible que falten lugares. Prueba con un nombre más concreto.',
    population: 'O Pindo — Población (CartoCiudad), municipio de Carnota',
    feature: 'Monte Pindo — Orografía o área geográfica, NGBE 4.1.2',
    resolving: 'Obteniendo el punto del lugar elegido.',
    resolved: 'Se ha preparado el punto del lugar elegido. Todavía no se ha consultado el tiempo.',
    review: ['Nombre', 'Monte Pindo', 'Municipio', 'Carnota', 'Latitud', '42.8891', 'Longitud', '-9.1244'],
    representative: 'Este es el punto que la fuente usa para representar el lugar. El tiempo se calculará solo para este punto, no para toda el área que pueda abarcar el nombre.',
    confirmation: 'Revisa las coordenadas y confírmalas en el formulario de coordenadas para consultar el tiempo.',
    latitude: 'Latitud',
    longitude: 'Longitud',
    confirm: 'Consultar el punto',
    loading: 'Consultando la valoración meteorológica del punto.',
    loaded: 'Valoración cargada: 5 ventanas candidatas en total.',
    confirmed: 'Punto consultado: latitud 42.8891, longitud -9.1244',
    selected: ['Punto elegido', 'latitud 42.8891, longitud -9.1244'],
    candidates: 'Ventanas candidatas de 2 horas',
    weatherSource: 'Cada ventana se valora con la política de senderismo a partir de cuatro indicadores: precipitación, viento, temperatura y luz diurna. Los datos proceden de MeteoGalicia (MeteoSIX).',
  },
] as const

type Copy = (typeof locales)[number]
type Viewport = (typeof viewports)[number]

// Licensor formulas and destinations, identical in every locale.
const attributions = [
  { text: 'CC BY 4.0 www.scne.es/productos.html#CartoCiudad', href: 'https://www.scne.es/productos.html#CartoCiudad' },
  { text: 'NGBE Continua CC-BY 4.0 ign.es', href: 'https://www.ign.es/' },
]

/** Every request the page makes, in order, to check identity and that no URL carries the name. */
function observeRequests(page: Page): Request[] {
  const requests: Request[] = []
  page.on('request', (request) => requests.push(request))
  return requests
}

const payloadsTo = (requests: readonly Request[], path: string) => requests
  .filter((request) => new URL(request.url()).pathname === path)
  .map((request) => request.postDataJSON() as unknown)

/** Counts geolocation calls without granting any; the page must never make one. */
async function guardGeolocation(page: Page): Promise<void> {
  await page.addInitScript(() => {
    const counted = window as unknown as { geolocationCalls: number }
    counted.geolocationCalls = 0
    for (const method of ['getCurrentPosition', 'watchPosition'] as const) {
      navigator.geolocation[method] = () => {
        counted.geolocationCalls += 1
        return 0
      }
    }
  })
}

const searchStatus = (page: Page) => page.locator('[data-search-status]')
const resolutionStatus = (page: Page) => page.locator('[data-resolution-status]')
const field = (page: Page, label: string) => page.getByLabel(label, { exact: true })
const results = (page: Page, copy: Copy) => page.getByRole('group', { name: copy.results, exact: true })

/** Disclosure and attribution precede any request; typing the name requests nothing. */
async function typeName(page: Page, copy: Copy, requests: readonly Request[]): Promise<void> {
  const search = page.locator('section[aria-labelledby="location-search-heading"]')
  await expect(search.getByText(copy.disclosure, { exact: true })).toBeVisible()
  const links = search.locator('[data-search-attribution] a')
  await expect(links).toHaveText(attributions.map(({ text }) => text))
  for (const [index, { href }] of attributions.entries()) {
    await expect(links.nth(index)).toHaveAttribute('href', href)
    await expect(links.nth(index)).toHaveAttribute('rel', 'noreferrer noopener')
  }
  await field(page, copy.searchLabel).pressSequentially('Pindo')
  await expect(field(page, copy.searchLabel)).toHaveValue('Pindo')
  expect(requests.filter((request) => new URL(request.url()).pathname.startsWith('/api/'))).toEqual([])
}

/** Submits once, shows loading before the held answer and offers both results without a choice. */
async function submitSearch(page: Page, location: LocationFixture, copy: Copy, viewport: Viewport): Promise<void> {
  const hold = location.hold()
  const { request, answer } = nameSearch('essential')
  location.answerSearch(request, answer, hold)
  const submitter = viewport.submitWith === 'button'
    ? page.getByRole('button', { name: copy.search, exact: true })
    : field(page, copy.searchLabel)
  if (viewport.submitWith === 'button') await submitter.click()
  else await submitter.press('Enter')
  await hold.requested
  await expect(searchStatus(page)).toHaveText(copy.searching)
  await expect(results(page, copy)).toHaveCount(0)
  hold.release()
  await hold.settled

  await expect(searchStatus(page)).toHaveText(copy.found)
  await expect(submitter).toBeFocused()
  await expect(results(page, copy).getByRole('radio')).toHaveCount(2)
  await expect(results(page, copy).getByRole('radio', { name: copy.population, exact: true })).not.toBeChecked()
  await expect(results(page, copy).getByRole('radio', { name: copy.feature, exact: true })).not.toBeChecked()
  await expect(results(page, copy).getByText(copy.resultNotice, { exact: true })).toBeVisible()
  await expect(page.getByText(copy.incomplete, { exact: true })).toHaveCount(0)
}

/** Choosing the second result resolves exactly it; only its success prepares the coordinates. */
async function chooseFeature(page: Page, location: LocationFixture, copy: Copy, evaluations: () => unknown[]): Promise<void> {
  const hold = location.hold()
  location.answerResolution(chosen, nameResolution(chosen), hold)
  const feature = results(page, copy).getByRole('radio', { name: copy.feature, exact: true })
  await feature.check()
  await hold.requested
  await expect(resolutionStatus(page)).toHaveText(copy.resolving)
  await expect(field(page, copy.latitude)).toHaveValue('')
  await expect(field(page, copy.longitude)).toHaveValue('')
  hold.release()
  await hold.settled

  await expect(resolutionStatus(page)).toHaveText(copy.resolved)
  const review = page.locator('[data-resolution-review]')
  await expect(review.locator('dt, dd')).toHaveText([...copy.review])
  await expect(review.getByText(copy.representative, { exact: true })).toBeVisible()
  await expect(review.getByText(copy.confirmation, { exact: true })).toBeVisible()
  await expect(field(page, copy.latitude)).toHaveValue('42.8891')
  await expect(field(page, copy.longitude)).toHaveValue('-9.1244')
  await expect(feature).toBeChecked()
  await expect(feature).toBeFocused()
  await expect(page.locator('[data-confirmed-point]')).toHaveCount(0)
  expect(evaluations()).toEqual([])
}

/** Explicit confirmation of the prepared fields consults the resolved point and attributes it. */
async function confirmResolvedPoint(page: Page, location: LocationFixture, copy: Copy): Promise<void> {
  const hold = location.hold()
  const { request, answer } = namedEvaluation(chosen)
  location.answerEvaluation(request, answer, hold)
  const confirm = page.getByRole('button', { name: copy.confirm, exact: true })
  await confirm.click()
  await hold.requested
  await expect(page.locator('[data-consultation-status]')).toHaveText(copy.loading)
  await expect(page.locator('[data-confirmed-point]')).toHaveText(copy.confirmed)
  hold.release()
  await hold.settled

  await expect(page.locator('[data-consultation-status]')).toHaveText(copy.loaded)
  await expect(page.getByRole('heading', { name: copy.candidates, exact: true })).toBeVisible()
  await expect(page.locator('[data-provenance-selected] > :is(dt, dd)')).toHaveText(copy.selected)
  await expect(page.getByText(copy.weatherSource, { exact: true })).toBeVisible()
  await expect(page).toHaveURL(new RegExp(`${copy.path}${fragment}$`))
  await expect(confirm).toBeFocused()
}

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size, hasTouch: viewport.hasTouch })

    for (const copy of locales) {
      test(`Q1 ${copy.code}: ${copy.path} searches a name on submission, resolves the chosen result and consults it only after confirmation`, async ({ page, location }) => {
        const requests = observeRequests(page)
        await guardGeolocation(page)
        await page.goto(copy.path)
        await expect(page.locator('html')).toHaveAttribute('lang', copy.code)

        await typeName(page, copy, requests)
        await submitSearch(page, location, copy, viewport)
        await chooseFeature(page, location, copy, () => payloadsTo(requests, evaluationPath))
        await confirmResolvedPoint(page, location, copy)

        expect(payloadsTo(requests, searchPath)).toEqual([nameSearch('essential').request])
        expect(nameChoices('essential')[1]).toEqual(chosen)
        expect(payloadsTo(requests, resolutionPath)).toEqual([chosen])
        expect(payloadsTo(requests, evaluationPath)).toEqual([namedEvaluation(chosen).request])
        expect(requests.filter((request) => /pindo/i.test(request.url()))).toEqual([])
        expect(await page.evaluate(() => (window as unknown as { geolocationCalls: number }).geolocationCalls)).toBe(0)
        await expect(page.locator('[data-map-canvas] canvas')).toHaveCount(1)
        expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
        expect(location.cartography.foreign).toEqual([])
        location.expectClean()
      })
    }
  })
}
