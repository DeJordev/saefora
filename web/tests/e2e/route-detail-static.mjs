// Bounded real-browser proof of generated route detail pages served by the
// pinned Caddy with the route guard and error fragments. The script owns its
// fixture API (which also answers the internal availability check), a real
// route page generation, Caddy and Chromium, and stops them all at the end.
// It is not the full browser acceptance suite and proves no deployment.
import AxeBuilder from '@axe-core/playwright'
import { chromium } from '@playwright/test'
import { execFile, spawn } from 'node:child_process'
import { mkdtemp, readdir, readFile, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import {
  allRoutes, evaluationAnswer, FORECAST_SENTINELS, fixtureStates, noHorizonRoute, noRunRoute, recovering, refreshRoutes,
  replacedRoute, replacement, retryRoute, staticRoute, tokens, vanishing, withdrawn, withdrawnOnRefresh,
} from './route-detail-evaluation-fixtures.mjs'
import { catalogueMapScenarios } from './route-catalogue-map-scenarios.mjs'
import { mapScenarios, officialMapSmoke } from './route-detail-map-scenarios.mjs'
import { methodologyScenarios } from './route-detail-methodology-scenarios.mjs'
import { navigationListing, navigationScenarios } from './route-navigation-scenarios.mjs'
import { assertFocused, expectExact, expectText, focusByTab, forecastContext, summary, WAIT_MS } from './route-detail-page.mjs'

const repository = resolve(dirname(fileURLToPath(import.meta.url)), '../../..')
const run = promisify(execFile)
const RUN_TIMEOUT_MS = 240_000

// The shared loading shell preloads its own payload at the placeholder path,
// which the guard answers 404; it carries no route data.
const shellPayload = (prefix) => `404 ${prefix}/rutas/00000000-0000-0000-0000-000000000000/_payload.json`
// SAEFORA_MAP_OFFICIAL_SMOKE=1 adds the live IGN cartography smoke.
const officialSmoke = process.env.SAEFORA_MAP_OFFICIAL_SMOKE === '1'
const EXPECTED_SCENARIOS = officialSmoke ? 39 : 38

const states = fixtureStates()
let state = states.generation

function respond(response, status, body, headers = {}) {
  response.writeHead(status, { 'content-type': 'application/json', 'cache-control': 'no-store', ...headers })
  response.end(body === undefined ? undefined : JSON.stringify(body))
}

function fixtureAPI(request, response) {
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
}

// Forecast data are live-only: no generated file may contain them.
async function assertNoForecastData(directory) {
  for (const entry of await readdir(directory, { recursive: true, withFileTypes: true })) {
    if (!entry.isFile()) continue
    const content = await readFile(join(entry.parentPath, entry.name), 'utf8')
    const leaked = FORECAST_SENTINELS.find((sentinel) => content.includes(sentinel))
    if (leaked) throw new Error(`generated ${entry.name} contains forecast data ${leaked}`)
  }
}

async function listen(server) {
  await new Promise((resolveListen, rejectListen) => {
    server.once('error', rejectListen)
    server.listen(0, '127.0.0.1', resolveListen)
  })
  return `127.0.0.1:${server.address().port}`
}

async function freeAddress() {
  const server = createServer()
  const address = await listen(server)
  await new Promise((resolveClose) => server.close(resolveClose))
  return address
}

async function startCaddy(work, apiAddress, release, cleanups) {
  const { stdout } = await run('go', ['tool', '-modfile=tools/caddy/go.mod', '-n', 'caddy'], { cwd: repository })
  const site = await freeAddress()
  const fragment = (name) => join(repository, 'deploy/caddy', name)
  const config = `{\n\tadmin off\n\tauto_https off\n\tpersist_config off\n}\nimport ${fragment('route-guard.caddy')}\nimport ${fragment('route-errors.caddy')}\n
http://${site} {
	root * ${release}/public
	import saefora_route_guard ${apiAddress} ${release}/artifacts
	handle /api/* {
		reverse_proxy ${apiAddress}
	}
	handle {
		file_server
	}
	import saefora_route_errors ${release}/errors ${release}/public
}\n`
  await writeFile(join(work, 'Caddyfile'), config)
  const caddy = spawn(stdout.trim(), ['run', '--config', join(work, 'Caddyfile'), '--adapter', 'caddyfile'],
    { env: { HOME: work, XDG_CONFIG_HOME: work, XDG_DATA_HOME: work }, stdio: 'ignore' })
  cleanups.push(() => caddy.kill('SIGTERM'))
  for (let attempt = 0; attempt < 100; attempt += 1) {
    if (await fetch(`http://${site}/`).then((answer) => answer.ok, () => false)) {
      return `http://${site}`
    }
    await new Promise((resolveWait) => setTimeout(resolveWait, 100))
  }
  throw new Error('caddy did not serve')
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
      throw new Error(`${name}: axe ${axe.violations.map((violation) => violation.id).join(', ') || 'clean'}; unexpected ${unexpected.join(', ') || 'none'}`)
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
    const select = summary(page).getByLabel('Día')
    await select.waitFor({ timeout: WAIT_MS })
    const options = await select.locator('option').allInnerTexts()
    if (options.join('|') !== days.join('|')) throw new Error(`day options ${options}`)
    await assertFocused(page.locator('body'))
    if (await summary(page).locator('ol > li').count() !== 2) throw new Error('first day does not show its two candidates')
    await focusByTab(page, select)
    await select.selectOption('2026-10-06')
    await assertFocused(select)
    await expectText(summary(page).locator('[data-day-status]'), announcement)
    const starts = await summary(page).locator('ol > li > p > time:first-child').evaluateAll((times) => times.map((time) => time.getAttribute('datetime')))
    if (starts.join() !== '2026-10-06T08:00:00Z') throw new Error(`selected day starts ${starts}`)
    if (consultations.length !== 1) throw new Error(`${consultations.length} evaluation consultations`)
  }
  const disclosures = (page) => summary(page).locator('ol > li > details')
  const openStates = (page) => disclosures(page).evaluateAll((items) => items.map((details) => details.open))
  async function expectOpen(page, expected) {
    const states = await openStates(page)
    if (states.join() !== expected.join()) throw new Error(`disclosures open ${states}, expected ${expected}`)
  }
  // Keyboard disclosure of candidate evidence: independent, focus-preserving,
  // closed again by a day change, and never a new consultation.
  const candidateConditions = (prefix, text) => async (page) => {
    const consultations = []
    page.on('request', (request) => request.url().endsWith('/evaluation') && consultations.push(request.url()))
    await page.goto(`${base}${path(prefix, staticRoute)}`)
    const select = summary(page).getByLabel('Día')
    await select.waitFor({ timeout: WAIT_MS })
    await expectOpen(page, [false, false])
    const [first, second] = [0, 1].map((index) => disclosures(page).nth(index).locator('summary'))
    if (await first.getAttribute('aria-label') !== `${text.showFor} ${text.firstWindow}`) throw new Error('first control is not named after its window')
    await focusByTab(page, first)
    await page.keyboard.press('Enter')
    await focusByTab(page, second)
    await page.keyboard.press('Space')
    await expectOpen(page, [true, true])
    await assertFocused(second)
    await expectText(disclosures(page).nth(0), text.wind)
    await expectText(disclosures(page).nth(0), text.snow)
    await expectText(disclosures(page).nth(1).locator('[data-principal]'), text.principal)
    await page.keyboard.press('Space')
    await expectOpen(page, [true, false])
    await assertFocused(second)
    await select.focus()
    await select.selectOption('2026-10-06')
    await expectOpen(page, [false])
    await focusByTab(page, disclosures(page).nth(0).locator('summary'))
    await page.keyboard.press('Enter')
    await expectText(disclosures(page).nth(0), text.absence)
    await select.focus()
    await select.selectOption('2026-10-05')
    await expectOpen(page, [false, false])
    await focusByTab(page, first)
    await page.keyboard.press('Enter')
    await expectOpen(page, [true, false])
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
    const select = summary(page).getByLabel(text.day)
    await select.focus()
    await select.selectOption('2026-10-06')
    await focusByTab(page, disclosures(page).nth(0).locator('summary'))
    await page.keyboard.press('Enter')
    await focusByTab(page, control)
    if (await control.innerText() !== text.refresh) throw new Error('refresh control is not labelled')
    await page.keyboard.press('Enter')
    await expectText(forecastContext(page).getByRole('status'), text.failed)
    await assertFocused(control)
    await expectExact(control, text.retry)
    await expectExact(contextTerm(page, text.consultedAt), text.opening)
    await expectText(forecastContext(page).locator('[data-run-warning]'), text.stale)
    if (await select.inputValue() !== '2026-10-06') throw new Error('failed update lost the selected day')
    await expectOpen(page, [true])
    await page.keyboard.press('Enter')
    await expectText(forecastContext(page).getByRole('status'), text.updated)
    await assertFocused(control)
    await expectExact(contextTerm(page, text.consultedAt), text.refreshed)
    await expectExact(contextTerm(page, text.runAge), '2 h 30 min 0 s')
    if (await forecastContext(page).locator('[data-run-warning]').count() !== 0) throw new Error('stale warning outlived its run')
    await expectText(page.locator('article > [role="status"]'), text.replaced)
    if (await select.inputValue() !== '2026-10-06') throw new Error('update lost the selected day')
    await expectOpen(page, [false])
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
    ...(officialSmoke ? officialMapSmoke(base, path) : []),
    ...navigationScenarios(base, shellPayload),
    ['gl refresh keeps the earlier result and recovers by keyboard', refreshFailure('gl'), forecastRefresh('', {
      locale: 'gl', day: 'Día', consultedAt: 'Consulta da predición', runAge: 'Antigüidade da execución',
      opening: 'luns, 5/10/2026, 09:12 (UTC+02:00)', refreshed: 'luns, 5/10/2026, 10:30 (UTC+02:00)',
      stale: 'Antigüidade indicada no aviso: 24 h 0 min 0 s.', refresh: 'Actualizar predición', retry: 'Reintentar',
      failed: 'Non foi posible actualizar a predición.', updated: 'Predición actualizada.',
      replaced: 'Ruta cargada coa publicación vixente',
    })],
    ['es refresh keeps the earlier result and recovers by keyboard', refreshFailure('es'), forecastRefresh('/es', {
      locale: 'es', day: 'Día', consultedAt: 'Consulta de la predicción', runAge: 'Antigüedad de la ejecución',
      opening: 'lunes, 5/10/2026, 09:12 (UTC+02:00)', refreshed: 'lunes, 5/10/2026, 10:30 (UTC+02:00)',
      stale: 'Antigüedad indicada en el aviso: 24 h 0 min 0 s.', refresh: 'Actualizar predicción', retry: 'Reintentar',
      failed: 'No ha sido posible actualizar la predicción.', updated: 'Predicción actualizada.',
      replaced: 'Ruta cargada con la publicación vigente',
    })],
    ['gl refresh of a withdrawn route focuses the unavailable message', withdrawalAnswer('gl'),
      refreshWithdrawal('', 'gl', 'Esta ruta non está dispoñible.')],
    ['es refresh of a withdrawn route focuses the unavailable message', withdrawalAnswer('es'),
      refreshWithdrawal('/es', 'es', 'Esta ruta no está disponible.')],
    ['static gl HTML precedes the live summary', [], async (page) => {
      const html = await (await fetch(`${base}${path('', staticRoute)}`)).text()
      // Facts and the documented methodology are static; no evaluated window is.
      if (!html.includes(staticRoute.name.gl) || html.includes('Condición limitante principal') || html.includes('<ol')) {
        throw new Error('static HTML is not facts-only')
      }
      await page.goto(`${base}${path('', staticRoute)}`)
      await expectText(summaryStatus(page), 'Valoración meteorolóxica cargada.')
      await expectText(summary(page).locator('ol > li > p'), 'Mixta. Condición limitante principal: vento')
      const starts = await summary(page).locator('ol > li > p > time:first-child').evaluateAll((times) => times.map((time) => time.getAttribute('datetime')))
      if (starts.join() !== '2026-10-05T08:00:00Z,2026-10-05T09:00:00Z') throw new Error(`candidate starts ${starts}`)
      await expectText(summary(page).locator('ol > li > p'), 'luns, 5/10/2026, 10:00 (UTC+02:00)')
    }],
    ['gl day selector filters candidates by keyboard', [], daySelection('', ['luns, 5/10/2026', 'martes, 6/10/2026'], 'martes, 6/10/2026: 1 xanela candidata.')],
    ['es day selector filters candidates by keyboard', [], daySelection('/es', ['lunes, 5/10/2026', 'martes, 6/10/2026'], 'martes, 6/10/2026: 1 ventana candidata.')],
    ['gl candidate conditions expand by keyboard', [], candidateConditions('', {
      showFor: 'Ver condicións da xanela',
      firstWindow: 'luns, 5/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00)',
      wind: 'Peor observación: 12 km/h, dirección 225°, Punto 2, luns, 5/10/2026, 13:00 (UTC+02:00)',
      snow: 'Punto 2, luns, 5/10/2026, 12:00 (UTC+02:00): cota de neve próxima ao punto, mínima de 900 m',
      principal: 'Condición limitante principal: vento, 38 km/h, Punto 1, luns, 5/10/2026, 14:00 (UTC+02:00)',
      absence: 'Punto 2, martes, 6/10/2026, 12:00 (UTC+02:00): a fonte non ofreceu o dato',
    })],
    ['es candidate conditions expand by keyboard', [], candidateConditions('/es', {
      showFor: 'Ver condiciones de la ventana',
      firstWindow: 'lunes, 5/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00)',
      wind: 'Peor observación: 12 km/h, dirección 225°, Punto 2, lunes, 5/10/2026, 13:00 (UTC+02:00)',
      snow: 'Punto 2, lunes, 5/10/2026, 12:00 (UTC+02:00): cota de nieve próxima al punto, mínima de 900 m',
      principal: 'Condición limitante principal: viento, 38 km/h, Punto 1, lunes, 5/10/2026, 14:00 (UTC+02:00)',
      absence: 'Punto 2, martes, 6/10/2026, 12:00 (UTC+02:00): la fuente no ofreció el dato',
    })],
    ['static es page announces the replaced publication', [], async (page) => {
      await page.goto(`${base}${path('/es', replacedRoute)}`)
      await expectText(page.locator('h1'), replacement.name.es)
      await expectText(page.locator('article > [role="status"]'), 'Ruta cargada con la publicación vigente')
      await expectText(summaryStatus(page), 'Valoración meteorológica cargada.')
      await page.waitForFunction((name) => document.title.includes(name), replacement.name.es, { timeout: WAIT_MS })
    }],
    ['evaluation retry recovers on the static gl page', [], async (page) => {
      await page.goto(`${base}${path('', retryRoute)}`)
      await expectText(summaryStatus(page), 'Non foi posible valorar a predición neste momento.')
      const retry = summary(page).getByRole('button', { name: 'Reintentar' })
      await focusByTab(page, retry)
      await page.keyboard.press('Enter')
      await expectText(summaryStatus(page), 'Valoración meteorolóxica cargada.')
      await assertFocused(summary(page).locator('h2'))
      await expectText(page.locator('h1'), retryRoute.name.gl)
    }],
    ['static gl page explains a missing promoted run', [], async (page) => {
      await page.goto(`${base}${path('', noRunRoute)}`)
      await expectText(summaryStatus(page), 'Non hai ningunha execución da predición dispoñible')
      if (await summary(page).locator('li, button').count() !== 0) throw new Error('no-run summary offers candidates or retry')
    }],
    ['shell es page explains an exhausted horizon', [shellPayload('/es')], async (page) => {
      await page.goto(`${base}${path('/es', noHorizonRoute)}`)
      await expectText(page.locator('h1'), noHorizonRoute.name.es)
      await expectText(summaryStatus(page), 'La predicción disponible ya no cubre ninguna hora futura')
      if (await summary(page).locator('li, button').count() !== 0) throw new Error('no-horizon summary offers candidates or retry')
    }],
    ['catalogue link opens the static gl page', [], async (page) => {
      await page.goto(`${base}/rutas/`)
      const link = page.getByRole('link', { name: staticRoute.name.gl })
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

async function main() {
  const cleanups = []
  const work = await mkdtemp(join(tmpdir(), 'saefora-detail-static-'))
  const timer = setTimeout(() => {
    console.error('route detail static proof timed out')
    process.exit(1)
  }, RUN_TIMEOUT_MS)
  try {
    const api = createServer(fixtureAPI)
    const apiAddress = await listen(api)
    cleanups.push(() => api.close())
    await run(process.execPath, [join(repository, 'web/scripts/build-routes.mjs'), '--api-base', `http://${apiAddress}`, '--output', join(work, 'pages')], { cwd: repository, maxBuffer: 64 * 1024 * 1024 })
    await assertNoForecastData(join(work, 'pages'))
    state = states.serving
    const base = await startCaddy(work, apiAddress, join(work, 'pages/current'), cleanups)
    const browser = await chromium.launch()
    cleanups.push(() => browser.close())
    const planned = scenarios(base)
    const executed = []
    for (const [name, expected, body] of planned) {
      await scenario(browser, base, name, expected, body, executed)
    }
    if (planned.length !== EXPECTED_SCENARIOS || executed.length !== planned.length) {
      throw new Error(`executed ${executed.length} of ${planned.length} scenarios; expected ${EXPECTED_SCENARIOS}`)
    }
    console.log(JSON.stringify({ executed }, null, 2))
  } finally {
    clearTimeout(timer)
    for (const cleanup of cleanups.reverse()) {
      await cleanup()
    }
    await rm(work, { recursive: true, force: true })
  }
}

main().catch((error) => {
  console.error(error.message)
  process.exitCode = 1
})
