import assert from 'node:assert/strict'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

import {
  readExecutionReport,
  requiredInventory,
  verifyFocusedRun,
  verifyScenarioReport,
} from './e2e-execution.mjs'

const inventory = {
  ready: ['chromium › a.spec.ts › ready: one', 'chromium › a.spec.ts › group › ready: two'],
  unavailable: ['chromium › a.spec.ts › unavailable: three'],
}

// Builds a Playwright JSON report whose tests carry the given identities; each
// identity is "project › file › ...describes › title".
function report(entries, errors = []) {
  const files = new Map()
  for (const entry of entries) {
    const [projectName, file, ...titles] = entry.identity.split(' › ')
    const title = titles.pop()
    let suite = files.get(file)
    if (!suite) {
      suite = { title: file, file, specs: [], suites: [] }
      files.set(file, suite)
    }
    for (const describe of titles) {
      let child = suite.suites.find((candidate) => candidate.title === describe)
      if (!child) {
        child = { title: describe, file, specs: [], suites: [] }
        suite.suites.push(child)
      }
      suite = child
    }
    suite.specs.push({
      title,
      file,
      tests: [{
        projectName,
        expectedStatus: entry.expectedStatus ?? 'passed',
        status: entry.status ?? 'expected',
        results: entry.results ?? [{ status: 'passed' }],
      }],
    })
  }
  return { suites: [...files.values()], errors }
}

const passed = (identity) => ({ identity })

test('accepts a full scenario run that executed exactly its required identities', () => {
  const result = verifyScenarioReport({
    scenario: 'ready',
    report: report(inventory.ready.map(passed)),
    mode: 'full',
    inventory,
  })

  assert.equal(result.executed, 2)
})

test('rejects a full run that misses a required identity', () => {
  assert.throws(
    () => verifyScenarioReport({ scenario: 'ready', report: report([passed(inventory.ready[0])]), mode: 'full', inventory }),
    /ready.*missing.*group › ready: two/s,
  )
})

test('rejects a full run that executed an identity outside the inventory', () => {
  assert.throws(
    () => verifyScenarioReport({
      scenario: 'unavailable',
      report: report([...inventory.unavailable.map(passed), passed('chromium › a.spec.ts › unavailable: extra')]),
      mode: 'full',
      inventory,
    }),
    /unavailable.*unexpected.*unavailable: extra/s,
  )
})

test('rejects a duplicated identity', () => {
  assert.throws(
    () => verifyScenarioReport({
      scenario: 'unavailable',
      report: report([...inventory.unavailable, ...inventory.unavailable].map(passed)),
      mode: 'full',
      inventory,
    }),
    /duplicate.*unavailable: three/s,
  )
})

test('rejects skipped, failed, interrupted and timed out results by identity', () => {
  const cases = [
    { status: 'skipped', results: [{ status: 'skipped' }] },
    { status: 'unexpected', results: [{ status: 'failed' }] },
    { status: 'unexpected', results: [{ status: 'interrupted' }] },
    { status: 'unexpected', results: [{ status: 'timedOut' }] },
    { status: 'skipped', results: [] },
  ]
  for (const failure of cases) {
    assert.throws(
      () => verifyScenarioReport({
        scenario: 'unavailable',
        report: report([{ identity: inventory.unavailable[0], ...failure }]),
        mode: 'full',
        inventory,
      }),
      /unavailable.*did not pass.*unavailable: three/s,
      JSON.stringify(failure),
    )
  }
})

test('rejects a retried test even when its last attempt passed', () => {
  assert.throws(
    () => verifyScenarioReport({
      scenario: 'unavailable',
      report: report([{
        identity: inventory.unavailable[0],
        status: 'flaky',
        results: [{ status: 'failed' }, { status: 'passed' }],
      }]),
      mode: 'full',
      inventory,
    }),
    /did not pass.*unavailable: three/s,
  )
})

test('rejects a test expected to fail', () => {
  assert.throws(
    () => verifyScenarioReport({
      scenario: 'unavailable',
      report: report([{ identity: inventory.unavailable[0], expectedStatus: 'failed', results: [{ status: 'failed' }] }]),
      mode: 'full',
      inventory,
    }),
    /did not pass/,
  )
})

test('rejects an empty full run', () => {
  assert.throws(
    () => verifyScenarioReport({ scenario: 'ready', report: report([]), mode: 'full', inventory }),
    /ready.*executed no browser tests/s,
  )
})

