// Bounded real-browser proof of generated route detail pages served by the
// pinned Caddy with the route guard and error fragments. The script owns its
// fixture API (which also answers the internal availability check) and
// Chromium; the detail harness owns the generation and Caddy. Everything is
// released at the end, including after a failure, timeout or interruption.
// It is not the full browser acceptance suite and proves no deployment.
import AxeBuilder from '@axe-core/playwright'
import { chromium } from '@playwright/test'

import { territoryPages, territoryPath, territoryTree } from '../../app/routeexperience/territory.ts'
import { duplicateProblems, pageReport } from '../../scripts/seo-rules.mjs'
import { SECTION_PATHS } from '../../scripts/sitemap.mjs'
import { runCleanups, startDetailHarness } from '../support/detail-harness.mjs'
import {
  allRoutes, evaluationAnswer, FORECAST_SENTINELS, fixtureStates, generatedRoutes, noHorizonRoute, noRunRoute, recovering, refreshRoutes,
  replacedRoute, replacement, retryRoute, staticRoute, tokens, vanishing, withdrawn, withdrawnOnRefresh,
} from './route-detail-evaluation-fixtures.mjs'
import { catalogueListingScenarios } from './route-catalogue-listing-scenarios.mjs'
import { catalogueMapScenarios } from './route-catalogue-map-scenarios.mjs'
import { mapScenarios, officialMapSmoke, serveBlankCartography } from './route-detail-map-scenarios.mjs'
import { methodologyScenarios } from './route-detail-methodology-scenarios.mjs'
import { navigationListing, navigationScenarios } from './route-navigation-scenarios.mjs'
import { territoryScenarios } from './route-territory-scenarios.mjs'
import { assertFocused, expectExact, expectText, focusByTab, forecastContext, summary, WAIT_MS } from './route-detail-page.mjs'

const RUN_TIMEOUT_MS = 240_000
// After an abort, cleanup gets this long before the process gives up on it.
const CLEANUP_GRACE_MS = 30_000

// The shared loading shell preloads its own payload at the placeholder path,
// which the guard answers 404; it carries no route data.
const shellPayload = (prefix) => `404 ${prefix}/rutas/00000000-0000-0000-0000-000000000000/_payload.json`
// SAEFORA_MAP_OFFICIAL_SMOKE=1 adds the live IGN cartography smoke.
const officialSmoke = process.env.SAEFORA_MAP_OFFICIAL_SMOKE === '1'
const EXPECTED_SCENARIOS = officialSmoke ? 42 : 41

function respond(response, status, body, headers = {}) {
  response.writeHead(status, { 'content-type': 'application/json', 'cache-control': 'no-store', ...headers })
  response.end(body === undefined ? undefined : JSON.stringify(body))
}

// Answers as the generation fixture until the release is generated, then as
// the serving fixture. Each run owns its states and their answer queues.
function fixtureAPI() {
  const states = fixtureStates()
  let state = states.generation
  return {
    serve: () => { state = states.serving },
    handle(request, response) {
      const url = new URL(request.url, 'http://127.0.0.1')
      if (url.pathname === '/internal/route-availability') {
        const listed = state.listed.find((item) => item.id === url.searchParams.get('route'))
        return listed ? respond(response, 204, undefined, { 'x-saefora-publication-token': tokens[listed.id] }) : respond(response, 404, {})
      }
      const navigation = url.pathname === '/api/v1/routes' && navigationListing(url)
      if (navigation) {
        return respond(response, navigation.status, navigation.body)
      }
      if (url.pathname === '/api/v1/routes') {
        return respond(response, 200, { items: state.listed.map((item) => ({ ...item, bbox: [-8.2, 42.6, -8.1, 42.7] })) })
      }
      const found = allRoutes.find((item) => url.pathname === `/api/v1/routes/${item.id}/evaluation`)
      const answers = found && state.answers[found.id]
      const answer = answers ? (answers.length > 1 ? answers.shift() : answers[0]) : { status: 404 }
      const { status, body } = evaluationAnswer(found, answer)
      respond(response, status, body)
    },
  }
}

