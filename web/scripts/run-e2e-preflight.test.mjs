import { execFile } from 'node:child_process'
import assert from 'node:assert/strict'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { runE2E } from './run-e2e.mjs'

const executeFile = promisify(execFile)
const webDirectory = resolve(fileURLToPath(new URL('..', import.meta.url)))

async function createStaticArtifact() {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-e2e-preflight-'))
  await writeFile(join(directory, 'index.html'), '<h1>Static route</h1>')
  return directory
}

test('fails before building or starting a process when static output is absent', async (t) => {
  const missingDirectory = await mkdtemp(join(tmpdir(), 'saefora-missing-static-'))
  await rm(missingDirectory, { recursive: true })
  t.after(() => rm(missingDirectory, { recursive: true, force: true }))

  await assert.rejects(
    runE2E({
      staticDirectory: missingDirectory,
      databaseURL: 'postgres://saefora:unused@127.0.0.1:5432/saefora?sslmode=disable',
      buildAPI: async () => assert.fail('the API must not build before static output is checked'),
    }),
    new RegExp(`Static output is missing: ${missingDirectory}`),
  )
})

test('fails before building or starting a process when the static index is absent', async (t) => {
  const incompleteDirectory = await mkdtemp(join(tmpdir(), 'saefora-incomplete-static-'))
  t.after(() => rm(incompleteDirectory, { recursive: true, force: true }))

  await assert.rejects(
    runE2E({
      staticDirectory: incompleteDirectory,
      databaseURL: 'postgres://saefora:unused@127.0.0.1:5432/saefora?sslmode=disable',
      buildAPI: async () => assert.fail('the API must not build before the static index is checked'),
    }),
    new RegExp(`Static output is missing: ${join(incompleteDirectory, 'index.html')}`),
  )
})

test('requires the documented prepared database before building an API process', async (t) => {
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  await assert.rejects(
    runE2E({
      staticDirectory,
      databaseURL: '',
      buildAPI: async () => assert.fail('the API must not build without the database prerequisite'),
    }),
    /DATABASE_URL is required\. Run make dev-db && make migrate/,
  )
})

test('keeps the prepared database a prerequisite of the default run, including its location pass', async (t) => {
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  await assert.rejects(
    runE2E({
      staticDirectory,
      databaseURL: '',
      playwrightArguments: ['--grep', 'gl'],
      buildAPI: async () => assert.fail('the API must not build without the database prerequisite'),
      runLocation: async () => assert.fail('the location pass must not start without the database prerequisite'),
    }),
    /DATABASE_URL is required/,
  )
})

test('keeps every Go smoke owner of a default run, including location, behind the prepared database', async (t) => {
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))
  const noOwner = async () => assert.fail('no Go smoke owner may start without the database prerequisite')

  await assert.rejects(
    runE2E({
      staticDirectory,
      databaseURL: '',
      playwrightArguments: [],
      buildAPI: async () => assert.fail('the API must not build without the database prerequisite'),
      dispatchSmoke: noOwner,
      dispatchDetailSmoke: noOwner,
      dispatchLocationSmoke: noOwner,
    }),
    /DATABASE_URL is required/,
  )
})

test('rejects a non-loopback database before building or starting processes', async (t) => {
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  await assert.rejects(
    runE2E({
      staticDirectory,
      databaseURL: 'postgres://saefora:development-only@database.example:5432/saefora?sslmode=disable',
      verifyBrowser: async () => assert.fail('Chromium must not be checked for an unsafe database URL'),
      buildAPI: async () => assert.fail('the API must not build for an unsafe database URL'),
      startScenario: async () => assert.fail('a scenario must not start for an unsafe database URL'),
    }),
    /DATABASE_URL must use a loopback host/,
  )
})

test('rejects a non-PostgreSQL loopback URL before building or starting processes', async (t) => {
  const staticDirectory = await createStaticArtifact()
  t.after(() => rm(staticDirectory, { recursive: true, force: true }))

  await assert.rejects(
    runE2E({
      staticDirectory,
      databaseURL: 'https://127.0.0.1:5432/saefora',
      verifyBrowser: async () => assert.fail('Chromium must not be checked for a non-PostgreSQL URL'),
      buildAPI: async () => assert.fail('the API must not build for a non-PostgreSQL URL'),
    }),
    /DATABASE_URL must be a valid PostgreSQL URL/,
  )
})

test('rejects an unrecognized scenario instead of skipping every browser assertion', async () => {
  const playwrightCLI = new URL('../node_modules/@playwright/test/cli.js', import.meta.url).pathname

  await assert.rejects(
    executeFile(process.execPath, [playwrightCLI, 'test'], {
      cwd: webDirectory,
      env: { ...process.env, E2E_SCENARIO: 'redy', E2E_BASE_URL: 'http://127.0.0.1:41234' },
    }),
    (error) => {
      assert.match(error.stderr, /E2E_SCENARIO must be one of: ready, unavailable/)
      return true
    },
  )
})

test('rejects a browser run that was given no managed origin', async () => {
  const playwrightCLI = new URL('../node_modules/@playwright/test/cli.js', import.meta.url).pathname
  const { E2E_BASE_URL: _unset, ...environmentWithoutOrigin } = process.env

  await assert.rejects(
    executeFile(process.execPath, [playwrightCLI, 'test'], {
      cwd: webDirectory,
      env: { ...environmentWithoutOrigin, E2E_SCENARIO: 'ready' },
    }),
    (error) => {
      assert.match(error.stderr, /E2E_BASE_URL must name the managed loopback origin/)
      return true
    },
  )
})
