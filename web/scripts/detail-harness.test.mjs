import assert from 'node:assert/strict'
import { access, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

import { runCleanups, startDetailHarness } from '../tests/support/detail-harness.mjs'

const SENTINEL = 'forecast-sentinel-7.25'

// The fake generator proves the fixture API answers during generation and
// writes a release whose page may carry the forecast sentinel.
function generatorSource(mode, cleanupFile) {
  return `
import { access, mkdir, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { parseArgs } from 'node:util'
const { values } = parseArgs({ options: { 'api-base': { type: 'string' }, output: { type: 'string' } } })
const mode = ${JSON.stringify(mode)}
if (mode === 'delayed-abort' || mode === 'stubborn-abort') {
  process.once('SIGTERM', () => {
    if (mode === 'stubborn-abort') return
    setTimeout(async () => {
      try {
        await access(dirname(values.output))
        await writeFile(${JSON.stringify(cleanupFile)}, 'cleaned before directory removal')
      } finally { process.exit(0) }
    }, 100)
  })
  setInterval(() => {}, 1000)
  await fetch(values['api-base'] + '/generator-ready?pid=' + process.pid)
  await new Promise(() => {})
}
if (mode === 'hang') await new Promise(() => setInterval(() => {}, 1000))
if (mode === 'fail') process.exit(3)
const answer = await fetch(values['api-base'] + '/api/v1/routes').then((response) => response.text())
await mkdir(join(values.output, 'current/public'), { recursive: true })
await writeFile(join(values.output, 'current/public/index.html'), mode === 'leak' ? '${SENTINEL}' : answer)
`
}

// The fake Caddy serves the site address of its Caddyfile and records its pid.
function caddySource(pidFile, mode) {
  return `
import { readFileSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:http'
writeFileSync(${JSON.stringify(pidFile)}, String(process.pid))
${mode === 'exit' ? 'process.exit(4)' : ''}
${mode === 'stubborn' ? "process.on('SIGTERM', () => {})" : ''}
const config = readFileSync(process.argv[process.argv.indexOf('--config') + 1], 'utf8')
const [, port] = config.match(/http:\\/\\/127\\.0\\.0\\.1:(\\d+) \\{/)
createServer((request, response) => response.end('caddy')).listen(Number(port), '127.0.0.1')
`
}

async function fakes(t, { generator = '', caddy } = {}) {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-detail-harness-test-'))
  t.after(() => rm(directory, { recursive: true, force: true }))
  const pidFile = join(directory, 'caddy.pid')
  const cleanupFile = join(directory, 'generator-cleanup')
  await writeFile(join(directory, 'generator.mjs'), generatorSource(generator, cleanupFile))
  await writeFile(join(directory, 'caddy.mjs'), caddySource(pidFile, caddy))
  return {
    pidFile,
    cleanupFile,
    options: {
      generator: { command: process.execPath, arguments: [join(directory, 'generator.mjs')] },
      caddy: { command: process.execPath, arguments: [join(directory, 'caddy.mjs')] },
      forecastSentinels: [SENTINEL],
      shutdownTimeoutMs: 300,
    },
  }
}

function fixtureAPI() {
  const fixture = { phase: 'generation', calls: [] }
  fixture.handleAPI = (request, response) => {
    fixture.calls.push(`${fixture.phase} ${request.url}`)
    response.end(fixture.phase)
  }
  fixture.onGenerated = () => {
    fixture.phase = 'serving'
  }
  return fixture
}

// The rejection names the work directory it removed, which the caller has no
// other handle on.
async function rejection(started, message) {
  const error = await started.then(() => assert.fail('harness started'), (reason) => reason)
  assert.match(error.message, message)
  return error.work
}

async function gone(path) {
  return access(path).then(() => false, () => true)
}

function running(pid) {
  try {
    process.kill(pid, 0)
    return true
  } catch {
    return false
  }
}

async function apiAnswers(origin) {
  return fetch(origin).then(() => true, () => false)
}

test('generates against the fixture API before serving the release through Caddy', async (t) => {
  const { options, pidFile } = await fakes(t)
  const fixture = fixtureAPI()
  const harness = await startDetailHarness({ ...options, handleAPI: fixture.handleAPI, onGenerated: fixture.onGenerated })
  t.after(() => harness.stop())

  assert.equal(await readFile(join(harness.release, 'public/index.html'), 'utf8'), 'generation')
  assert.deepEqual(fixture.calls, ['generation /api/v1/routes'])
  assert.equal(fixture.phase, 'serving')
  assert.equal(await fetch(harness.origin).then((answer) => answer.text()), 'caddy')
  assert.equal(await fetch(`${harness.apiOrigin}/api/v1/routes`).then((answer) => answer.text()), 'serving')

  const pid = Number(await readFile(pidFile, 'utf8'))
  await harness.stop()
  assert.equal(running(pid), false)
  assert.equal(await apiAnswers(harness.apiOrigin), false)
  assert.equal(await gone(harness.work), true)
})

test('gives each invocation its own work directory, API and origin', async (t) => {
  const { options } = await fakes(t)
  const first = fixtureAPI()
  const second = fixtureAPI()
  const [a, b] = await Promise.all([
    startDetailHarness({ ...options, handleAPI: first.handleAPI, onGenerated: first.onGenerated }),
    startDetailHarness({ ...options, handleAPI: second.handleAPI, onGenerated: second.onGenerated }),
  ])
  t.after(() => Promise.all([a.stop(), b.stop()]))

  assert.notEqual(a.work, b.work)
  assert.notEqual(a.apiOrigin, b.apiOrigin)
  assert.notEqual(a.origin, b.origin)
  await a.stop()
  assert.equal(await fetch(`${b.apiOrigin}/x`).then((answer) => answer.text()), 'serving')
  assert.deepEqual(second.calls, ['generation /api/v1/routes', 'serving /x'])
})

test('rejects generated forecast data and releases everything it owned', async (t) => {
  const { options, pidFile } = await fakes(t, { generator: 'leak' })
  const fixture = fixtureAPI()
  const work = await rejection(startDetailHarness({ ...options, handleAPI: fixture.handleAPI, onGenerated: fixture.onGenerated }), /index\.html contains forecast data forecast-sentinel-7\.25/)
  assert.equal(fixture.phase, 'generation')
  assert.equal(await gone(pidFile), true)
  assert.equal(await gone(work), true)
})

test('rejects a failed generation and releases the fixture API', async (t) => {
  const { options } = await fakes(t, { generator: 'fail' })
  const work = await rejection(startDetailHarness({ ...options, handleAPI: fixtureAPI().handleAPI }), /route page generation failed/)
  assert.equal(await gone(work), true)
})

test('rejects a Caddy process that exits before serving', async (t) => {
  const { options, pidFile } = await fakes(t, { caddy: 'exit' })
  const work = await rejection(startDetailHarness({ ...options, handleAPI: fixtureAPI().handleAPI }), /caddy exited with status 4 before serving/)
  assert.equal(await gone(pidFile), false)
  assert.equal(await gone(work), true)
})

test('aborts a hanging generation and releases what it owned', async (t) => {
  const { options } = await fakes(t, { generator: 'hang' })
  const controller = new AbortController()
  const started = startDetailHarness({ ...options, handleAPI: fixtureAPI().handleAPI, signal: controller.signal })
  setTimeout(() => controller.abort(new Error('interrupted by SIGINT')), 200)
  const work = await rejection(started, /interrupted by SIGINT/)
  assert.equal(await gone(work), true)
})

for (const mode of ['delayed-abort', 'stubborn-abort']) {
  test(`waits for ${mode} generation to exit before releasing its API and directory`, { timeout: 5_000 }, async (t) => {
    const { options, cleanupFile } = await fakes(t, { generator: mode })
    const controller = new AbortController()
    let ready
    const generatorReady = new Promise((resolveReady) => { ready = resolveReady })
    let pid
    let apiOrigin
    const started = startDetailHarness({
      ...options,
      signal: controller.signal,
      handleAPI: (request, response) => {
        pid = Number(new URL(request.url, 'http://localhost').searchParams.get('pid'))
        apiOrigin = `http://${request.headers.host}`
        response.end('ready')
        ready()
      },
    })
    t.after(() => { if (pid && running(pid)) process.kill(pid, 'SIGKILL') })
    await generatorReady
    controller.abort(new Error('interrupted by SIGINT'))
    const work = await rejection(started, /interrupted by SIGINT/)

    assert.equal(running(pid), false, 'generator exited before startup rejected')
    assert.equal(await apiAnswers(apiOrigin), false)
    assert.equal(await gone(work), true)
    if (mode === 'delayed-abort') assert.equal(await readFile(cleanupFile, 'utf8'), 'cleaned before directory removal')
  })
}

// The test timeout turns a missing escalation into a failure instead of a hang,
// and the fake that ignores SIGTERM is killed even then.
test('escalates to SIGKILL when Caddy ignores SIGTERM, within the bound', { timeout: 5_000 }, async (t) => {
  const { options, pidFile } = await fakes(t, { caddy: 'stubborn' })
  const harness = await startDetailHarness({ ...options, handleAPI: fixtureAPI().handleAPI })
  const pid = Number(await readFile(pidFile, 'utf8'))
  t.after(() => running(pid) && process.kill(pid, 'SIGKILL'))

  const before = Date.now()
  await harness.stop()
  assert.ok(Date.now() - before < 2_000)
  assert.equal(running(pid), false)
})

test('stops while a fixture response is still held', { timeout: 5_000 }, async (t) => {
  const { options } = await fakes(t)
  const fixture = fixtureAPI()
  const harness = await startDetailHarness({
    ...options,
    handleAPI: (request, response) => (fixture.phase === 'serving' ? undefined : fixture.handleAPI(request, response)),
    onGenerated: fixture.onGenerated,
  })
  const held = fetch(`${harness.apiOrigin}/held`).then(() => 'answered', () => 'closed')
  await new Promise((resolveWait) => setTimeout(resolveWait, 100))

  await harness.stop()
  assert.equal(await held, 'closed')
})

test('stops once however often stop is called', async (t) => {
  const { options } = await fakes(t)
  const harness = await startDetailHarness({ ...options, handleAPI: fixtureAPI().handleAPI })
  await Promise.all([harness.stop(), harness.stop()])
  await harness.stop()
  assert.equal(await gone(harness.work), true)
})

test('runs every cleanup even when one rejects, then rejects with all failures', async () => {
  const ran = []
  await assert.rejects(
    runCleanups([
      async () => { ran.push('first'); throw new Error('first failed') },
      async () => { ran.push('second') },
      () => { ran.push('third'); throw new Error('third failed') },
    ]),
    (error) => error instanceof AggregateError && error.errors.map((cause) => cause.message).join() === 'first failed,third failed',
  )
  assert.deepEqual(ran, ['first', 'second', 'third'])
})

test('resolves when every cleanup succeeds', async () => {
  await runCleanups([async () => {}, () => {}])
})
