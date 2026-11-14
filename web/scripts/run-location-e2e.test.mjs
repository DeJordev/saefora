import assert from 'node:assert/strict'
import { access, writeFile } from 'node:fs/promises'
import { dirname } from 'node:path'
import test from 'node:test'

import { locationInventory } from '../tests/support/location-browser-inventory.mjs'
import { runLocationE2E } from './run-location-e2e.mjs'

const identities = locationInventory.location
const quiet = { write: () => {} }
const ready = async () => {}

// A minimal Playwright JSON report with one suite per spec file; each test
// entry may override its outcome.
function report(entries) {
  const suites = new Map()
  for (const { identity, results = [{ status: 'passed' }], status = 'expected' } of entries) {
    const [projectName, file, ...titles] = identity.split(' › ')
    if (!suites.has(file)) suites.set(file, { title: file, specs: [], suites: [] })
    suites.get(file).specs.push({ title: titles.join(' › '), file, tests: [{ projectName, expectedStatus: 'passed', status, results }] })
  }
  return JSON.stringify({ suites: [...suites.values()], errors: [] })
}

const passing = (list) => report(list.map((identity) => ({ identity })))

function ownerDouble({ origin = 'http://127.0.0.1:41000', unexpected = [], stopFailure } = {}) {
  const double = { started: [], stopped: 0 }
  double.start = async (options) => {
    double.started.push(options)
    return {
      origin,
      unexpectedAPIRequests: () => unexpected,
      stop: async () => {
        double.stopped += 1
        if (stopFailure) throw stopFailure
      },
    }
  }
  return double
}

// Writes `text` as the report unless it is null, then runs `after`.
function playwrightDouble(text = passing(identities), after = async () => {}) {
  const calls = []
  const run = async (options) => {
    calls.push(options)
    if (text !== null) await writeFile(options.reportPath, text)
    await after(options)
  }
  return { calls, run }
}

function run(options) {
  return runLocationE2E({ playwrightArguments: [], verifyBrowser: ready, output: quiet, ...options })
}

const exists = (path) => access(path).then(() => true, () => false)

test('runs every registered identity against the owned static origin', async () => {
  const owner = ownerDouble()
  const playwright = playwrightDouble()
  const controller = new AbortController()
  const summary = await run({ startOwner: owner.start, runPlaywright: playwright.run, signal: controller.signal })

  assert.equal(summary, `Location browser run verified: location ${identities.length} tests.`)
  assert.equal(owner.started.length, 1)
  assert.equal(owner.started[0].signal, controller.signal)
  assert.match(owner.started[0].staticDirectory, /web\/\.output\/public$/)
  assert.equal(owner.stopped, 1)
  const [call] = playwright.calls
  assert.equal(call.origin, 'http://127.0.0.1:41000')
  assert.equal(call.scenario, 'location')
  assert.equal(call.mode, 'full')
  assert.equal(call.signal, controller.signal)
  assert.deepEqual(call.playwrightArguments, ['--config', 'playwright.location.config.ts'])
  assert.match(dirname(call.reportPath), /saefora-location-e2e-/)
  assert.equal(await exists(dirname(call.reportPath)), false, 'the private report directory is removed')
})

// The retained LE-28 fixture proofs are a known subset whatever else the
// inventory registers, so a focused report can name them explicitly.
const glFixtureProofs = [
  'chromium › location-fixtures.spec.ts › desktop › gl: /localizacions/ confirms a scripted coordinate and loads only local cartography',
  'chromium › location-fixtures.spec.ts › 375 px › gl: /localizacions/ confirms a scripted coordinate and loads only local cartography',
]

test('a filtered run is focused, forwards its filters and is never acceptance', async () => {
  const playwright = playwrightDouble(passing(glFixtureProofs))
  const owner = ownerDouble()
  const summary = await run({ playwrightArguments: ['--grep', 'gl'], startOwner: owner.start, runPlaywright: playwright.run })

  assert.equal(summary, 'Focused location browser run: 2 tests executed. This is not full browser acceptance.')
  assert.equal(playwright.calls[0].mode, 'focused')
  assert.deepEqual(playwright.calls[0].playwrightArguments, ['--config', 'playwright.location.config.ts', '--grep', 'gl'])
  assert.equal(owner.stopped, 1)
})

