/**
 * Q2–Q5, alternatives and failures of the name search: ten same-name results
 * told apart without a default choice and refined explicitly (Q2), complete
 * and incomplete empty searches with coordinates still available (Q3), busy
 * and unavailable searches recovered only by explicit retries beside
 * confirmed weather that survives them (Q4), and resolution refusals that
 * invent no point before a retried choice prepares one (Q5). Expected text,
 * labels and coordinates are written here from the reviewed locale resources
 * and scenario data; the refusals are scripted API answers, so admission,
 * classification and provider behaviour stay with the server tests.
 */
import { expect, type Page, type Request } from '@playwright/test'

import { resolutionRefusal, searchRefusal } from '../support/location-answers'
import { coordinateAnswer, coordinateRequest, essentialEvaluation, pointA } from '../support/location-coordinate-answers'
import { nameChoices, nameResolution, nameSearch, type NameSearchScenario } from '../support/location-name-answers'
import { evaluationPath, resolutionPath, searchPath, test, type LocationFixture } from '../support/location-fixtures'

const gl = {
  path: '/localizacions/',
  name: 'Nome do lugar',
  search: 'Buscar',
  retry: 'Buscar de novo',
  results: 'Resultados da busca',
  latitude: 'Latitude',
  longitude: 'Lonxitude',
  confirm: 'Consultar o punto',
  duration: 'Duración das xanelas',
  incomplete: 'A busca pode estar incompleta: é posible que falten lugares. Proba cun nome máis concreto.',
  limited: 'A lista mostra como moito 10 resultados, na orde en que os entrega a fonte. Escoller un resultado aínda non consulta o tempo.',
  loaded: 'Valoración cargada: 5 xanelas candidatas en total.',
  confirmed: 'Punto consultado: latitude 42.8806, lonxitude -8.5457',
}
const es = {
  path: '/es/localizaciones/',
  name: 'Nombre del lugar',
  search: 'Buscar',
  retryPoint: 'Obtener el punto de nuevo',
  results: 'Resultados de la búsqueda',
  latitude: 'Latitud',
  longitude: 'Longitud',
  confirm: 'Consultar el punto',
  duration: 'Duración de las ventanas',
  incomplete: 'La búsqueda puede estar incompleta: es posible que falten lugares. Prueba con un nombre más concreto.',
  empty: 'No se ha encontrado ningún lugar con ese nombre. Prueba con otro nombre o escribe las coordenadas.',
  loaded: 'Valoración cargada: 5 ventanas candidatas en total.',
  confirmed: 'Punto consultado: latitud 42.8806, longitud -8.5457',
}
// The essential search's population and feature, as the scenario data defines them.
const chosenPopulation = { source: 'cartociudad_population', id: '15019000401' } as const
const chosenFeature = { source: 'ngbe', id: '2641210' } as const
const pointAFragment = '#lat=42.8806&lon=-8.5457&durationHours=2'

function observeRequests(page: Page): Request[] {
  const requests: Request[] = []
  page.on('request', (request) => requests.push(request))
  return requests
}

const payloadsTo = (requests: readonly Request[], path: string) => requests
  .filter((request) => new URL(request.url()).pathname === path)
  .map((request) => request.postDataJSON() as unknown)
const searchesOf = (...scenarios: NameSearchScenario[]) => scenarios.map((scenario) => nameSearch(scenario).request)

function scriptSearches(location: LocationFixture, ...scenarios: NameSearchScenario[]): void {
  for (const scenario of scenarios) location.answerSearch(nameSearch(scenario).request, nameSearch(scenario).answer)
}

const searchStatus = (page: Page) => page.locator('[data-search-status]')
const resolutionStatus = (page: Page) => page.locator('[data-resolution-status]')
const field = (page: Page, label: string) => page.getByLabel(label, { exact: true })
const results = (page: Page, name: string) => page.getByRole('group', { name, exact: true })
const resultLabels = (page: Page, name: string) => results(page, name).locator('label')
const rows = (page: Page) => page.locator('section[aria-labelledby="candidates-heading"] [data-candidate-master-detail] ol > li > button')

/** No URL carries a submitted name, the map loads once on opening and nothing failed beyond the scripted refusals. */
function expectPrivateAndClean(requests: readonly Request[], location: LocationFixture, names: RegExp): void {
  expect(requests.filter((request) => names.test(decodeURIComponent(request.url())))).toEqual([])
  expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
  expect(location.cartography.foreign).toEqual([])
  location.expectClean()
}

