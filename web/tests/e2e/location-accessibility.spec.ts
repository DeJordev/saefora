/**
 * K1 and H1/H2: keyboard operation, automated accessibility checks and the
 * JavaScript-free page (AC 3, 9, 12, 13). K1 reaches and operates every
 * control of the consultation with the keyboard alone, asserting the focused
 * element and the live-region text after validation, loading, the result, a
 * failed update and its retry; Axe checks the entry, the validation error and
 * the loaded content with its disclosures open against the WCAG 2.2 AA tags
 * and must report no violation. H1/H2 disable JavaScript before the page
 * exists and prove the explanatory HTML, its navigation and methodology
 * without any consultation control or API request. These are automated
 * checks in emulated Chromium, not a manual screen-reader review. Expected
 * text is literal, never read from the locale resources.
 */
import AxeBuilder from '@axe-core/playwright'
import { expect, type Browser, type Locator, type Page, type TestInfo } from '@playwright/test'

import { temporaryFailureEvaluation } from '../support/location-answers'
import { coordinateAnswer, coordinateRequest, essentialEvaluation, pointA, refreshedAt, refreshedEvaluation } from '../support/location-coordinate-answers'
import { evaluationPath, test, type LocationFixture } from '../support/location-fixtures'

const viewports = [
  { name: 'desktop', size: { width: 1280, height: 800 }, hasTouch: false },
  { name: '375 px', size: { width: 375, height: 812 }, hasTouch: true },
] as const

// Reviewed locale text of the controls, announcements and static content the cases read.
const locales = [
  {
    code: 'gl',
    path: '/localizacions/',
    sections: 'Seccións',
    links: ['Rutas', 'Localizacións', 'Metodoloxía', 'Fontes e licenzas', 'Privacidade e condicións', 'Estado do servizo'],
    heading: 'Consultar o tempo nunha localización',
    noScript: 'A consulta dunha localización necesita JavaScript. Esta páxina explica igualmente como se valoran as condicións.',
    methodology: 'Como valoramos as condicións',
    precedence: 'A condición menos favorable determina a categoría da xanela.',
    latitude: 'Latitude',
    longitude: 'Lonxitude',
    duration: 'Duración das xanelas',
    day: 'Día',
    confirm: 'Consultar o punto',
    refresh: 'Actualizar',
    retry: 'Reintentar',
    invalid: 'Revisa os campos marcados.',
    latitudeEmpty: 'Escribe a latitude.',
    loading: 'Consultando a valoración meteorolóxica do punto.',
    updating: 'Actualizando a valoración meteorolóxica do punto.',
    failure: 'Non foi posible valorar a predición neste momento. Téntao de novo.',
    previous: 'Este é o resultado da consulta anterior, conservado durante a actualización ou tras un fallo temporal.',
    loaded: (count: number) => `Valoración cargada: ${count} xanelas candidatas en total.`,
    // Type-ahead of the second day's option, "xoves".
    secondDayKey: 'x',
    secondDayShown: 'xoves, 22/10/2026: 1 xanela candidata.',
    secondDayRow: /^xoves, 22\/10\/2026, 10:00 \(UTC\+02:00\) – 12:00 \(UTC\+02:00\): Favorable\./,
  },
  {
    code: 'es',
    path: '/es/localizaciones/',
    sections: 'Secciones',
    links: ['Rutas', 'Localizaciones', 'Metodología', 'Fuentes y licencias', 'Privacidad y condiciones', 'Estado del servicio'],
    heading: 'Consultar el tiempo en una localización',
    noScript: 'La consulta de una localización necesita JavaScript. Esta página explica igualmente cómo se valoran las condiciones.',
    methodology: 'Cómo valoramos las condiciones',
    precedence: 'La condición menos favorable determina la categoría de la ventana.',
    latitude: 'Latitud',
    longitude: 'Longitud',
    duration: 'Duración de las ventanas',
    day: 'Día',
    confirm: 'Consultar el punto',
    refresh: 'Actualizar',
    retry: 'Reintentar',
    invalid: 'Revisa los campos marcados.',
    latitudeEmpty: 'Escribe la latitud.',
    loading: 'Consultando la valoración meteorológica del punto.',
    updating: 'Actualizando la valoración meteorológica del punto.',
    failure: 'No ha sido posible valorar la predicción en este momento. Inténtalo de nuevo.',
    previous: 'Este es el resultado de la consulta anterior, conservado durante la actualización o tras un fallo temporal.',
    loaded: (count: number) => `Valoración cargada: ${count} ventanas candidatas en total.`,
    // Type-ahead of the second day's option, "jueves".
    secondDayKey: 'j',
    secondDayShown: 'jueves, 22/10/2026: 1 ventana candidata.',
    secondDayRow: /^jueves, 22\/10\/2026, 10:00 \(UTC\+02:00\) – 12:00 \(UTC\+02:00\): Favorable\./,
  },
] as const

