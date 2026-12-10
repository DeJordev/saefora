/**
 * Q6–Q9, ownership of name requests: typing revokes a held search, whose late
 * answer never replaces the newer one (Q6); a newer choice replaces a pending
 * resolution (Q7); a manual coordinate edit (Q8) or a search edit (Q9)
 * withdraws a pending resolution and the named association, whose late answer
 * never overwrites the fields or revives the association. Every held answer
 * is a success, the most damaging stale answer. The page cancels each
 * superseded request, so the browser may never deliver its answer: each is
 * expected aborted by identity, and the owner-level late-settlement
 * regressions stay in the composable and component tests. Expected text,
 * labels and coordinates are literal.
 */
import { expect, type Page, type Request } from '@playwright/test'

import { coordinateAnswer, coordinateRequest, essentialEvaluation, pointA, pointB, pointBEvaluation } from '../support/location-coordinate-answers'
import { nameChoices, nameResolution, nameSearch } from '../support/location-name-answers'
import { evaluationPath, resolutionPath, searchPath, test, type LocationFixture } from '../support/location-fixtures'

// The essential search's population and feature, as the scenario data defines them.
const chosenPopulation = { source: 'cartociudad_population', id: '15019000401' } as const
const chosenFeature = { source: 'ngbe', id: '2641210' } as const

function observeRequests(page: Page): Request[] {
  const requests: Request[] = []
  page.on('request', (request) => requests.push(request))
  return requests
}

const to = (requests: readonly Request[], path: string) => requests.filter((request) => new URL(request.url()).pathname === path)
const payloadsTo = (requests: readonly Request[], path: string) => to(requests, path).map((request) => request.postDataJSON() as unknown)

const searchStatus = (page: Page) => page.locator('[data-search-status]')
const resolutionStatus = (page: Page) => page.locator('[data-resolution-status]')
const review = (page: Page) => page.locator('[data-resolution-review] dt, [data-resolution-review] dd')
const field = (page: Page, label: string) => page.getByLabel(label, { exact: true })
const results = (page: Page, name: string) => page.getByRole('group', { name, exact: true })

/** No URL carries a submitted name, the map loads once on opening and nothing failed beyond the declared cancellations. */
function expectPrivateAndClean(requests: readonly Request[], location: LocationFixture, names: RegExp): void {
  expect(requests.filter((request) => names.test(decodeURIComponent(request.url())))).toEqual([])
  expect(location.cartography.styleRequests).toEqual([location.cartography.styleURL])
  expect(location.cartography.foreign).toEqual([])
  location.expectClean()
}

