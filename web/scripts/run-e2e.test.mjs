import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

import { runE2E } from './run-e2e.mjs'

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

test('requires the documented prepared database before building an API process', async () => {
  await assert.rejects(
    runE2E({
      staticDirectory: process.cwd(),
      databaseURL: '',
      buildAPI: async () => assert.fail('the API must not build without the database prerequisite'),
    }),
    /DATABASE_URL is required\. Run make dev-db && make migrate/,
  )
})