type Copy = (typeof locales)[number]

const status = (page: Page) => page.locator('[data-consultation-status]')
const rows = (page: Page) => page.locator('section[aria-labelledby="candidates-heading"] > ol > li')
const field = (page: Page, label: string) => page.getByLabel(label, { exact: true })
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

/** Presses `key` until `target` has focus, failing after a bounded number of steps. */
async function moveFocusTo(page: Page, target: Locator, key: 'Tab' | 'Shift+Tab' = 'Tab'): Promise<void> {
  for (let step = 0; step < 15; step++) {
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

/** An empty confirmation is announced, marks the latitude and keeps the keyboard on it. */
async function submitEmpty(page: Page, copy: Copy): Promise<void> {
  const latitude = field(page, copy.latitude)
  await moveFocusTo(page, latitude)
  await page.keyboard.press('Enter')
  await expect(status(page)).toHaveText(copy.invalid)
  await expect(page.locator('#location-latitude-error')).toHaveText(copy.latitudeEmpty)
  await expect(latitude).toHaveAttribute('aria-invalid', 'true')
  await expect(latitude).toBeFocused()
}

/** Types the point, tabs past the duration and confirms; focus stays on the button while loading. */
async function confirmByKeyboard(page: Page, location: LocationFixture, copy: Copy): Promise<void> {
  const hold = location.hold()
  const request = coordinateRequest(pointA)
  location.answerEvaluation(request, coordinateAnswer(request, essentialEvaluation(2)), hold)
  await page.keyboard.type('42,8806')
  await page.keyboard.press('Tab')
  await expect(field(page, copy.longitude)).toBeFocused()
  await page.keyboard.type('-8.5457')
  await page.keyboard.press('Tab')
  await expect(field(page, copy.duration)).toBeFocused()
  await page.keyboard.press('Tab')
  const confirm = button(page, copy.confirm)
  await expect(confirm).toBeFocused()
  await page.keyboard.press('Enter')

  await hold.requested
  await expect(status(page)).toHaveText(copy.loading)
  await expect(confirm).toBeFocused()
  hold.release()
  await hold.settled
  await expect(status(page)).toHaveText(copy.loaded(5))
  await expect(confirm).toBeFocused()
  await expect(page).toHaveURL(new RegExp(`${copy.path}#lat=42.8806&lon=-8.5457&durationHours=2$`))
}

/** Chooses the second day by type-ahead and opens its window's conditions and the applied methodology. */
async function chooseDayAndOpenDetails(page: Page, copy: Copy): Promise<void> {
  const day = field(page, copy.day)
  await moveFocusTo(page, day)
  await page.keyboard.type(copy.secondDayKey)
  await expect(day).toHaveValue('2026-10-22')
  await expect(page.locator('[data-day-status]')).toHaveText(copy.secondDayShown)
  await expect(rows(page)).toHaveText([copy.secondDayRow])
  await expect(day).toBeFocused()

  const conditions = rows(page).locator('details')
  await moveFocusTo(page, conditions.locator('summary'))
  await page.keyboard.press('Enter')
  await expect(conditions).toHaveAttribute('open', '')
  await expect(conditions.locator('summary')).toBeFocused()

  const methodology = page.locator('[data-methodology] details')
  await moveFocusTo(page, methodology.locator('summary'), 'Shift+Tab')
  await page.keyboard.press('Enter')
  await expect(methodology).toHaveAttribute('open', '')
  await expect(methodology.locator('summary')).toBeFocused()
}

/** A failed update keeps the previous result and the focus; the retry replaces it from its own button. */
async function updateFailsThenRetries(page: Page, location: LocationFixture, copy: Copy): Promise<void> {
  const failing = location.hold()
  const request = coordinateRequest(pointA)
  location.answerEvaluation(request, coordinateAnswer(request, temporaryFailureEvaluation()), failing)
  location.answerEvaluation(request, coordinateAnswer(request, refreshedEvaluation(), refreshedAt))
  const update = button(page, copy.refresh)
  await moveFocusTo(page, update, 'Shift+Tab')
  await page.keyboard.press('Enter')
  await failing.requested
  await expect(status(page)).toHaveText(copy.updating)
  await expect(update).toBeFocused()
  failing.release()
  await failing.settled
  await expect(status(page)).toHaveText(copy.failure)
  await expect(page.locator('[data-previous-result]')).toHaveText(copy.previous)
  await expect(update).toBeFocused()

  const retry = button(page, copy.retry)
  await moveFocusTo(page, retry, 'Shift+Tab')
  await page.keyboard.press('Enter')
  await expect(status(page)).toHaveText(copy.loaded(4))
  await expect(page.locator('[data-previous-result]')).toHaveCount(0)
  await expect(retry).toBeFocused()
}

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size, hasTouch: viewport.hasTouch })

    for (const copy of locales) {
      test(`K1 ${copy.code}: ${copy.path} validates, consults, chooses a day, opens details and updates with the keyboard alone`, async ({ page, location }, testInfo) => {
        const payloads: unknown[] = []
        page.on('request', (sent) => {
          if (new URL(sent.url()).pathname === evaluationPath) payloads.push(sent.postDataJSON())
        })
        await page.goto(copy.path)
        await expect(page.locator('html')).toHaveAttribute('lang', copy.code)
        await expectNoAxeViolations(page, testInfo, 'entry')

        await submitEmpty(page, copy)
        await expectNoAxeViolations(page, testInfo, 'validation error')
        await confirmByKeyboard(page, location, copy)
        await chooseDayAndOpenDetails(page, copy)
        await expectNoAxeViolations(page, testInfo, 'loaded with open disclosures')
        await updateFailsThenRetries(page, location, copy)

        expect(payloads).toEqual([coordinateRequest(pointA), coordinateRequest(pointA), coordinateRequest(pointA)])
        await expect(page.locator('[data-map-canvas] canvas')).toHaveCount(0)
        expect(location.cartography.styleRequests).toEqual([])
        location.expectClean()
      })
    }
  })
}