test.describe('desktop', () => {
  test.use({ viewport: { width: 1280, height: 800 }, hasTouch: false })

  test('Q6 gl: typing revokes held search A and its late answer never replaces search B', async ({ page, location }) => {
    const requests = observeRequests(page)
    const [holdA, holdB] = [location.hold(), location.hold()]
    location.answerSearch(nameSearch('essential').request, nameSearch('essential').answer, holdA)
    location.answerSearch(nameSearch('replacement').request, nameSearch('replacement').answer, holdB)
    await page.goto('/localizacions/')

    const name = field(page, 'Nome do lugar')
    const search = page.getByRole('button', { name: 'Buscar', exact: true })
    await name.fill('Pindo')
    await search.click()
    await holdA.requested
    await expect(searchStatus(page)).toHaveText('Buscando lugares.')

    // Typing alone revokes A: its loading status goes and nothing new is requested.
    await name.fill('Courel')
    await expect(searchStatus(page)).toBeEmpty()
    location.expectFailures({ abortedRequests: [to(requests, searchPath)[0]!] })
    await search.click()
    await holdB.requested
    await expect(searchStatus(page)).toHaveText('Buscando lugares.')

    holdA.release()
    await holdA.settled
    await expect(searchStatus(page)).toHaveText('Buscando lugares.')
    await expect(results(page, 'Resultados da busca')).toHaveCount(0)
    holdB.release()
    await holdB.settled
    await expect(searchStatus(page)).toHaveText('Atopáronse 2 lugares.')
    await expect(results(page, 'Resultados da busca').locator('label')).toHaveText([
      'Serra do Courel — Orografía ou área xeográfica, NGBE 4.1.1, concello de Folgoso do Courel',
      'Seoane do Courel — Poboación (CartoCiudad), concello de Folgoso do Courel',
    ])
    await expect(results(page, 'Resultados da busca').locator('input:checked')).toHaveCount(0)
    await expect(results(page, 'Resultados da busca').getByText(/Pindo/)).toHaveCount(0)
    await expect(search).toBeFocused()

    expect(payloadsTo(requests, searchPath)).toEqual([{ text: 'Pindo' }, { text: 'Courel' }])
    expect(payloadsTo(requests, resolutionPath)).toEqual([])
    expect(payloadsTo(requests, evaluationPath)).toEqual([])
    expectPrivateAndClean(requests, location, /pindo|courel/i)
  })

  test('Q9 es: editing the search withdraws the pending resolution and named association while fields and weather stay', async ({ page, location }) => {
    const requests = observeRequests(page)
    const held = location.hold()
    const confirmA = coordinateRequest(pointA)
    location.answerEvaluation(confirmA, coordinateAnswer(confirmA, essentialEvaluation(2)))
    location.answerSearch(nameSearch('essential').request, nameSearch('essential').answer)
    location.answerResolution(chosenFeature, nameResolution(chosenFeature))
    location.answerResolution(chosenPopulation, nameResolution(chosenPopulation), held)
    await page.goto('/es/localizaciones/')

    await field(page, 'Latitud').fill('42.8806')
    await field(page, 'Longitud').fill('-8.5457')
    await page.getByRole('button', { name: 'Consultar el punto', exact: true }).click()
    await expect(page.locator('[data-consultation-status]')).toHaveText('Valoración cargada: 5 ventanas candidatas en total.')
    const confirmedWeather = async () => ({
      point: await page.locator('[data-confirmed-point]').textContent(),
      context: await page.locator('[data-consultation-context]').textContent(),
      rows: await page.locator('section[aria-labelledby="candidates-heading"] [data-candidate-master-detail] ol > li > button').allTextContents(),
      url: page.url(),
    })
    const weatherA = await confirmedWeather()
    expect(weatherA.point).toBe('Punto consultado: latitud 42.8806, longitud -8.5457')

    const name = field(page, 'Nombre del lugar')
    await name.fill('Pindo')
    await page.getByRole('button', { name: 'Buscar', exact: true }).click()
    await expect(searchStatus(page)).toHaveText('Se han encontrado 2 lugares.')
    const radio = (label: string) => results(page, 'Resultados de la búsqueda').getByRole('radio', { name: label, exact: true })
    await radio('Monte Pindo — Orografía o área geográfica, NGBE 4.1.2').check()
    await expect(review(page)).toHaveText(['Nombre', 'Monte Pindo', 'Municipio', 'Carnota', 'Latitud', '42.8891', 'Longitud', '-9.1244'])
    await radio('O Pindo — Población (CartoCiudad), municipio de Carnota').check()
    await held.requested
    await expect(resolutionStatus(page)).toHaveText('Obteniendo el punto del lugar elegido.')

    await name.fill('Pindo Carnota')
    location.expectFailures({ abortedRequests: [to(requests, resolutionPath)[1]!] })
    const withdrawn = async () => {
      await expect(searchStatus(page)).toBeEmpty()
      await expect(results(page, 'Resultados de la búsqueda')).toHaveCount(0)
      await expect(resolutionStatus(page)).toBeEmpty()
      await expect(review(page)).toHaveCount(0)
      await expect(field(page, 'Latitud')).toHaveValue('42.8891')
      await expect(field(page, 'Longitud')).toHaveValue('-9.1244')
      await expect(name).toBeFocused()
      expect(await confirmedWeather()).toEqual(weatherA)
    }
    await withdrawn()

    // The population's late point would be 42.8231/-9.0903; it neither writes the fields nor revives the review.
    held.release()
    await held.settled
    await withdrawn()
    await expect(page).toHaveURL(/\/es\/localizaciones\/#lat=42\.8806&lon=-8\.5457&durationHours=2$/)

    expect(payloadsTo(requests, searchPath)).toEqual([{ text: 'Pindo' }])
    expect(payloadsTo(requests, resolutionPath)).toEqual([chosenFeature, chosenPopulation])
    expect(payloadsTo(requests, evaluationPath)).toEqual([confirmA])
    expectPrivateAndClean(requests, location, /pindo/i)
  })
})

test.describe('375 px', () => {
  test.use({ viewport: { width: 375, height: 812 }, hasTouch: true })

  test('Q7 es: choice B replaces pending resolution A and wins after A settles, without consulting', async ({ page, location }) => {
    const requests = observeRequests(page)
    expect(nameChoices('essential')).toEqual([chosenPopulation, chosenFeature])
    const [holdA, holdB] = [location.hold(), location.hold()]
    location.answerSearch(nameSearch('essential').request, nameSearch('essential').answer)
    location.answerResolution(chosenPopulation, nameResolution(chosenPopulation), holdA)
    location.answerResolution(chosenFeature, nameResolution(chosenFeature), holdB)
    await page.goto('/es/localizaciones/')

    const name = field(page, 'Nombre del lugar')
    await name.fill('Pindo')
    await name.press('Enter')
    await expect(searchStatus(page)).toHaveText('Se han encontrado 2 lugares.')
    const group = results(page, 'Resultados de la búsqueda')
    await group.getByRole('radio', { name: 'O Pindo — Población (CartoCiudad), municipio de Carnota', exact: true }).check()
    await holdA.requested
    await expect(resolutionStatus(page)).toHaveText('Obteniendo el punto del lugar elegido.')
    const choiceB = group.getByRole('radio', { name: 'Monte Pindo — Orografía o área geográfica, NGBE 4.1.2', exact: true })
    await choiceB.check()
    await holdB.requested
    location.expectFailures({ abortedRequests: [to(requests, resolutionPath)[0]!] })

    // A's representative point would be 42.8231/-9.0903; while B is pending nothing is prepared.
    holdA.release()
    await holdA.settled
    await expect(resolutionStatus(page)).toHaveText('Obteniendo el punto del lugar elegido.')
    await expect(review(page)).toHaveCount(0)
    await expect(field(page, 'Latitud')).toHaveValue('')
    await expect(field(page, 'Longitud')).toHaveValue('')

    holdB.release()
    await holdB.settled
    await expect(resolutionStatus(page)).toHaveText('Se ha preparado el punto del lugar elegido. Todavía no se ha consultado el tiempo.')
    await expect(review(page)).toHaveText(['Nombre', 'Monte Pindo', 'Municipio', 'Carnota', 'Latitud', '42.8891', 'Longitud', '-9.1244'])
    await expect(field(page, 'Latitud')).toHaveValue('42.8891')
    await expect(field(page, 'Longitud')).toHaveValue('-9.1244')
    await expect(choiceB).toBeFocused()
    await expect(page.locator('[data-consultation-status]')).toBeEmpty()
    await expect(page.locator('[data-confirmed-point]')).toHaveCount(0)
    await expect(page).toHaveURL(/\/es\/localizaciones\/$/)

    expect(payloadsTo(requests, searchPath)).toEqual([{ text: 'Pindo' }])
    expect(payloadsTo(requests, resolutionPath)).toEqual([chosenPopulation, chosenFeature])
    expect(payloadsTo(requests, evaluationPath)).toEqual([])
    expectPrivateAndClean(requests, location, /pindo/i)
  })

  test('Q8 gl: a manual coordinate edit withdraws the pending resolution and only the edited point is confirmed', async ({ page, location }) => {
    const requests = observeRequests(page)
    const held = location.hold()
    const confirmB = coordinateRequest(pointB)
    location.answerSearch(nameSearch('essential').request, nameSearch('essential').answer)
    location.answerResolution(chosenPopulation, nameResolution(chosenPopulation), held)
    location.answerEvaluation(confirmB, coordinateAnswer(confirmB, pointBEvaluation(2)))
    await page.goto('/localizacions/')

    const name = field(page, 'Nome do lugar')
    await name.fill('Pindo')
    await name.press('Enter')
    await expect(searchStatus(page)).toHaveText('Atopáronse 2 lugares.')
    await results(page, 'Resultados da busca').getByRole('radio', { name: 'O Pindo — Poboación (CartoCiudad), concello de Carnota', exact: true }).check()
    await held.requested
    await expect(resolutionStatus(page)).toHaveText('Obtendo o punto do lugar escollido.')

    // The first input event withdraws the resolution; the edited point stays the user's.
    const latitude = field(page, 'Latitude')
    await latitude.fill('43.0121')
    await expect(resolutionStatus(page)).toBeEmpty()
    location.expectFailures({ abortedRequests: [to(requests, resolutionPath)[0]!] })
    const longitude = field(page, 'Lonxitude')
    await longitude.fill('-7.5558')

    // The population's late point would be 42.8231/-9.0903.
    held.release()
    await held.settled
    await expect(resolutionStatus(page)).toBeEmpty()
    await expect(review(page)).toHaveCount(0)
    await expect(latitude).toHaveValue('43.0121')
    await expect(longitude).toHaveValue('-7.5558')
    await expect(longitude).toBeFocused()
    expect(payloadsTo(requests, evaluationPath)).toEqual([])

    await page.getByRole('button', { name: 'Consultar o punto', exact: true }).click()
    await expect(page.locator('[data-consultation-status]')).toHaveText('Valoración cargada: 2 xanelas candidatas en total.')
    await expect(page.locator('[data-confirmed-point]')).toHaveText('Punto consultado: latitude 43.0121, lonxitude -7.5558')
    await expect(review(page)).toHaveCount(0)
    await expect(page).toHaveURL(/\/localizacions\/#lat=43\.0121&lon=-7\.5558&durationHours=2$/)

    expect(payloadsTo(requests, searchPath)).toEqual([{ text: 'Pindo' }])
    expect(payloadsTo(requests, resolutionPath)).toEqual([chosenPopulation])
    expect(payloadsTo(requests, evaluationPath)).toEqual([confirmB])
    expectPrivateAndClean(requests, location, /pindo/i)
  })
})
