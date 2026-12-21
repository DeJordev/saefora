/**
 * N1–N5: shared links and browser navigation of the location pages (AC 6, 9,
 * 11, 12). Links open fresh consultations, sharing copies only the confirmed
 * selection and its displayed day, confirmation pushes one entry while day,
 * duration and repairs replace it, Back/Forward request current answers and a
 * plain entry revives nothing. The clipboard is a test-controlled browser
 * effect; route pages are only inspected as link targets and static HTML, so
 * no route answer is scripted. Expected text, fragments and payloads are
 * literal, never computed with the application's codecs or formatters.
 */
import { expect, type Page, type Request } from '@playwright/test'

import { noHorizonEvaluation } from '../support/location-answers'
import { coordinateAnswer, coordinateRequest, essentialEvaluation, pointA, pointB, pointBEvaluation } from '../support/location-coordinate-answers'
import { evaluationPath, test, type Hold, type LocationFixture } from '../support/location-fixtures'

const linkA = '#lat=42.8806&lon=-8.5457'
const rows = (page: Page) => page.locator('section[aria-labelledby="candidates-heading"] [data-candidate-master-detail] ol > li > button')
const status = (page: Page) => page.locator('[data-consultation-status]')
const linkStatus = (page: Page) => page.locator('[data-link-status]')
const historyLength = (page: Page) => page.evaluate(() => history.length)
const answerA = (location: LocationFixture, hours: 2 | 4 | 6) => {
  const request = coordinateRequest(pointA, hours)
  location.answerEvaluation(request, coordinateAnswer(request, essentialEvaluation(hours)))
}

/** Evaluation requests the page makes, in order, kept as request objects. */
function observeEvaluations(page: Page): Request[] {
  const requests: Request[] = []
  page.on('request', (request) => {
    if (new URL(request.url()).pathname === evaluationPath) requests.push(request)
  })
  return requests
}

const payloads = (requests: Request[]) => requests.map((request) => request.postDataJSON())

/** Replaces the clipboard with one that records each write and rejects while `deny` is set. */
async function controlClipboard(page: Page): Promise<{ written: () => Promise<string[]>, deny: () => Promise<void> }> {
  await page.addInitScript(() => {
    const state = { written: [] as string[], deny: false }
    Object.defineProperty(window, 'clipboardControl', { value: state })
    Object.defineProperty(navigator, 'clipboard', {
      value: {
        writeText: async (text: string) => {
          if (state.deny) throw new DOMException('Write permission denied.', 'NotAllowedError')
          state.written.push(text)
        },
      },
    })
  })
  type Control = { clipboardControl: { written: string[], deny: boolean } }
  return {
    written: () => page.evaluate(() => [...(window as unknown as Control).clipboardControl.written]),
    deny: () => page.evaluate(() => { (window as unknown as Control).clipboardControl.deny = true }),
  }
}

const spanishField = (page: Page, label: 'Latitud' | 'Longitud') => page.getByLabel(label, { exact: true })

async function confirmSpanish(page: Page, latitude: string, longitude: string): Promise<void> {
  await spanishField(page, 'Latitud').fill(latitude)
  await spanishField(page, 'Longitud').fill(longitude)
  await page.getByRole('button', { name: 'Consultar el punto', exact: true }).click()
}