/** Confirms point A by its coordinate form and waits for its weather. */
async function confirmPointA(page: Page, location: LocationFixture, copy: typeof gl | typeof es): Promise<void> {
  const request = coordinateRequest(pointA)
  location.answerEvaluation(request, coordinateAnswer(request, essentialEvaluation(2)))
  await field(page, copy.latitude).fill('42.8806')
  await field(page, copy.longitude).fill('-8.5457')
  await page.getByRole('button', { name: copy.confirm, exact: true }).click()
  await expect(page.locator('[data-consultation-status]')).toHaveText(copy.loaded)
  await expect(page.locator('[data-confirmed-point]')).toHaveText(copy.confirmed)
}

/** Everything the confirmed weather shows, to prove that search and resolution outcomes leave it alone. */
async function weather(page: Page, copy: typeof gl | typeof es) {
  return {
    status: await page.locator('[data-consultation-status]').textContent(),
    point: await page.locator('[data-confirmed-point]').textContent(),
    context: await page.locator('[data-consultation-context]').textContent(),
    duration: await field(page, copy.duration).inputValue(),
    day: await page.getByRole('group', { name: 'Día' }).getByRole('button', { pressed: true }).getAttribute('data-day-date'),
    dayStatus: await page.locator('[data-day-status]').textContent(),
    rows: await rows(page).allTextContents(),
    url: page.url(),
  }
}

