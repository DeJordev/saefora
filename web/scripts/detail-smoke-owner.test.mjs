import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

import { executeDetailSmokeOwner, runDetailOwnerProcess } from './detail-smoke-owner.mjs'

async function cancellationFixture(t, cooperative) {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-detail-cancel-'))
  t.after(() => rm(directory, { recursive: true, force: true }))
  const marker = join(directory, 'cleaned')
  const controller = new AbortController()
  let pid
  t.after(() => {
    if (pid === undefined) return
    try { process.kill(pid, 'SIGKILL') } catch (error) {
      if (error.code !== 'ESRCH') throw error
    }
  })
  const program = `
    const fs = require('node:fs');
    process.on('SIGTERM', () => {
      if (${cooperative}) setTimeout(() => {
        fs.writeFileSync(process.argv[1], 'restored'); process.exit(0);
      }, 40);
    });
    setInterval(() => {}, 1000);
    console.log(process.pid);
  `
  const run = runDetailOwnerProcess({
    command: process.execPath, args: ['-e', program, marker], signal: controller.signal,
    stopDelayMs: 150,
    output: { write(text) {
      if (pid === undefined) { pid = Number(text.trim()); controller.abort() }
    } },
  })
  return { run, marker, get pid() { return pid } }
}

test('interruption waits for the detail owner to finish cooperative cleanup', { timeout: 5000 }, async (t) => {
  const fixture = await cancellationFixture(t, true)
  await assert.rejects(fixture.run, /interrupted after it exited/i)
  assert.equal(await readFile(fixture.marker, 'utf8'), 'restored')
  assert.throws(() => process.kill(fixture.pid, 0), { code: 'ESRCH' })
})

test('an unresponsive detail owner is reaped and reports cleanup as unconfirmed', { timeout: 5000 }, async (t) => {
  const fixture = await cancellationFixture(t, false)
  await assert.rejects(fixture.run, /forced.*cleanup.*unconfirmed/i)
  assert.throws(() => process.kill(fixture.pid, 0), { code: 'ESRCH' })
})

test('an already interrupted run never starts the owner', async () => {
  const controller = new AbortController()
  controller.abort()
  await assert.rejects(runDetailOwnerProcess({ command: '/does-not-exist', args: [], signal: controller.signal }), /abort/i)
})


test('the compiled detail owner gets a hard timeout beyond work and cleanup budgets', async (t) => {
  const cwd = await mkdtemp(join(tmpdir(), 'saefora-owner-timeout-'))
  t.after(() => rm(cwd, { recursive: true, force: true }))
  let binary
  const result = await executeDetailSmokeOwner({
    cwd, env: process.env, output: { write() {} },
    execute: async (command, args) => {
      assert.equal(command, 'go')
      binary = args[args.indexOf('-o') + 1]
      await writeFile(binary, '#!/usr/bin/env node\nconsole.log(JSON.stringify(process.argv.slice(2)))\n', { mode: 0o700 })
    },
  })
  const args = JSON.parse(result.stdout)
  assert.ok(args.includes('-test.timeout=12m'), 'ten minutes of work need separate time for browser and fixture cleanup')
  assert.ok(args.includes('-test.run=^TestRouteExperienceDetailBrowserSmoke$'))
  await assert.rejects(readFile(binary), { code: 'ENOENT' })
})

test('an abrupt owner exit reports fixture cleanup as unconfirmed', async () => {
  await assert.rejects(runDetailOwnerProcess({
    command: process.execPath, args: ['-e', 'process.exit(2)'], output: { write() {} },
  }), /cleanup.*unconfirmed/i)
})