/**
 * Opens the page in a JavaScript-disabled context owned by the test, which
 * proves the explanatory HTML, its section links and methodology without any
 * consultation control. The disabled scripts are the only failed requests;
 * nothing reaches the API or another origin.
 */
async function expectStaticPage(browser: Browser, testInfo: TestInfo, copy: Copy, viewport: (typeof viewports)[number]): Promise<void> {
  const baseURL = testInfo.project.use.baseURL!
  const context = await browser.newContext({ javaScriptEnabled: false, viewport: viewport.size, hasTouch: viewport.hasTouch, baseURL })
  const requested: string[] = []
  const failed: string[] = []
  context.on('request', (request) => requested.push(request.url()))
  context.on('requestfailed', (request) => failed.push(new URL(request.url()).pathname))
  try {
    const page = await context.newPage()
    await page.goto(copy.path)
    await expect(page.locator('html')).toHaveAttribute('lang', copy.code)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(copy.heading)
    // Chromium's script-disabled emulation still parses <noscript> content as raw,
    // unrendered text (observed here), so its served text is proved, not its rendering.
    expect(await page.locator('main > noscript').textContent()).toBe(copy.noScript)
    await expect(page.getByRole('navigation', { name: copy.sections, exact: true }).getByRole('link')).toHaveText([...copy.links])
    await expect(page.getByRole('heading', { level: 2, name: copy.methodology, exact: true })).toBeVisible()
    await expect(page.getByText(copy.precedence)).toBeVisible()
    await expect(page.locator('input, select, button, form')).toHaveCount(0)
    await expect(status(page)).toHaveCount(0)
  } finally {
    await context.close()
  }
  const origin = new URL(baseURL).origin
  expect(requested.filter((url) => new URL(url).origin !== origin || new URL(url).pathname.startsWith('/api/'))).toEqual([])
  expect(failed.filter((path) => !/^\/_nuxt\/[\w-]+\.js$/.test(path))).toEqual([])
}

// The page owns no location fixture here: each case creates its own JavaScript-disabled context.
test.describe('desktop', () => {
  test.describe('without JavaScript', () => {
    test('H1 gl: /localizacions/ explains the page, its sections and methodology and requests nothing', async ({ browser }, testInfo) => {
      await expectStaticPage(browser, testInfo, locales[0], viewports[0])
    })
  })
})

test.describe('375 px', () => {
  test.describe('without JavaScript', () => {
    test('H2 es: /es/localizaciones/ explains the page, its sections and methodology and requests nothing', async ({ browser }, testInfo) => {
      await expectStaticPage(browser, testInfo, locales[1], viewports[1])
    })
  })
})