test.describe('desktop', () => {
  test.use({ viewport: { width: 1280, height: 800 }, hasTouch: false })

  test('Q2 gl: ten same-name results are told apart without a default choice and an incomplete search is refined explicitly', async ({ page, location }) => {
    const requests = observeRequests(page)
    scriptSearches(location, 'ambiguous', 'refined')
    const leadingZeros = nameChoices('refined')[1]!
    location.answerResolution(leadingZeros, nameResolution(leadingZeros))
    await page.goto(gl.path)

    const name = field(page, gl.name)
    await name.fill('Castro')
    await page.getByRole('button', { name: gl.search, exact: true }).click()
    await expect(searchStatus(page)).toHaveText('Atopáronse 10 lugares.')
    await expect(resultLabels(page, gl.results)).toHaveText([
      'O Castro — Poboación (CartoCiudad), concello de Boiro',
      'O Castro — Poboación (CartoCiudad), concello de Lugo',
      'O Castro — Poboación (CartoCiudad), concello de Ourense',
      'O Castro — Poboación (CartoCiudad), concello de Pontevedra',
      'O Castro — Poboación (CartoCiudad), concello de Monforte de Lemos',
      'O Castro — Poboación (CartoCiudad), concello de Ferrol',
      'O Castro — Poboación, NGBE 2.1.8, concello de Boiro',
      'O Castro — Orografía ou área xeográfica, NGBE 4.1.2, concello de Boiro',
      'O Castro — Hidrografía continental, NGBE 5.1, concello de Ribadavia',
      'O Castro — Relevo ou hidrografía costeira, NGBE 6.2.1',
    ])
    await expect(results(page, gl.results).locator('input:checked')).toHaveCount(0)
    await expect(results(page, gl.results).getByText(gl.limited, { exact: true })).toBeVisible()
    await expect(page.getByText(gl.incomplete, { exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: gl.search, exact: true })).toBeFocused()

    // Refining is typing and then submitting; typing alone withdraws the list and requests nothing.
    await name.fill('Castro Boiro')
    await expect(searchStatus(page)).toBeEmpty()
    await expect(results(page, gl.results)).toHaveCount(0)
    await expect(page.getByText(gl.incomplete, { exact: true })).toHaveCount(0)
    expect(payloadsTo(requests, searchPath)).toEqual(searchesOf('ambiguous'))
    await name.press('Enter')
    await expect(searchStatus(page)).toHaveText('Atopáronse 3 lugares.')
    const refined = results(page, gl.results).getByRole('radio')
    await expect(resultLabels(page, gl.results)).toHaveText([
      'O Castro — Poboación (CartoCiudad), concello de Boiro',
      'O Castro — Poboación, NGBE 2.1.8, concello de Boiro',
      'O Castro — Orografía ou área xeográfica, NGBE 4.1.2, concello de Boiro',
    ])
    await expect(results(page, gl.results).locator('input:checked')).toHaveCount(0)
    await expect(page.getByText(gl.incomplete, { exact: true })).toHaveCount(0)

    // The NGBE identifier keeps its leading zeros all the way to the resolution request.
    await refined.nth(1).check()
    await expect(resolutionStatus(page)).toHaveText('Preparouse o punto do lugar escollido. Aínda non se consultou o tempo.')
    await expect(page.locator('[data-resolution-review] dt, [data-resolution-review] dd')).toHaveText([
      'Nome', 'O Castro', 'Concello', 'Boiro', 'Latitude', '42.6489', 'Lonxitude', '-8.8857',
    ])
    await expect(field(page, gl.latitude)).toHaveValue('42.6489')
    await expect(field(page, gl.longitude)).toHaveValue('-8.8857')
    await expect(refined.nth(1)).toBeFocused()

    expect(payloadsTo(requests, searchPath)).toEqual(searchesOf('ambiguous', 'refined'))
    expect(payloadsTo(requests, resolutionPath)).toEqual([{ source: 'ngbe', id: '0004511' }])
    expect(payloadsTo(requests, evaluationPath)).toEqual([])
    expectPrivateAndClean(requests, location, /castro/i)
  })

  test('Q5 es: an unavailable result invents no point and a failed source is retried before the chosen point is prepared', async ({ page, location }) => {
    const requests = observeRequests(page)
    scriptSearches(location, 'essential')
    expect(nameChoices('essential')).toEqual([chosenPopulation, chosenFeature])
    const failing = location.hold()
    location.answerResolution(chosenPopulation, resolutionRefusal('result_unavailable'))
    location.answerResolution(chosenFeature, resolutionRefusal('source_unavailable'), failing)
    location.answerResolution(chosenFeature, nameResolution(chosenFeature))
    await page.goto(es.path)
    await confirmPointA(page, location, es)
    const confirmedWeather = await weather(page, es)

    await field(page, es.name).fill('Pindo')
    await page.getByRole('button', { name: es.search, exact: true }).click()
    await expect(searchStatus(page)).toHaveText('Se han encontrado 2 lugares.')

    const populationChoice = results(page, es.results).getByRole('radio', { name: 'O Pindo — Población (CartoCiudad), municipio de Carnota', exact: true })
    await populationChoice.check()
    await expect(resolutionStatus(page)).toHaveText('El resultado elegido ya no está disponible en la fuente. Elige otro resultado o escribe las coordenadas.')
    await expect(page.locator('[data-resolution-retry]')).toHaveCount(0)
    await expect(page.locator('[data-resolution-review]')).toHaveCount(0)
    await expect(field(page, es.latitude)).toHaveValue('42.8806')
    await expect(field(page, es.longitude)).toHaveValue('-8.5457')
    await expect(populationChoice).toBeFocused()
    expect(await weather(page, es)).toEqual(confirmedWeather)

    await results(page, es.results).getByRole('radio', { name: 'Monte Pindo — Orografía o área geográfica, NGBE 4.1.2', exact: true }).check()
    await failing.requested
    await expect(resolutionStatus(page)).toHaveText('Obteniendo el punto del lugar elegido.')
    failing.release()
    await failing.settled
    await expect(resolutionStatus(page)).toHaveText('No ha sido posible consultar la fuente del lugar elegido. Inténtalo de nuevo o escribe las coordenadas.')
    await expect(field(page, es.latitude)).toHaveValue('42.8806')
    await expect(field(page, es.longitude)).toHaveValue('-8.5457')
    expect(await weather(page, es)).toEqual(confirmedWeather)

    const retry = page.getByRole('button', { name: es.retryPoint, exact: true })
    await retry.click()
    await expect(resolutionStatus(page)).toHaveText('Se ha preparado el punto del lugar elegido. Todavía no se ha consultado el tiempo.')
    await expect(page.locator('[data-resolution-review] dt, [data-resolution-review] dd')).toHaveText([
      'Nombre', 'Monte Pindo', 'Municipio', 'Carnota', 'Latitud', '42.8891', 'Longitud', '-9.1244',
    ])
    await expect(field(page, es.latitude)).toHaveValue('42.8891')
    await expect(field(page, es.longitude)).toHaveValue('-9.1244')
    await expect(retry).toBeFocused()
    expect(await weather(page, es)).toEqual(confirmedWeather)
    await expect(page).toHaveURL(new RegExp(`${es.path}${pointAFragment}$`))

    expect(payloadsTo(requests, searchPath)).toEqual(searchesOf('essential'))
    expect(payloadsTo(requests, resolutionPath)).toEqual([chosenPopulation, chosenFeature, chosenFeature])
    expect(payloadsTo(requests, evaluationPath)).toEqual([coordinateRequest(pointA)])
    expectPrivateAndClean(requests, location, /pindo/i)
  })
})

