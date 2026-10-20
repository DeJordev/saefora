import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

import { runDetailOwnerProcess } from './detail-smoke-owner.mjs'

async function cancellationFixture(t, cooperative) {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-detail-cancel-'))
  t.after(() => rm(directory, { recursive: true, force: true }))
  const marker = join(directory, 'cleaned')
  const controller = new AbortController()
  let pid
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

test('interruption waits for the detail owner to finish cooperative cleanup', async (t) => {
  const fixture = await cancellationFixture(t, true)
  await assert.rejects(fixture.run, /interrupted after it exited/i)
  assert.equal(await readFile(fixture.marker, 'utf8'), 'restored')
  assert.throws(() => process.kill(fixture.pid, 0), { code: 'ESRCH' })
})

test('an unresponsive detail owner is reaped and reports cleanup as unconfirmed', async (t) => {
  const fixture = await cancellationFixture(t, false)
  await assert.rejects(fixture.run, /forced.*cleanup.*unconfirmed/i)
  assert.throws(() => process.kill(fixture.pid, 0), { code: 'ESRCH' })
})

test('an already interrupted run never starts the owner', async () => {
  const controller = new AbortController()
  controller.abort()
  await assert.rejects(runDetailOwnerProcess({ command: '/does-not-exist', args: [], signal: controller.signal }), /abort/i)
})