// Synthetic identities beyond the real inventory prove that acceptance follows
// whatever list is registered rather than a fixed size.
const enlarged = {
  location: [
    ...identities,
    'chromium › location-synthetic.spec.ts › desktop › gl: a later registered identity',
    'chromium › location-synthetic.spec.ts › 375 px › es: another later registered identity',
  ],
}

test('a full run accepts an enlarged registered inventory only when all of it passes', async () => {
  const expected = identities.length + 2
  const summary = await run({ inventory: enlarged, startOwner: ownerDouble().start, runPlaywright: playwrightDouble(passing(enlarged.location)).run })
  assert.equal(summary, `Location browser run verified: location ${expected} tests.`)

  const owner = ownerDouble()
  await assert.rejects(
    run({ inventory: enlarged, startOwner: owner.start, runPlaywright: playwrightDouble(passing(identities)).run }),
    /missing identities[\s\S]*a later registered identity/,
  )
  assert.equal(owner.stopped, 1)
})

const rejectedReports = [
  ['a missing report', null, /produced no Playwright JSON report/],
  ['a malformed report', '{', /malformed Playwright JSON report/],
  ['an empty full run', passing([]), /executed no browser tests/],
  ['a missing identity', passing(identities.slice(1)), /missing identities/],
  ['a duplicate identity', passing([...identities, identities[0]]), /duplicate identities/],
  ['an unexpected identity', passing([...identities, 'chromium › location-fixtures.spec.ts › desktop › gl: extra']), /unexpected identities/],
  ['a skipped test', report(identities.map((identity, index) => (index === 0 ? { identity, status: 'skipped', results: [{ status: 'skipped' }] } : { identity }))), /did not pass exactly once/],
  ['a retried test', report(identities.map((identity, index) => (index === 0 ? { identity, status: 'flaky', results: [{ status: 'failed' }, { status: 'passed' }] } : { identity }))), /did not pass exactly once/],
]

for (const [name, text, expected] of rejectedReports) {
  test(`rejects ${name} and still stops the owner`, async () => {
    const owner = ownerDouble()
    await assert.rejects(run({ startOwner: owner.start, runPlaywright: playwrightDouble(text).run }), expected)
    assert.equal(owner.stopped, 1)
  })
}

test('a focused run that executes nothing fails', async () => {
  const owner = ownerDouble()
  await assert.rejects(
    run({ playwrightArguments: ['--grep', 'nothing'], startOwner: owner.start, runPlaywright: playwrightDouble(passing([])).run }),
    /Focused browser run executed no tests/,
  )
  assert.equal(owner.stopped, 1)
})

for (const argument of ['--config=other.ts', '-c', '--reporter=dot', '--retries=2', '--repeat-each', '--pass-with-no-tests', '--list', '--shard=1/2', '--last-failed', '--only-changed']) {
  test(`rejects the Playwright argument ${argument} before starting anything`, async () => {
    const owner = ownerDouble()
    const playwright = playwrightDouble()
    await assert.rejects(run({ playwrightArguments: [argument], startOwner: owner.start, runPlaywright: playwright.run }), /cannot be overridden/)
    assert.equal(owner.started.length, 0)
    assert.equal(playwright.calls.length, 0)
  })
}

test('a missing browser fails before the owner starts', async () => {
  const owner = ownerDouble()
  const verifyBrowser = async () => { throw new Error('Chromium is unavailable. Run make bootstrap first.') }
  await assert.rejects(run({ verifyBrowser, startOwner: owner.start, runPlaywright: playwrightDouble().run }), /make bootstrap/)
  assert.equal(owner.started.length, 0)
})