// Opens a page that records console errors and unsuccessful responses, then
// fails unless every one of them was expected.
async function scenario(browser, base, name, expected, body, executed) {
  const context = await browser.newContext()
  const page = await context.newPage()
  const problems = []
  // Chromium reports each unsuccessful load as a console error of that resource.
  page.on('console', (message) => message.type() === 'error' && problems.push(`console ${new URL(message.location().url || base).pathname}`))
  page.on('requestfailed', (request) => problems.push(`failed ${request.url()} ${request.failure()?.errorText}`))
  page.on('response', (answer) => answer.status() >= 400 && problems.push(`${answer.status()} ${new URL(answer.url()).pathname}`))
  await serveBlankCartography(page)
  try {
    await body(page).catch(async (error) => {
      const text = await page.locator('body').innerText().catch(() => '')
      throw new Error(`${name}: ${error.message.split('\n')[0]}; page ${JSON.stringify(text)}; problems ${problems.join(', ')}`)
    })
    const axe = await new AxeBuilder({ page }).analyze()
    // An expected entry is an exact problem (whose resource may also log a
    // console error) or a predicate for problems a scenario cannot enumerate.
    const allows = (allowed, problem) => (typeof allowed === 'function'
      ? allowed(problem)
      : problem === allowed || problem === `console ${allowed.split(' ')[1]}`)
    const unexpected = problems.filter((problem) => !expected.some((allowed) => allows(allowed, problem)))
    if (axe.violations.length > 0 || unexpected.length > 0) {
      throw new Error(`${name}: axe ${axe.violations.map(({ id, nodes }) => JSON.stringify({ id, nodes: nodes.map(({ target, failureSummary }) => ({ target, failureSummary })) })).join(', ') || 'clean'}; unexpected ${unexpected.join(', ') || 'none'}`)
    }
    executed.push(name)
  } finally {
    await context.close()
  }
}

