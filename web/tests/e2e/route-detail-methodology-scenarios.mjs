// Generated route detail scenarios for the methodology disclosure, run by the
// static proof's lifecycle (route-detail-static.mjs). Each ends with the
// disclosure open at 320 px so the runner's Axe analysis covers the expanded
// content at the narrowest reflow width.
import { methodologyRoutes } from './route-detail-evaluation-fixtures.mjs'
import {
  assertFocused, expectText, focusByTab, forecastContext, summary, WAIT_MS,
} from './route-detail-page.mjs'

const methodology = (page) => page.locator('article > details')
const isOpen = (page) => methodology(page).evaluate((details) => details.open)
const referenceInstant = (page) => methodology(page).locator('time').getAttribute('datetime')

async function expectOpen(page, expected) {
  if (await isOpen(page) !== expected) throw new Error(`methodology open is not ${expected}`)
}

async function assertVisibleFocus(locator) {
  await assertFocused(locator)
  const outline = await locator.evaluate((element) => getComputedStyle(element).outlineStyle)
  if (outline === 'none') throw new Error('focused methodology summary has no visible outline')
}

// Keyboard operation of the disclosure across a day change and a refresh that
// first fails and then succeeds, with no consultation of its own.
const methodologyLifecycle = (base, path, prefix, text) => async (page) => {
  const item = methodologyRoutes[text.locale]
  const html = await (await fetch(`${base}${path(prefix, item)}`)).text()
  if (!html.includes(text.summary) || !html.includes(text.documented) || html.includes(text.applied)) {
    throw new Error('generated page does not describe only the documented policy')
  }
  const consultations = []
  page.on('request', (request) => request.url().endsWith('/evaluation') && consultations.push(request.url()))
  await page.goto(`${base}${path(prefix, item)}`)
  const control = forecastContext(page).getByRole('button')
  await control.waitFor({ timeout: WAIT_MS })
  await expectOpen(page, false)
  // Closed content is not rendered, so its text is read from the DOM.
  const identity = await methodology(page).locator('p').first().evaluate((paragraph) => paragraph.textContent.trim())
  if (identity !== text.applied) throw new Error(`policy identity ${JSON.stringify(identity)}`)

  const toggle = methodology(page).locator('summary')
  await focusByTab(page, toggle)
  await assertVisibleFocus(toggle)
  await page.keyboard.press('Enter')
  await expectOpen(page, true)
  await assertFocused(toggle)
  const rows = await methodology(page).locator('tbody tr').evaluateAll((items) => items.map((row) => row.innerText.replace(/\s+/g, ' ').trim()))
  if (rows.join('|') !== text.rows.join('|')) throw new Error(`limit rows ${JSON.stringify(rows)}`)
  await expectText(methodology(page).locator('dd'), 'MeteoGalicia (MeteoSIX)')
  await expectText(methodology(page).locator('p'), text.uncertainty)
  if (await referenceInstant(page) !== '2026-10-05T00:00:00Z') throw new Error('methodology does not show the opening run')
  await page.keyboard.press('Space')
  await expectOpen(page, false)
  await page.keyboard.press('Space')
  await expectOpen(page, true)

  const nextDay = summary(page).getByRole('group', { name: text.day }).locator('[data-day-date="2026-10-06"]')
  await nextDay.press('Enter')
  await expectOpen(page, true)

  await control.focus()
  await page.keyboard.press('Enter')
  await expectText(forecastContext(page).getByRole('status'), text.failed)
  await expectOpen(page, true)
  if (await referenceInstant(page) !== '2026-10-05T00:00:00Z') throw new Error('failed refresh changed the explained run')
  await page.keyboard.press('Enter')
  await expectText(forecastContext(page).getByRole('status'), text.updated)
  await expectOpen(page, false)
  await assertFocused(control)
  if (await referenceInstant(page) !== '2026-10-05T06:00:00Z') throw new Error('methodology does not explain the refreshed run')

  await focusByTab(page, toggle)
  await page.keyboard.press('Enter')
  await expectOpen(page, true)
  // Only the limits region may scroll sideways at the narrowest reflow width.
  await page.setViewportSize({ width: 320, height: 640 })
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  if (overflow > 0) throw new Error(`page scrolls ${overflow} px sideways at 320 px`)
  const cells = await methodology(page).locator('[role="region"] td').count()
  if (cells !== 12) throw new Error(`${cells} limit cells at 320 px`)
  if (consultations.length !== 3) throw new Error(`${consultations.length} evaluation consultations`)
}

/** The methodology scenarios, as [name, expected problems, body] entries. */
export function methodologyScenarios(base, path) {
  const refreshFailure = (locale) => [`503 /api/v1/routes/${methodologyRoutes[locale].id}/evaluation`]
  return [
    ['gl methodology explains hiking-v1 by keyboard across day and refresh', refreshFailure('gl'), methodologyLifecycle(base, path, '', {
      locale: 'gl', day: 'Día', summary: 'Como valoramos as condicións',
      documented: 'Non figura a versión usada nesta consulta. Amosamos os criterios documentados (hiking-v1), sen confirmar que se aplicasen aquí.',
      applied: 'Criterios aplicados: hiking-v1.',
      rows: [
        'Precipitación da hora anterior < 0,2 mm ≥ 0,2 e < 2 mm ≥ 2 mm',
        'Vento medio < 20 km/h ≥ 20 e < 35 km/h ≥ 35 km/h',
        'Temperatura do aire ≥ 5 e < 25 °C ≥ 0 e < 5 °C, ou ≥ 25 e < 30 °C < 0 ou ≥ 30 °C',
        'Luz diúrna Todo o tramo entre a saída e a posta do sol Dentro dos 30 minutos antes da saída ou despois da posta do sol Fóra desas marxes, ou se o tramo pasa ao día seguinte en horario UTC',
      ],
      uncertainty: 'A predición é unha estimación, non unha certeza. Unha categoría favorable non garante o tempo nin que a ruta ou a actividade sexan seguras.',
      failed: 'Non puidemos actualizar a predición.', updated: 'Predición actualizada.',
    })],
    ['es methodology explains hiking-v1 by keyboard across day and refresh', refreshFailure('es'), methodologyLifecycle(base, path, '/es', {
      locale: 'es', day: 'Día', summary: 'Cómo valoramos las condiciones',
      documented: 'No figura la versión usada en esta consulta. Mostramos los criterios documentados (hiking-v1), sin confirmar que se aplicasen aquí.',
      applied: 'Criterios aplicados: hiking-v1.',
      rows: [
        'Precipitación de la hora anterior < 0,2 mm ≥ 0,2 y < 2 mm ≥ 2 mm',
        'Viento medio < 20 km/h ≥ 20 y < 35 km/h ≥ 35 km/h',
        'Temperatura del aire ≥ 5 y < 25 °C ≥ 0 y < 5 °C, o ≥ 25 y < 30 °C < 0 o ≥ 30 °C',
        'Luz diurna Todo el tramo entre la salida y la puesta del sol Dentro de los 30 minutos antes de la salida o después de la puesta del sol Fuera de esos márgenes, o si el tramo pasa al día siguiente en horario UTC',
      ],
      uncertainty: 'La predicción es una estimación, no una certeza. Una categoría favorable no garantiza el tiempo ni que la ruta o la actividad sean seguras.',
      failed: 'No pudimos actualizar la predicción.', updated: 'Predicción actualizada.',
    })],
  ]
}