test('rejects an owner origin outside loopback HTTP and stops the owner', async () => {
  const owner = ownerDouble({ origin: 'https://saefora.example' })
  const playwright = playwrightDouble()
  await assert.rejects(run({ startOwner: owner.start, runPlaywright: playwright.run }), /loopback HTTP origin/)
  assert.equal(playwright.calls.length, 0)
  assert.equal(owner.stopped, 1)
})

test('fails when an API request escaped the browser fixtures', async () => {
  const owner = ownerDouble({ unexpected: [{ method: 'POST', path: '/api/v1/location-evaluations' }] })
  await assert.rejects(run({ startOwner: owner.start, runPlaywright: playwrightDouble().run }), /escaped the browser fixtures:\n {2}POST \/api\/v1\/location-evaluations/)
  assert.equal(owner.stopped, 1)
})

test('fails when Playwright exits unsuccessfully although its report passes', async () => {
  const owner = ownerDouble()
  const playwright = playwrightDouble(passing(identities), async () => { throw new Error('exit 1') })
  await assert.rejects(run({ startOwner: owner.start, runPlaywright: playwright.run }), /exited unsuccessfully[\s\S]*exit 1/)
  assert.equal(owner.stopped, 1)
})

test('reports a cleanup failure alongside the browser failure', async () => {
  const owner = ownerDouble({ stopFailure: new Error('sink stuck') })
  const playwright = playwrightDouble(report([{ identity: identities[0], status: 'unexpected', results: [{ status: 'failed' }] }]))
  await assert.rejects(run({ startOwner: owner.start, runPlaywright: playwright.run }), (error) => {
    assert.ok(error instanceof AggregateError)
    assert.match(error.message, /did not satisfy the browser test inventory[\s\S]*cleanup failed: sink stuck/)
    return true
  })
})

test('a cleanup failure alone fails an otherwise verified run', async () => {
  const owner = ownerDouble({ stopFailure: new Error('sink stuck') })
  await assert.rejects(run({ startOwner: owner.start, runPlaywright: playwrightDouble().run }), /sink stuck/)
})

test('interruption during browser work stops the owner and reports the interruption', async () => {
  const owner = ownerDouble()
  const controller = new AbortController()
  let reportDirectory
  const playwright = playwrightDouble(null, async ({ signal, reportPath }) => {
    reportDirectory = dirname(reportPath)
    controller.abort()
    signal.throwIfAborted()
  })
  await assert.rejects(run({ startOwner: owner.start, runPlaywright: playwright.run, signal: controller.signal }), /location browser run was interrupted/)
  assert.equal(owner.stopped, 1)
  assert.equal(await exists(reportDirectory), false)
})

test('a run aborted before it starts acquires nothing', async () => {
  const owner = ownerDouble()
  const playwright = playwrightDouble()
  await assert.rejects(run({ startOwner: owner.start, runPlaywright: playwright.run, signal: AbortSignal.abort() }), /interrupted/)
  assert.equal(owner.started.length, 0)
  assert.equal(playwright.calls.length, 0)
})

for (const argument of ['--global-timeout=0', '--timeout=0', '--debug', '--ui', '--ui-host=127.0.0.1', '--ui-port=0', '-cother.config.ts']) {
  test(`rejects execution-policy override ${argument} before starting the owner`, async () => {
    const owner = ownerDouble()
    const playwright = playwrightDouble()
    await assert.rejects(run({ playwrightArguments: [argument], startOwner: owner.start, runPlaywright: playwright.run }), /cannot be overridden/)
    assert.equal(owner.started.length, 0)
    assert.equal(playwright.calls.length, 0)
  })
}

test('cancellation during owner cleanup cannot report a verified pass', async () => {
  const controller = new AbortController()
  const owner = ownerDouble()
  const startOwner = async (options) => {
    const started = await owner.start(options)
    return { ...started, stop: async () => { controller.abort(); await started.stop() } }
  }
  await assert.rejects(run({ startOwner, runPlaywright: playwrightDouble().run, signal: controller.signal }), /interrupted/)
  assert.equal(owner.stopped, 1)
})