function scenarios(base) {
  const path = (prefix, item) => `${prefix}/rutas/${item.id}/`
  const contextTerm = (page, term) => forecastContext(page).locator('dt', { hasText: term }).locator('xpath=following-sibling::dd[1]')
  const summaryStatus = (page) => summary(page).getByRole('status')
  // Keyboard day choice filters the live answer in place, without consulting again.
  const daySelection = (prefix, days, announcement) => async (page) => {
    const consultations = []
    page.on('request', (request) => request.url().endsWith('/evaluation') && consultations.push(request.url()))
    await page.goto(`${base}${path(prefix, staticRoute)}`)
    const daysGroup = summary(page).getByRole('group', { name: 'Día' })
    await daysGroup.waitFor({ timeout: WAIT_MS })
    const options = await daysGroup.getByRole('button').allInnerTexts()
    if (options.join('|') !== days.join('|')) throw new Error(`day options ${options}`)
    await assertFocused(page.locator('body'))
    if (await summary(page).locator('[data-candidate-row]').count() !== 2) throw new Error('first day does not show its two candidates')
    const secondDay = daysGroup.locator('[data-day-date="2026-10-06"]')
    await focusByTab(page, secondDay)
    await page.keyboard.press('Enter')
    await assertFocused(secondDay)
    await expectText(summary(page).locator('[data-day-status]'), announcement)
    const starts = await summary(page).locator('[data-candidate-row] time:first-child').evaluateAll((times) => times.map((time) => time.getAttribute('datetime')))
    if (starts.join() !== '2026-10-06T08:00:00Z') throw new Error(`selected day starts ${starts}`)
    if (consultations.length !== 1) throw new Error(`${consultations.length} evaluation consultations`)
  }
  const rows = (page) => summary(page).locator('[data-candidate-row]')
  const panel = (page) => summary(page).locator('[data-candidate-panel]')
  async function expectSelected(page, expected) {
    const states = await rows(page).evaluateAll((items) => items.map((row) => row.getAttribute('aria-pressed') === 'true'))
    if (states.join() !== expected.join()) throw new Error(`selected rows ${states}, expected ${expected}`)
  }
  // Keyboard selection of candidate evidence in one panel: focus-preserving,
  // started over by a day change, and never a new consultation.
  const candidateConditions = (prefix, text) => async (page) => {
    const consultations = []
    page.on('request', (request) => request.url().endsWith('/evaluation') && consultations.push(request.url()))
    await page.goto(`${base}${path(prefix, staticRoute)}`)
    const daysGroup = summary(page).getByRole('group', { name: 'Día' })
    await daysGroup.waitFor({ timeout: WAIT_MS })
    await expectSelected(page, [true, false])
    if (await panel(page).getAttribute('aria-label') !== `${text.panelFor} ${text.firstWindow}`) throw new Error('panel is not named after the selected window')
    const wind = panel(page).locator('[data-indicator="wind"]')
    await expectText(wind, '12 km/h')
    await expectText(wind, 'dirección 225°')
    await expectText(wind, text.wind)
    await expectText(panel(page), text.snow)
    const [first, second] = [0, 1].map((index) => rows(page).nth(index))
    await focusByTab(page, second)
    await page.keyboard.press('Space')
    await expectSelected(page, [false, true])
    await assertFocused(second)
    await expectText(panel(page).locator('[data-principal]'), text.principal)
    await daysGroup.locator('[data-day-date="2026-10-06"]').press('Enter')
    await expectSelected(page, [true])
    await expectText(panel(page), text.absence)
    await daysGroup.locator('[data-day-date="2026-10-05"]').press('Enter')
    await expectSelected(page, [true, false])
    await focusByTab(page, second)
    await page.keyboard.press('Enter')
    await expectSelected(page, [false, true])
    await page.keyboard.press('Shift+Tab')
    await assertFocused(first)
    await page.keyboard.press('Enter')
    await expectSelected(page, [true, false])
    if (consultations.length !== 1) throw new Error(`${consultations.length} evaluation consultations`)
  }
  // Keyboard refresh of a stale run: a failed update keeps the whole earlier
  // result, its day and open evidence; the retry replaces it under a new token.
  const forecastRefresh = (prefix, text) => async (page) => {
    const consultations = []
    page.on('request', (request) => request.url().endsWith('/evaluation') && consultations.push(request.url()))
    await page.goto(`${base}${path(prefix, refreshRoutes[text.locale])}`)
    const control = forecastContext(page).getByRole('button')
    await control.waitFor({ timeout: WAIT_MS })
    await assertFocused(page.locator('body'))
    await expectExact(contextTerm(page, text.consultedAt), text.opening)
    await expectExact(contextTerm(page, text.runAge), '25 h 0 min 0 s')
    await expectText(forecastContext(page).locator('[data-run-warning]'), text.stale)
    const daysGroup = summary(page).getByRole('group', { name: text.day })
    await daysGroup.locator('[data-day-date="2026-10-06"]').press('Enter')
    await focusByTab(page, rows(page).nth(0))
    await page.keyboard.press('Enter')
    await focusByTab(page, control)
    if (await control.innerText() !== text.refresh) throw new Error('refresh control is not labelled')
    await page.keyboard.press('Enter')
    await expectText(forecastContext(page).getByRole('status'), text.failed)
    await assertFocused(control)
    await expectExact(control, text.retry)
    await expectExact(contextTerm(page, text.consultedAt), text.opening)
    await expectText(forecastContext(page).locator('[data-run-warning]'), text.stale)
    if (await daysGroup.getByRole('button', { pressed: true }).getAttribute('data-day-date') !== '2026-10-06') throw new Error('failed update lost the selected day')
    await expectSelected(page, [true])
    await page.keyboard.press('Enter')
    await expectText(forecastContext(page).getByRole('status'), text.updated)
    await assertFocused(control)
    await expectExact(contextTerm(page, text.consultedAt), text.refreshed)
    await expectExact(contextTerm(page, text.runAge), '2 h 30 min 0 s')
    if (await forecastContext(page).locator('[data-run-warning]').count() !== 0) throw new Error('stale warning outlived its run')
    await expectText(page.locator('article > [role="status"]'), text.replaced)
    if (await daysGroup.getByRole('button', { pressed: true }).getAttribute('data-day-date') !== '2026-10-06') throw new Error('update lost the selected day')
    await expectSelected(page, [true])
    if (consultations.length !== 3) throw new Error(`${consultations.length} evaluation consultations`)
  }
  // Keyboard refresh that finds the route withdrawn.
  const refreshWithdrawal = (prefix, locale, unavailable) => async (page) => {
    await page.goto(`${base}${path(prefix, withdrawnOnRefresh[locale])}`)
    const control = forecastContext(page).getByRole('button')
    await control.waitFor({ timeout: WAIT_MS })
    await focusByTab(page, control)
    await page.keyboard.press('Enter')
    const status = page.locator('article > [role="status"]')
    await expectText(status, unavailable)
    await assertFocused(status)
    if (await page.locator('section, dl').count() !== 0) throw new Error('withdrawn route keeps facts or evaluation')
  }
  const refreshFailure = (locale) => [`503 /api/v1/routes/${refreshRoutes[locale].id}/evaluation`]
  const withdrawalAnswer = (locale) => [`404 /api/v1/routes/${withdrawnOnRefresh[locale].id}/evaluation`]
  return [
    ...methodologyScenarios(base, path),
    ...mapScenarios(base, path),
    ...catalogueMapScenarios(base),
    ...catalogueListingScenarios(base),
    ...territoryScenarios(base),
    ...(officialSmoke ? officialMapSmoke(base, path) : []),
    ...navigationScenarios(base, shellPayload),
    ['gl refresh keeps the earlier result and recovers by keyboard', refreshFailure('gl'), forecastRefresh('', {
      locale: 'gl', day: 'Día', consultedAt: 'Consultada', runAge: 'Antigüidade na consulta',
      opening: 'luns, 5/10/2026, 09:12 (UTC+02:00)', refreshed: 'luns, 5/10/2026, 10:30 (UTC+02:00)',
      stale: 'Predición antiga: leva 24 h 0 min 0 s sen actualizarse e xa debería haber unha máis recente.', refresh: 'Actualizar predición', retry: 'Reintentar',
      failed: 'Non puidemos actualizar a predición.', updated: 'Predición actualizada.',
      replaced: 'Amósase a versión actual da ruta, que pode diferir da que estaba en pantalla.',
    })],
    ['es refresh keeps the earlier result and recovers by keyboard', refreshFailure('es'), forecastRefresh('/es', {
      locale: 'es', day: 'Día', consultedAt: 'Consultada', runAge: 'Antigüedad en la consulta',
      opening: 'lunes, 5/10/2026, 09:12 (UTC+02:00)', refreshed: 'lunes, 5/10/2026, 10:30 (UTC+02:00)',
      stale: 'Predicción antigua: lleva 24 h 0 min 0 s sin actualizarse y ya debería haber una más reciente.', refresh: 'Actualizar predicción', retry: 'Reintentar',
      failed: 'No pudimos actualizar la predicción.', updated: 'Predicción actualizada.',
      replaced: 'Se muestra la versión actual de la ruta, que puede diferir de la que estaba en pantalla.',
    })],
    ['gl refresh of a withdrawn route focuses the unavailable message', withdrawalAnswer('gl'),
      refreshWithdrawal('', 'gl', 'Esta ruta non está dispoñible.')],
    ['es refresh of a withdrawn route focuses the unavailable message', withdrawalAnswer('es'),
      refreshWithdrawal('/es', 'es', 'Esta ruta no está disponible.')],
    ['static gl HTML precedes the live summary', [], async (page) => {
      const html = await (await fetch(`${base}${path('', staticRoute)}`)).text()
      // Facts and the documented methodology are static; no evaluated window is.
      if (!html.includes(staticRoute.name.gl) || html.includes('Factor limitante') || html.includes('data-candidate-row')) {
        throw new Error('static HTML is not facts-only')
      }
      await page.goto(`${base}${path('', staticRoute)}`)
      await expectText(summaryStatus(page), 'Valoración lista.')
      await expectText(rows(page).nth(1), 'Mixta Factor limitante: vento')
      const starts = await summary(page).locator('[data-candidate-row] time:first-child').evaluateAll((times) => times.map((time) => time.getAttribute('datetime')))
      if (starts.join() !== '2026-10-05T08:00:00Z,2026-10-05T09:00:00Z') throw new Error(`candidate starts ${starts}`)
      await expectText(panel(page).locator('[data-panel-summary]'), '10:00–14:00 Favorable')
    }],
    ['gl day selector filters candidates by keyboard', [], daySelection('', ['luns, 5/10/2026', 'martes, 6/10/2026'], 'martes, 6/10/2026: 1 tramo.')],
    ['es day selector filters candidates by keyboard', [], daySelection('/es', ['lunes, 5/10/2026', 'martes, 6/10/2026'], 'martes, 6/10/2026: 1 tramo.')],
    ['gl candidate conditions are selected by keyboard', [], candidateConditions('', {
      panelFor: 'Condicións do tramo',
      firstWindow: 'luns, 5/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00)',
      wind: 'ás 13:00 · punto 2',
      snow: 'Punto 2, 12:00: cota de neve preto do punto, mínima de 900 m',
      principal: 'Vento de 38 km/h ás 14:00 (punto 1)',
      absence: 'Punto 2, 12:00: a fonte non enviou este dato',
    })],
    ['es candidate conditions are selected by keyboard', [], candidateConditions('/es', {
      panelFor: 'Condiciones del tramo',
      firstWindow: 'lunes, 5/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00)',
      wind: 'a las 13:00 · punto 2',
      snow: 'Punto 2, 12:00: cota de nieve cerca del punto, mínima de 900 m',
      principal: 'Viento de 38 km/h a las 14:00 (punto 1)',
      absence: 'Punto 2, 12:00: la fuente no envió este dato',
    })],
    ['static es page announces the replaced publication', [], async (page) => {
      await page.goto(`${base}${path('/es', replacedRoute)}`)
      await expectText(page.locator('h1'), replacement.name.es)
      await expectText(page.locator('article > [role="status"]'), 'Se muestra la versión actual de la ruta, que puede diferir de la que estaba en pantalla.')
      await expectText(summaryStatus(page), 'Valoración lista.')
      await page.waitForFunction((name) => document.title.includes(name), replacement.name.es, { timeout: WAIT_MS })
    }],
    ['evaluation retry recovers on the static gl page', [], async (page) => {
      await page.goto(`${base}${path('', retryRoute)}`)
      await expectText(summaryStatus(page), 'Non puidemos valorar a predición agora. Téntao de novo.')
      const retry = summary(page).getByRole('button', { name: 'Reintentar' })
      await focusByTab(page, retry)
      await page.keyboard.press('Enter')
      await expectText(summaryStatus(page), 'Valoración lista.')
      await assertFocused(summary(page).locator('h2'))
      await expectText(page.locator('h1'), retryRoute.name.gl)
    }],
    ['static gl page explains a missing promoted run', [], async (page) => {
      await page.goto(`${base}${path('', noRunRoute)}`)
      await expectText(summaryStatus(page), 'Non hai ningunha predición dispoñible neste momento.')
      if (await summary(page).locator('li, button').count() !== 0) throw new Error('no-run summary offers candidates or retry')
    }],
    ['shell es page explains an exhausted horizon', [shellPayload('/es')], async (page) => {
      await page.goto(`${base}${path('/es', noHorizonRoute)}`)
      await expectText(page.locator('h1'), noHorizonRoute.name.es)
      await expectText(summaryStatus(page), 'La predicción disponible ya no cubre horas futuras.')
      if (await summary(page).locator('li, button').count() !== 0) throw new Error('no-horizon summary offers candidates or retry')
    }],
    ['catalogue link opens the static gl page', [], async (page) => {
      await page.goto(`${base}/rutas/`)
      const link = page.locator('[data-route-link]', { hasText: staticRoute.name.gl })
      await link.waitFor({ timeout: WAIT_MS })
      await focusByTab(page, link)
      await Promise.all([page.waitForURL(`${base}${path('', staticRoute)}`), page.keyboard.press('Enter')])
      await expectText(page.locator('h1'), staticRoute.name.gl)
      await expectText(page.locator('dd'), '3 h 40 min')
    }],
    ['direct es URL keeps Galician text marked', [], async (page) => {
      await page.goto(`${base}${path('/es', staticRoute)}`)
      await expectText(page.locator('h1[lang="gl"]'), staticRoute.name.gl)
      if ((await page.locator('html').getAttribute('lang')) !== 'es') throw new Error('document language is not es')
    }],
    ['shell retry recovers in gl', [shellPayload(''), `503 /api/v1/routes/${recovering.id}/evaluation`], async (page) => {
      await page.goto(`${base}${path('', recovering)}`)
      const retry = page.locator('article > button')
      await retry.waitFor({ timeout: WAIT_MS })
      await assertFocused(page.locator('body'))
      await focusByTab(page, retry)
      await page.keyboard.press('Enter')
      await expectText(page.locator('h1'), recovering.name.gl)
      await assertFocused(page.locator('h1'))
    }],
    ['shell retry becomes unavailable in es', [shellPayload('/es'), `503 /api/v1/routes/${vanishing.id}/evaluation`, `404 /api/v1/routes/${vanishing.id}/evaluation`], async (page) => {
      await page.goto(`${base}${path('/es', vanishing)}`)
      const retry = page.locator('article > button')
      await retry.waitFor({ timeout: WAIT_MS })
      await focusByTab(page, retry)
      await page.keyboard.press('Enter')
      const status = page.locator('article > [role="status"]')
      await expectText(status, 'Esta ruta no está disponible.')
      await assertFocused(status)
    }],
    ['catalogue link opens a new es route', [shellPayload('/es')], async (page) => {
      await page.goto(`${base}/es/rutas/`)
      await Promise.all([page.waitForURL(`${base}${path('/es', recovering)}`), page.getByRole('link', { name: recovering.name.es }).click()])
      await expectText(page.locator('h1'), recovering.name.es)
    }],
    ['withdrawn URL answers the generic gl page', [`404 ${path('', withdrawn)}`], async (page) => {
      const answer = await page.goto(`${base}${path('', withdrawn)}`)
      if (answer.status() !== 404) throw new Error(`status ${answer.status()}`)
      await expectText(page.locator('h1'), 'Esta ruta non está dispoñible.')
      await focusByTab(page, page.getByRole('link', { name: 'Volver ao catálogo de rutas' }))
    }],
  ]
}

