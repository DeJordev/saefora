// Bounded real-browser proof of generated route detail pages served by the
// pinned Caddy with the route guard and error fragments. The script owns its
// fixture API (which also answers the internal availability check), a real
// route page generation, Caddy and Chromium, and stops them all at the end.
// It is not the full browser acceptance suite and proves no deployment.
import AxeBuilder from '@axe-core/playwright'
import { chromium } from '@playwright/test'
import { execFile, spawn } from 'node:child_process'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

const repository = resolve(dirname(fileURLToPath(import.meta.url)), '../../..')
const run = promisify(execFile)
const RUN_TIMEOUT_MS = 240_000
const WAIT_MS = 10_000

const route = (id, name, description) => ({
  id: `00000000-0000-4000-8000-00000000000${id}`, name, shortDescription: description,
  distanceMeters: 8400, ascentMeters: 312, intendedDurationMinutes: 220,
  rights: { author: 'A', source: 'S', rightsBasis: 'license', publicAttribution: 'Trazado de proba, CC BY 4.0' },
  accessReviewedOn: '2026-09-05', evaluationPoints: [], track: { type: 'LineString', coordinates: [[-8.2, 42.6], [-8.1, 42.7]] },
})
// Static artifact, without a Spanish review; withdrawn after generation;
// published after generation, recovering or becoming unavailable on retry.
const staticRoute = route(1, { gl: 'Fervenza estática' }, { gl: 'Camiño entre carballos.' })
const withdrawn = route(2, { gl: 'Ruta retirada' }, { gl: 'Xa non se publica.' })
const recovering = route(3, { gl: 'Ruta nova', es: 'Ruta nueva' }, { gl: 'Publicada despois.', es: 'Publicada después.' })
const vanishing = route(4, { gl: 'Ruta en revisión' }, { gl: 'Retirada durante a consulta.' })
// The shared loading shell preloads its own payload at the placeholder path,
// which the guard answers 404; it carries no route data.
const shellPayload = (prefix) => `404 ${prefix}/rutas/00000000-0000-0000-0000-000000000000/_payload.json`
const token = (letter) => letter.repeat(43)
const tokens = { [staticRoute.id]: token('S'), [withdrawn.id]: token('W'), [recovering.id]: token('R'), [vanishing.id]: token('V') }

// Catalogue and evaluation answers during generation and while serving.
const states = {
  generation: { listed: [staticRoute, withdrawn], answers: { [staticRoute.id]: [200], [withdrawn.id]: [200] } },
  serving: {
    listed: [staticRoute, recovering, vanishing],
    answers: { [staticRoute.id]: [200], [withdrawn.id]: [404], [recovering.id]: [503, 200], [vanishing.id]: [503, 404] },
  },
}
let state = states.generation

function respond(response, status, body, headers = {}) {
  response.writeHead(status, { 'content-type': 'application/json', 'cache-control': 'no-store', ...headers })
  response.end(body === undefined ? undefined : JSON.stringify(body))
}

function fixtureAPI(request, response) {
  const url = new URL(request.url, 'http://127.0.0.1')
  const all = [staticRoute, withdrawn, recovering, vanishing]
  if (url.pathname === '/internal/route-availability') {
    const listed = state.listed.find((item) => item.id === url.searchParams.get('route'))
    return listed ? respond(response, 204, undefined, { 'x-saefora-publication-token': tokens[listed.id] }) : respond(response, 404, {})
  }
  if (url.pathname === '/api/v1/routes') {
    return respond(response, 200, { items: state.listed.map((item) => ({ ...item, bbox: [-8.2, 42.6, -8.1, 42.7] })) })
  }
  const found = all.find((item) => url.pathname === `/api/v1/routes/${item.id}/evaluation`)
  const answers = found && state.answers[found.id]
  const status = answers ? (answers.length > 1 ? answers.shift() : answers[0]) : 404
  if (status !== 200) {
    return respond(response, status, { code: 'fixture', message: 'fixture' })
  }
  respond(response, 200, {
    route: found, publicationToken: tokens[found.id], consultedAt: '2026-10-03T08:00:00Z',
    evaluationDurationHours: 4, evaluation: { status: 'temporary_failure' },
  })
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
  page.on('requestfailed', (request) => problems.push(`failed ${request.url()}`))
  page.on('response', (answer) => answer.status() >= 400 && problems.push(`${answer.status()} ${new URL(answer.url()).pathname}`))
  try {
    await body(page).catch(async (error) => {
      const text = await page.locator('body').innerText().catch(() => '')
      throw new Error(`${name}: ${error.message.split('\n')[0]}; page ${JSON.stringify(text)}; problems ${problems.join(', ')}`)
    })
    const axe = await new AxeBuilder({ page }).analyze()
    const unexpected = problems.filter((problem) => !expected.some((allowed) => problem === allowed || problem === `console ${allowed.split(' ')[1]}`))
    if (axe.violations.length > 0 || unexpected.length > 0) {
      throw new Error(`${name}: axe ${axe.violations.map((violation) => violation.id).join(', ') || 'clean'}; unexpected ${unexpected.join(', ') || 'none'}`)
    }
    executed.push(name)
  } finally {
    await context.close()
  }
}

async function expectText(locator, text) {
  await locator.filter({ hasText: text }).first().waitFor({ timeout: WAIT_MS })
}

async function focusByTab(page, locator) {
  for (let presses = 0; presses < 10; presses += 1) {
    await page.keyboard.press('Tab')
    if (await locator.evaluate((element) => element === document.activeElement)) {
      return
    }
  }
  throw new Error('control is not reachable by keyboard')
}

async function assertFocused(locator) {
  if (!(await locator.evaluate((element) => element === document.activeElement))) {
    throw new Error(`focus is not on ${await locator.evaluate((element) => element.outerHTML)}`)
  }
}

function scenarios(base) {
  const path = (prefix, item) => `${prefix}/rutas/${item.id}/`
  return [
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
      const retry = page.getByRole('button', { name: 'Reintentar' })
      await retry.waitFor({ timeout: WAIT_MS })
      await assertFocused(page.locator('body'))
      await focusByTab(page, retry)
      await page.keyboard.press('Enter')
      await expectText(page.locator('h1'), recovering.name.gl)
      await assertFocused(page.locator('h1'))
    }],
    ['shell retry becomes unavailable in es', [shellPayload('/es'), `503 /api/v1/routes/${vanishing.id}/evaluation`, `404 /api/v1/routes/${vanishing.id}/evaluation`], async (page) => {
      await page.goto(`${base}${path('/es', vanishing)}`)
      const retry = page.getByRole('button', { name: 'Reintentar' })
      await retry.waitFor({ timeout: WAIT_MS })
      await focusByTab(page, retry)
      await page.keyboard.press('Enter')
      const status = page.getByRole('status')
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
    state = states.serving
    const base = await startCaddy(work, apiAddress, join(work, 'pages/current'), cleanups)
    const browser = await chromium.launch()
    cleanups.push(() => browser.close())
    const planned = scenarios(base)
    const executed = []
    for (const [name, expected, body] of planned) {
      await scenario(browser, base, name, expected, body, executed)
    }
    if (executed.length !== planned.length) {
      throw new Error(`executed ${executed.length} of ${planned.length} scenarios`)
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