test.describe('375 px', () => {
  test.use({ viewport: { width: 375, height: 812 }, hasTouch: true })

  test('Q3 es: complete and incomplete empty searches are told apart while refinement and coordinates stay available', async ({ page, location }) => {
    const requests = observeRequests(page)
    scriptSearches(location, 'empty', 'emptyIncomplete')
    await page.goto(es.path)

    const name = field(page, es.name)
    await name.fill('Xurés Vello')
    await name.press('Enter')
    await expect(searchStatus(page)).toHaveText(es.empty)
    await expect(page.getByText(es.incomplete, { exact: true })).toHaveCount(0)
    await expect(results(page, es.results)).toHaveCount(0)
    await expect(page.locator('[data-search-retry]')).toHaveCount(0)
    await expect(name).toBeFocused()

    await name.fill('Penedo Alto')
    await expect(searchStatus(page)).toBeEmpty()
    await name.press('Enter')
    await expect(searchStatus(page)).toHaveText(es.empty)
    await expect(page.getByText(es.incomplete, { exact: true })).toBeVisible()
    await expect(results(page, es.results)).toHaveCount(0)
    await expect(page.locator('[data-search-retry]')).toHaveCount(0)
    await expect(name).toBeEditable()
    await expect(name).toBeFocused()

    await confirmPointA(page, location, es)
    await expect(page).toHaveURL(new RegExp(`${es.path}${pointAFragment}$`))
    await expect(name).toHaveValue('Penedo Alto')

    expect(payloadsTo(requests, searchPath)).toEqual(searchesOf('empty', 'emptyIncomplete'))
    expect(payloadsTo(requests, resolutionPath)).toEqual([])
    expect(payloadsTo(requests, evaluationPath)).toEqual([coordinateRequest(pointA)])
    expectPrivateAndClean(requests, location, /xur|penedo/i)
  })

  test('Q4 gl: busy and unavailable searches recover only on explicit retries while the confirmed weather survives', async ({ page, location }) => {
    const requests = observeRequests(page)
    const { request, answer } = nameSearch('essential')
    const retried = location.hold()
    location.answerSearch(request, searchRefusal('busy'))
    location.answerSearch(request, searchRefusal('source_unavailable'), retried)
    location.answerSearch(request, answer)
    await page.goto(gl.path)
    await confirmPointA(page, location, gl)
    const longer = coordinateRequest(pointA, 4)
    location.answerEvaluation(longer, coordinateAnswer(longer, essentialEvaluation(4)))
    await page.getByLabel(gl.duration, { exact: true }).selectOption('4')
    await expect(page.getByRole('heading', { name: 'Tramos do día 4 h', exact: true })).toBeVisible()
    await page.getByRole('group', { name: 'Día', exact: true }).locator('[data-day-date="2026-10-22"]').press('Enter')
    await expect(page.locator('[data-day-status]')).toHaveText('xoves, 22/10/2026: 1 tramo.')
    await expect(page).toHaveURL(new RegExp(`${gl.path}#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22$`))
    const confirmedWeather = await weather(page, gl)
    expect(confirmedWeather.context).toContain('Consulta feita o mércores, 21/10/2026, 09:00 (UTC+02:00).')

    const name = field(page, gl.name)
    await name.fill('Pindo')
    await name.press('Enter')
    await expect(searchStatus(page)).toHaveText('O servizo de busca está ocupado neste momento. Téntao de novo nuns segundos ou escribe as coordenadas.')
    expect(await weather(page, gl)).toEqual(confirmedWeather)

    const retry = page.getByRole('button', { name: gl.retry, exact: true })
    await retry.click()
    await retried.requested
    await expect(searchStatus(page)).toHaveText('Buscando lugares.')
    await expect(retry).toHaveAttribute('aria-disabled', 'true')
    retried.release()
    await retried.settled
    await expect(searchStatus(page)).toHaveText('Non foi posible consultar as fontes de nomes. Téntao de novo ou escribe as coordenadas.')
    await expect(retry).toBeFocused()
    await expect(retry).not.toHaveAttribute('aria-disabled')
    expect(await weather(page, gl)).toEqual(confirmedWeather)

    // Typing, even back to the same text, withdraws the failure and its retry without requesting anything.
    await name.pressSequentially('o')
    await name.press('Backspace')
    await expect(name).toHaveValue('Pindo')
    await expect(searchStatus(page)).toBeEmpty()
    await expect(page.locator('[data-search-retry]')).toHaveCount(0)
    expect(payloadsTo(requests, searchPath)).toEqual([request, request])

    await name.press('Enter')
    await expect(searchStatus(page)).toHaveText('Atopáronse 2 lugares.')
    await expect(results(page, gl.results).locator('input:checked')).toHaveCount(0)
    await expect(name).toBeFocused()
    expect(await weather(page, gl)).toEqual(confirmedWeather)

    expect(payloadsTo(requests, searchPath)).toEqual([request, request, request])
    expect(payloadsTo(requests, resolutionPath)).toEqual([])
    expect(payloadsTo(requests, evaluationPath)).toEqual([coordinateRequest(pointA), longer])
    expectPrivateAndClean(requests, location, /pindo/i)
  })
})