test('rejects global report errors such as a configuration failure', () => {
  assert.throws(
    () => verifyScenarioReport({
      scenario: 'ready',
      report: report(inventory.ready.map(passed), [{ message: 'E2E_SCENARIO must be one of' }]),
      mode: 'full',
      inventory,
    }),
    /ready.*E2E_SCENARIO must be one of/s,
  )
})

test('rejects a scenario the inventory does not name', () => {
  assert.throws(
    () => verifyScenarioReport({ scenario: 'redy', report: report([]), mode: 'full', inventory }),
    /Unsupported E2E scenario "redy"/,
  )
})

test('accepts a focused run that executed a passing subset, including none', () => {
  assert.equal(
    verifyScenarioReport({ scenario: 'ready', report: report([passed(inventory.ready[1])]), mode: 'focused', inventory }).executed,
    1,
  )
  assert.equal(verifyScenarioReport({ scenario: 'unavailable', report: report([]), mode: 'focused', inventory }).executed, 0)
})

test('still rejects failures and unknown identities in a focused run', () => {
  assert.throws(
    () => verifyScenarioReport({
      scenario: 'ready',
      report: report([{ identity: inventory.ready[0], status: 'unexpected', results: [{ status: 'failed' }] }]),
      mode: 'focused',
      inventory,
    }),
    /did not pass/,
  )
  assert.throws(
    () => verifyScenarioReport({ scenario: 'ready', report: report([passed('chromium › b.spec.ts › x')]), mode: 'focused', inventory }),
    /unexpected/,
  )
})

test('rejects a focused run with no executed test across scenarios', () => {
  assert.throws(() => verifyFocusedRun({ ready: 0, unavailable: 0 }), /Focused browser run executed no tests/)
  assert.doesNotThrow(() => verifyFocusedRun({ ready: 0, unavailable: 1 }))
})

test('reads a written report and names the scenario when it is missing or malformed', async (t) => {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-e2e-report-'))
  t.after(() => rm(directory, { recursive: true, force: true }))
  const path = join(directory, 'report.json')

  await assert.rejects(readExecutionReport({ scenario: 'ready', path }), /ready.*no Playwright JSON report/s)

  await writeFile(path, '{ not json')
  await assert.rejects(readExecutionReport({ scenario: 'ready', path }), /ready.*malformed/s)

  await writeFile(path, JSON.stringify(report([])))
  assert.deepEqual((await readExecutionReport({ scenario: 'ready', path })).suites, [])
})

test('the required inventory is explicit, duplicate-free and covers both locales', () => {
  assert.deepEqual(Object.keys(requiredInventory), ['ready', 'unavailable', 'smoke', 'detail-ready', 'detail-smoke'])
  for (const identities of Object.values(requiredInventory)) {
    assert.equal(new Set(identities).size, identities.length)
    assert.ok(identities.some((identity) => /: \/(rutas\/)? /.test(identity)))
    assert.ok(identities.some((identity) => /: \/es\/(rutas\/)? /.test(identity)))
  }
})

test('every detail case runs in both locales at desktop and 320 px', () => {
  const cases = new Map()
  for (const identity of requiredInventory['detail-ready']) {
    const [, , viewport, title] = identity.split(' › ')
    const [, locale, behaviour] = /^detail-ready: (\/rutas\/|\/es\/rutas\/) (.+)$/.exec(title)
    cases.set(behaviour, [...(cases.get(behaviour) ?? []), `${viewport} ${locale}`])
  }
  assert.ok(cases.size > 0)
  for (const [behaviour, cells] of cases) {
    assert.deepEqual(cells.toSorted(), ['320 px /es/rutas/', '320 px /rutas/', 'desktop /es/rutas/', 'desktop /rutas/'], behaviour)
  }
})

test('the real detail smoke is one desktop manual and synced walkthrough per locale', () => {
  const cells = requiredInventory['detail-smoke'].map((identity) => identity.split(' › '))
  assert.deepEqual(new Set(cells.map(([, file, viewport]) => `${file} › ${viewport}`)), new Set(['route-detail-smoke.spec.ts › desktop']))
  assert.deepEqual(cells.map(([, , , title]) => /^detail-smoke: (\S+ \S+ the owned \S+)/.exec(title)?.[1]), [
    '/rutas/ selects the owned route',
    '/rutas/ reads the owned synced',
    '/es/rutas/ selects the owned route',
    '/es/rutas/ reads the owned synced',
  ])
})
