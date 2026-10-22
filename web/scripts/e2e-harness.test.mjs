import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

import { startManagedScenario } from './e2e-harness.mjs'

const fixture = new URL('./fixtures/fake-api.mjs', import.meta.url)

async function createStaticArtifact() {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-e2e-harness-'))
  await writeFile(join(directory, 'index.html'), '<h1>Static route</h1>')
  return directory
}

function fakeAPI(status, extraEnvironment = {}) {
  return {
    command: process.execPath,
    arguments: [fixture.pathname],
    environment: { FAKE_API_STATUS: String(status), ...extraEnvironment },
  }
}

test('manages an API process and exposes ready API responses through one static origin', async (t) => {
  const staticDirectory = await createStaticArtifact()
  const scenario = await startManagedScenario({
    name: 'ready',
    staticDirectory,
    databaseURL: 'postgres://saefora:unused@127.0.0.1:5432/saefora?sslmode=disable',
    expectedStatus: 200,
    api: fakeAPI(200),
    readinessTimeoutMs: 1_000,
  })
  t.after(async () => {
    await scenario.stop()
    await rm(staticDirectory, { recursive: true, force: true })
  })

  const response = await fetch(`${scenario.origin}/api/v1/health/ready`)
  assert.equal(response.status, 200)
  assert.deepEqual(await response.json(), { status: 'ready' })
})

test('stops its owned API process after a readiness timeout', async (t) => {
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  // The pid comes from the harness, which spawned the process, rather than from
  // the process itself: a readiness timeout can stop it while it is still
  // starting, so anything it was asked to report may never be written.
  let stoppedAPIPid
  await assert.rejects(
    startManagedScenario({
      name: 'unavailable',
      staticDirectory,
      databaseURL: 'postgres://saefora:unused@127.0.0.1:5432/saefora?sslmode=disable',
      expectedStatus: 503,
      api: fakeAPI(200),
      readinessTimeoutMs: 100,
    }),
    (error) => {
      assert.match(error.message, /did not become ready with HTTP 503/)
      stoppedAPIPid = error.stoppedAPIPid
      return true
    },
  )

  assert.equal(typeof stoppedAPIPid, 'number')
  assert.throws(() => process.kill(stoppedAPIPid, 0), { code: 'ESRCH' })
})

test('reports an API process that cannot be started', async (t) => {
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  await assert.rejects(
    startManagedScenario({
      name: 'ready',
      staticDirectory,
      databaseURL: 'postgres://saefora:unused@127.0.0.1:5432/saefora?sslmode=disable',
      expectedStatus: 200,
      api: { command: join(staticDirectory, 'missing-api'), arguments: [], environment: {} },
      readinessTimeoutMs: 1_000,
    }),
    /could not start/,
  )
})

test('waits for a readiness check that is slow but within the contractual bound', async (t) => {
  const staticDirectory = await createStaticArtifact()
  const scenario = await startManagedScenario({
    name: 'ready',
    staticDirectory,
    databaseURL: 'postgres://saefora:unused@127.0.0.1:5432/saefora?sslmode=disable',
    expectedStatus: 200,
    api: fakeAPI(200, { FAKE_API_DELAY_MS: '400' }),
    readinessTimeoutMs: 4_000,
  })
  t.after(async () => {
    await scenario.stop()
    await rm(staticDirectory, { recursive: true, force: true })
  })

  const response = await fetch(`${scenario.origin}/api/v1/health/ready`)
  assert.equal(response.status, 200)
})

test('gives each owned API process its own disposable signing key instead of an inherited one', async (t) => {
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  const inheritedKey = Buffer.alloc(32, 7).toString('base64')
  const previousKey = process.env.ROUTE_PUBLICATION_TOKEN_KEY
  process.env.ROUTE_PUBLICATION_TOKEN_KEY = inheritedKey
  t.after(() => {
    if (previousKey === undefined) {
      delete process.env.ROUTE_PUBLICATION_TOKEN_KEY
    } else {
      process.env.ROUTE_PUBLICATION_TOKEN_KEY = previousKey
    }
  })

  // The fake API validates the key as the real startup will and records only
  // its fingerprint, so the key itself never leaves the child process.
  const fingerprints = []
  for (const run of ['first', 'second']) {
    const fingerprintFile = join(staticDirectory, `${run}.fingerprint`)
    const scenario = await startManagedScenario({
      name: 'ready',
      staticDirectory,
      databaseURL: 'postgres://saefora:unused@127.0.0.1:5432/saefora?sslmode=disable',
      expectedStatus: 200,
      api: fakeAPI(200, { FAKE_KEY_FINGERPRINT_FILE: fingerprintFile }),
      readinessTimeoutMs: 1_000,
    })
    await scenario.stop()
    fingerprints.push(await readFile(fingerprintFile, 'utf8'))
  }

  const inheritedFingerprint = createHash('sha256').update(Buffer.from(inheritedKey, 'base64')).digest('hex')
  assert.notEqual(fingerprints[0], inheritedFingerprint)
  assert.notEqual(fingerprints[1], inheritedFingerprint)
  assert.notEqual(fingerprints[0], fingerprints[1])
})

test('gives each owned API process its own synthetic forecast key instead of an inherited or scenario one', async (t) => {
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  // The variable name is kept apart from the developer-like values so that no
  // line reads as a literal provider credential assignment.
  const forecastKeyVariable = 'METEOSIX_API_KEY'
  const inheritedKey = 'developer-like-inherited-forecast-key'
  const scenarioKey = 'developer-like-scenario-forecast-key'
  const previousKey = process.env[forecastKeyVariable]
  process.env[forecastKeyVariable] = inheritedKey
  t.after(() => {
    if (previousKey === undefined) {
      delete process.env[forecastKeyVariable]
    } else {
      process.env[forecastKeyVariable] = previousKey
    }
  })

  // The fake API rejects a blank key and records only its fingerprint, so the
  // key itself never leaves the child process.
  const fingerprints = []
  for (const run of ['first', 'second']) {
    const fingerprintFile = join(staticDirectory, `${run}.forecast-fingerprint`)
    const scenario = await startManagedScenario({
      name: 'ready',
      staticDirectory,
      databaseURL: 'postgres://saefora:unused@127.0.0.1:5432/saefora?sslmode=disable',
      expectedStatus: 200,
      api: fakeAPI(200, { [forecastKeyVariable]: scenarioKey, FAKE_FORECAST_KEY_FINGERPRINT_FILE: fingerprintFile }),
      readinessTimeoutMs: 1_000,
    })
    await scenario.stop()
    fingerprints.push(await readFile(fingerprintFile, 'utf8'))
  }

  const fingerprintOf = (key) => createHash('sha256').update(key).digest('hex')
  for (const fingerprint of fingerprints) {
    assert.notEqual(fingerprint, fingerprintOf(inheritedKey))
    assert.notEqual(fingerprint, fingerprintOf(scenarioKey))
  }
  assert.notEqual(fingerprints[0], fingerprints[1])
  assert.equal(process.env[forecastKeyVariable], inheritedKey)
})