// Generated route and territory pages follow the site head conventions:
// language, title, description, canonical, per-locale and x-default alternates,
// Open Graph, one h1 and breadcrumb data equal to the visible breadcrumbs, with
// no title or description shared between them.
async function generatedSeoProblems(base) {
  const reports = []
  const pageSets = [
    ...([staticRoute, replacedRoute, retryRoute, noRunRoute].map((item) => Object.fromEntries(
      Object.entries(SECTION_PATHS.routes).map(([locale, catalogue]) => [locale, `${catalogue}${item.id}/`]),
    ))),
    ...(territoryPages(territoryTree(generatedRoutes)).map((segments) => Object.fromEntries(
      Object.keys(SECTION_PATHS.routes).map((locale) => [locale, territoryPath(locale, segments)]),
    ))),
  ]
  for (const paths of pageSets) {
    for (const locale of Object.keys(paths)) {
      const answer = await fetch(`${base}${paths[locale]}`)
      if (!answer.ok) {
        throw new Error(`${paths[locale]} answered ${answer.status}`)
      }
      reports.push(pageReport(await answer.text(), { locale, paths, breadcrumbs: true }))
    }
  }
  return [...reports.flatMap(({ page, problems }) => problems.map((problem) => `${page} ${problem}`)), ...duplicateProblems(reports)]
}