/** Point A restored with its replaced four-hour duration and chosen second day, from a fresh answer. */
async function expectRestoredA(page: Page): Promise<void> {
  await expect(page).toHaveURL(/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22$/)
  await expect(status(page)).toHaveText('Valoración cargada: 5 ventanas candidatas en total.')
  await expect(page.getByRole('group', { name: 'Día', exact: true }).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', '2026-10-22')
  await expect(rows(page)).toHaveText(['10:00–14:00 Favorable'])
  await expect(page.locator('h4.candidate-day-heading')).toHaveText('jueves, 22/10/2026 (UTC+02:00)')
  await expect(spanishField(page, 'Latitud')).toHaveValue('42.8806')
  await expect(spanishField(page, 'Longitud')).toHaveValue('-8.5457')
}

/** The plain entry: no drafts, point, status or windows. */
async function expectPlainEntry(page: Page): Promise<void> {
  await expect(page).toHaveURL(/\/es\/localizaciones\/$/)
  await expect(spanishField(page, 'Latitud')).toHaveValue('')
  await expect(spanishField(page, 'Longitud')).toHaveValue('')
  await expect(status(page)).toHaveText('')
  await expect(page.locator('[data-confirmed-point]')).toHaveCount(0)
  await expect(rows(page)).toHaveCount(0)
}

/**
 * Back to A asks again; Back to the plain entry resets; Forward to A while its
 * answer is held, then Back, cancels it so its later settlement revives nothing;
 * Forward once more restores A from a fresh answer.
 */
async function traverseHistory(page: Page, location: LocationFixture, requests: Request[], pending: Hold): Promise<void> {
  await page.goBack()
  await expectRestoredA(page)
  await page.goBack()
  await expectPlainEntry(page)
  await page.goForward()
  await pending.requested
  await expect(status(page)).toHaveText('Consultando la valoración meteorológica del punto.')
  await page.goBack()
  location.expectFailures({ abortedRequests: [requests[4]!] })
  pending.release()
  await pending.settled
  await expectPlainEntry(page)
  await page.goForward()
  await expectRestoredA(page)
}

/**
 * Every scenario keeps strict request/error accounting; each of the `documents`
 * it opened loaded its map once, and nothing within a document reloaded it.
 */
async function expectClean(page: Page, location: LocationFixture, documents = 1): Promise<void> {
  await expect(page.locator('[data-map-canvas] canvas')).toHaveCount(1)
  expect(location.cartography.styleRequests).toEqual(Array(documents).fill(location.cartography.styleURL))
  location.expectClean()
}

test.describe('desktop', () => {
  test.use({ viewport: { width: 1280, height: 800 }, hasTouch: false })

  test('N1 gl: a direct link opens its day and sharing copies the displayed day, with a manual copy when the clipboard is denied', async ({ page, location }) => {
    const requests = observeEvaluations(page)
    const clipboard = await controlClipboard(page)
    answerA(location, 4)
    const share = page.getByRole('button', { name: 'Copiar ligazón', exact: true })
    const shareStatus = page.locator('[data-share-status]')

    await page.goto(`/localizacions/${linkA}&durationHours=4&date=2026-10-22`)
    const entries = await historyLength(page)
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    await expect(page.getByLabel('Duración das xanelas', { exact: true })).toHaveValue('4')
    await expect(page.getByRole('group', { name: 'Día', exact: true }).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', '2026-10-22')
    await expect(rows(page)).toHaveText(['10:00–14:00 Favorable'])
    await expect(page.locator('h4.candidate-day-heading')).toHaveText('xoves, 22/10/2026 (UTC+02:00)')
    await expect(linkStatus(page)).toHaveText('')
    await expect(page).toHaveURL(/\/localizacions\/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22$/)
    const origin = new URL(page.url()).origin

    await share.click()
    await expect(shareStatus).toHaveText('Ligazón copiada.')
    expect(await clipboard.written()).toEqual([`${origin}/localizacions/${linkA}&durationHours=4&date=2026-10-22`])
    await expect(share).toBeFocused()

    await page.getByRole('group', { name: 'Día', exact: true }).locator('[data-day-date="2026-10-21"]').press('Enter')
    await expect(shareStatus).toHaveText('')
    await clipboard.deny()
    await share.click()
    await expect(shareStatus).toHaveText('Non foi posible copiar a ligazón. Podes copiala manualmente no campo seguinte.')
    const manual = page.getByLabel('Ligazón para copiar manualmente', { exact: true })
    await expect(manual).toHaveValue(`${origin}/localizacions/${linkA}&durationHours=4&date=2026-10-21`)
    await expect(manual).toHaveAttribute('readonly', '')
    await expect(share).toBeFocused()
    expect(await clipboard.written()).toHaveLength(1)
    await expect(page).toHaveURL(/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-21$/)
    expect(await historyLength(page)).toBe(entries)
    expect(payloads(requests)).toEqual([coordinateRequest(pointA, 4)])
    await expectClean(page, location)
  })

  test('N4 es: an unavailable linked day falls back to the first day and a response without candidates invents no date', async ({ page, location }) => {
    const requests = observeEvaluations(page)
    answerA(location, 6)
    location.answerEvaluation(coordinateRequest(pointA), coordinateAnswer(coordinateRequest(pointA), noHorizonEvaluation()))
    const unavailable = 'El día del enlace no tiene ventanas candidatas en esta consulta y se ha quitado del enlace.'

    await page.goto(`/es/localizaciones/${linkA}&durationHours=6&date=2026-10-22`)
    const entries = await historyLength(page)
    await expect(status(page)).toHaveText('Valoración cargada: 4 ventanas candidatas en total.')
    await expect(linkStatus(page)).toHaveText(unavailable)
    await expect(page.getByRole('group', { name: 'Día', exact: true }).getByRole('button')).toHaveText(['miércoles, 21/10/2026'])
    await expect(rows(page)).toHaveCount(4)
    await expect(rows(page).first()).toHaveText('10:00–16:00 Favorable')
    await expect(page.locator('h4.candidate-day-heading')).toHaveText('miércoles, 21/10/2026 (UTC+02:00)')
    await expect(page).toHaveURL(/\/es\/localizaciones\/#lat=42.8806&lon=-8.5457&durationHours=6$/)
    expect(await historyLength(page)).toBe(entries)

    await page.goto(`/es/localizaciones/${linkA}&durationHours=2&date=2026-10-22`)
    await expect(status(page)).toHaveText('La predicción solo cubre horas que ya han pasado. No quedan tramos por valorar.')
    await expect(linkStatus(page)).toHaveText(unavailable)
    await expect(page.getByRole('group', { name: 'Día', exact: true })).toHaveCount(0)
    await expect(rows(page)).toHaveCount(0)
    await expect(page).toHaveURL(/\/es\/localizaciones\/#lat=42.8806&lon=-8.5457&durationHours=2$/)
    expect(await historyLength(page)).toBe(entries + 1)
    expect(payloads(requests)).toEqual([coordinateRequest(pointA, 6), coordinateRequest(pointA, 2)])
    await expectClean(page, location)
  })

  test('N5 es: section links keep the locale and no selection, beside canonical, hreflang and a home that links to the route catalogue', async ({ page, location }) => {
    answerA(location, 2)
    const sections = page.getByRole('navigation', { name: 'Secciones', exact: true })

    await page.goto(`/es/localizaciones/${linkA}&durationHours=2`)
    await expect(status(page)).toHaveText('Valoración cargada: 5 ventanas candidatas en total.')
    await expect(sections.getByRole('link')).toHaveText(['Rutas', 'Localizaciones', 'Observaciones'])
    await expect(sections.getByRole('link', { name: 'Rutas', exact: true })).toHaveAttribute('href', '/es/rutas/')
    const locations = sections.getByRole('link', { name: 'Localizaciones', exact: true })
    await expect(locations).toHaveAttribute('href', '/es/localizaciones/')
    await expect(locations).toHaveAttribute('aria-current', 'page')
    await expect(page.getByRole('navigation', { name: 'Sobre el servicio', exact: true }).getByRole('link', { name: 'Metodología', exact: true })).toHaveAttribute('href', '/es/metodologia/')
    await expect(page.locator('link[rel="canonical"]')).toHaveAttribute('href', 'https://saefora.com/es/localizaciones/')
    await expect(page.locator('link[rel="alternate"][hreflang="gl"]')).toHaveAttribute('href', 'https://saefora.com/localizacions/')
    await expect(page.locator('[data-location-map] [role="status"]')).toHaveText('Mapa cargado.')

    await locations.click()
    await expect(page).toHaveURL(/\/es\/localizaciones\/$/)
    await expect(page.getByLabel('Latitud', { exact: true })).toHaveValue('')
    await expect(rows(page)).toHaveCount(0)
    await expect(status(page)).toHaveText('')
    await expect(page.locator('[data-location-map] [role="status"]')).toHaveText('Mapa cargado.')

    await page.goto('/localizacions/')
    const sectionsGl = page.getByRole('navigation', { name: 'Seccións', exact: true })
    await expect(sectionsGl.getByRole('link', { name: 'Rutas', exact: true })).toHaveAttribute('href', '/rutas/')
    await expect(sectionsGl.getByRole('link', { name: 'Localizacións', exact: true })).toHaveAttribute('href', '/localizacions/')
    await expect(page.getByRole('navigation', { name: 'Sobre o servizo', exact: true }).getByRole('link', { name: 'Metodoloxía', exact: true })).toHaveAttribute('href', '/metodoloxia/')
    await expect(page.locator('link[rel="canonical"]')).toHaveAttribute('href', 'https://saefora.com/localizacions/')
    await expect(page.locator('link[rel="alternate"][hreflang="es"]')).toHaveAttribute('href', 'https://saefora.com/es/localizaciones/')

    for (const [path, catalogue] of [['/', '/rutas/'], ['/es/', '/es/rutas/']] as const) {
      const home = await page.request.get(path)
      expect(home.status()).toBe(200)
      const html = await home.text()
      expect(html).toContain(`<link rel="canonical" href="https://saefora.com${path}">`)
      expect(html).toMatch(new RegExp(`<a href="${catalogue}"`))
    }
    // Linked Spanish page, its reload without selection and Galician page each loaded a map.
    await expectClean(page, location, 3)
  })
})

test.describe('375 px', () => {
  test.use({ viewport: { width: 375, height: 812 }, hasTouch: true })

  test('N2 es: confirmation pushes, day and duration replace, Back and Forward ask again and a plain entry revives nothing', async ({ page, location }) => {
    const requests = observeEvaluations(page)
    const pending = location.hold()
    answerA(location, 2)
    answerA(location, 4)
    location.answerEvaluation(coordinateRequest(pointB, 4), coordinateAnswer(coordinateRequest(pointB, 4), pointBEvaluation(4)))
    answerA(location, 4)
    location.answerEvaluation(coordinateRequest(pointA, 4), coordinateAnswer(coordinateRequest(pointA, 4), essentialEvaluation(4)), pending)
    answerA(location, 4)

    await page.goto('/es/localizaciones/')
    const entries = await historyLength(page)
    await confirmSpanish(page, '42,8806', '-8.5457')
    await expect(status(page)).toHaveText('Valoración cargada: 5 ventanas candidatas en total.')
    await page.getByRole('group', { name: 'Día', exact: true }).locator('[data-day-date="2026-10-22"]').press('Enter')
    await page.getByLabel('Duración de las ventanas', { exact: true }).selectOption('4')
    await expect(status(page)).toHaveText(/^Valoración cargada/)
    await expect(page).toHaveURL(/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22$/)
    expect(await historyLength(page)).toBe(entries + 1)
    await confirmSpanish(page, '43,0121', '-7.5558')
    await expect(status(page)).toHaveText(/^Valoración cargada/)
    await expect(page.locator('[data-confirmed-point]')).toHaveText('Punto consultado: latitud 43,0121, longitud -7,5558')
    await expect(page).toHaveURL(/#lat=43.0121&lon=-7.5558&durationHours=4$/)
    expect(await historyLength(page)).toBe(entries + 2)

    await traverseHistory(page, location, requests, pending)
    expect(await historyLength(page)).toBe(entries + 2)
    const fourHours = coordinateRequest(pointA, 4)
    expect(payloads(requests)).toEqual([coordinateRequest(pointA), fourHours, coordinateRequest(pointB, 4), fourHours, fourHours, fourHours])
    await expectClean(page, location)
  })

  test('N3 gl: invalid or missing coordinates request nothing; an invalid duration and date are explained and repaired without a new entry', async ({ page, location }) => {
    const requests = observeEvaluations(page)
    answerA(location, 2)
    const [latitude, longitude] = [page.getByLabel('Latitude', { exact: true }), page.getByLabel('Lonxitude', { exact: true })]
    const confirm = page.getByRole('button', { name: 'Consultar o punto', exact: true })

    await page.goto('/localizacions/#lat=95&lon=-8.5457&date=2026-10-22&note=keep')
    const entries = await historyLength(page)
    await expect(linkStatus(page)).toHaveText('A ligazón tiña unhas coordenadas incompletas ou non válidas, así que non se consultou ningún punto e quitáronse da ligazón. A data da ligazón quitouse porque non ía cun punto válido.')
    await expect(page).toHaveURL(/\/localizacions\/#note=keep$/)
    await expect(latitude).toHaveValue('')
    await expect(status(page)).toHaveText('')

    await latitude.fill('42,8806')
    await confirm.click()
    await expect(status(page)).toHaveText('Revisa os campos marcados.')
    await expect(page.locator('#location-longitude-error')).toHaveText('Escribe a lonxitude.')
    await expect(longitude).toBeFocused()
    await longitude.fill('8°32′W')
    await confirm.click()
    await expect(page.locator('#location-longitude-error')).toHaveText('Escribe graos decimais cunha coma ou un punto, sen graos, minutos nin segundos.')
    await expect(longitude).toBeFocused()
    expect(requests).toEqual([])
    expect(await historyLength(page)).toBe(entries)

    await page.goto(`/localizacions/${linkA}&durationHours=5&date=2026-02-30`)
    await expect(linkStatus(page)).toHaveText('A duración da ligazón non era válida, así que se usan 2 horas. A data da ligazón non era válida e quitouse.')
    await expect(page).toHaveURL(/\/localizacions\/#lat=42.8806&lon=-8.5457&durationHours=2$/)
    await expect(status(page)).toHaveText('Valoración cargada: 5 xanelas candidatas en total.')
    await expect(page.getByLabel('Duración das xanelas', { exact: true })).toHaveValue('2')
    await expect(page.getByRole('group', { name: 'Día', exact: true }).getByRole('button', { pressed: true })).toHaveAttribute('data-day-date', '2026-10-21')
    await expect(page.locator('#location-longitude-error')).toHaveCount(0)
    expect(await historyLength(page)).toBe(entries + 1)
    expect(payloads(requests)).toEqual([coordinateRequest(pointA)])
    await expectClean(page, location)
  })
})