async function prove(signal) {
  const fixture = fixtureAPI()
  const harness = await startDetailHarness({
    handleAPI: fixture.handle, onGenerated: fixture.serve, forecastSentinels: FORECAST_SENTINELS, signal,
  })
  let browser
  let failure
  try {
    // The run, not Playwright, owns interruption so cleanup completes first.
    browser = await chromium.launch({ handleSIGINT: false, handleSIGTERM: false })
    // Closing the browser ends any scenario still in flight.
    signal.addEventListener('abort', () => browser.close().catch(() => {}), { once: true })
    const seoProblems = await generatedSeoProblems(harness.origin)
    if (seoProblems.length > 0) {
      throw new Error(`generated route pages break the head conventions:\n${seoProblems.join('\n')}`)
    }
    const planned = scenarios(harness.origin)
    const executed = []
    for (const [name, expected, body] of planned) {
      signal.throwIfAborted()
      await scenario(browser, harness.origin, name, expected, body, executed)
    }
    if (planned.length !== EXPECTED_SCENARIOS || executed.length !== planned.length) {
      throw new Error(`executed ${executed.length} of ${planned.length} scenarios; expected ${EXPECTED_SCENARIOS}`)
    }
    console.log(JSON.stringify({ executed }, null, 2))
  } catch (error) {
    failure = signal.aborted ? signal.reason : error
  }
  try {
    await runCleanups([() => browser?.close(), () => harness.stop()])
  } catch (cleanupFailure) {
    failure = failure ? new AggregateError([failure, cleanupFailure], `${failure.message}; cleanup failed: ${cleanupFailure.message}`) : cleanupFailure
  }
  if (failure) throw failure
}

// A timeout, SIGINT or SIGTERM aborts the run; owned resources are still
// released before the process exits, within CLEANUP_GRACE_MS.
async function main() {
  const controller = new AbortController()
  const abort = (reason) => {
    controller.abort(new Error(`route detail static proof ${reason}`))
    setTimeout(() => {
      console.error('route detail static proof cleanup did not finish')
      process.exit(1)
    }, CLEANUP_GRACE_MS).unref()
  }
  const timer = setTimeout(() => abort('timed out'), RUN_TIMEOUT_MS)
  const interrupt = (name) => abort(`interrupted by ${name}`)
  process.once('SIGINT', interrupt)
  process.once('SIGTERM', interrupt)
  try {
    await prove(controller.signal)
  } finally {
    clearTimeout(timer)
    process.off('SIGINT', interrupt)
    process.off('SIGTERM', interrupt)
  }
}

main().catch((error) => {
  console.error(error.message)
  process.exitCode = 1
})
