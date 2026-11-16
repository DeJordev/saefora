import assert from 'node:assert/strict'
import { mkdir, mkdtemp, readFile, realpath, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

import { executeLocationSmokeOwner, runLocationOwnerProcess } from './location-smoke-owner.mjs'

// A stand-in owner that prints its pid, then either restores a marker on
// SIGTERM (cooperative) or ignores it. The runner is interrupted as soon as
// the pid is known, so each test can prove what happened to that process.
async function interruptedOwner(t, cooperative) {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-location-cancel-'))
  t.after(() => rm(directory, { recursive: true, force: true }))
  const marker = join(directory, 'cleaned')
  const controller = new AbortController()
  let pid
  t.after(() => {
    if (!Number.isSafeInteger(pid)) return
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
    setTimeout(() => console.log(process.pid), 20);
  `
  let received = ''
  const backstop = setTimeout(() => controller.abort(), 2000)
  t.after(() => clearTimeout(backstop))
  const run = runLocationOwnerProcess({
    command: process.execPath, args: ['-e', program, marker], signal: controller.signal, stopDelayMs: 150,
    output: { write(text) {
      received += text
      const line = pid === undefined && received.split('\n').slice(0, -1).find((l) => /^\d+$/.test(l))
      if (line) { pid = Number(line); controller.abort() }
    } },
  })
  return {
    run, marker,
    get pid() {
      assert.ok(Number.isSafeInteger(pid), `owner printed no pid line; received ${JSON.stringify(received)}`)
      return pid
    },
  }
}

test('interruption waits for the location owner to finish its cleanup and still fails', { timeout: 5000 }, async (t) => {
  const owner = await interruptedOwner(t, true)
  await assert.rejects(owner.run, /location owner interrupted/i)
  assert.equal(await readFile(owner.marker, 'utf8'), 'restored')
  assert.throws(() => process.kill(owner.pid, 0), { code: 'ESRCH' })
})

test('an unresponsive location owner is reaped and reports cleanup as unconfirmed', { timeout: 5000 }, async (t) => {
  const owner = await interruptedOwner(t, false)
  await assert.rejects(owner.run, /forced.*cleanup.*unconfirmed/i)
  assert.throws(() => process.kill(owner.pid, 0), { code: 'ESRCH' })
})

test('an already interrupted run never starts the location owner', async () => {
  const controller = new AbortController()
  controller.abort()
  await assert.rejects(runLocationOwnerProcess({ command: '/does-not-exist', args: [], signal: controller.signal }), /abort/i)
})

test('an abrupt location owner exit reports cleanup as unconfirmed', async () => {
  await assert.rejects(runLocationOwnerProcess({
    command: process.execPath, args: ['-e', 'process.exit(2)'], output: { write() {} },
  }), /exited unsuccessfully \(2\).*cleanup.*unconfirmed/i)
})

test('location owner output beyond its bound stops the owner and fails', { timeout: 5000 }, async () => {
  const flood = "const c = 'x'.repeat(1 << 20); const w = () => process.stdout.write(c, w); w()"
  await assert.rejects(runLocationOwnerProcess({
    command: process.execPath, args: ['-e', flood], output: { write() {} }, stopDelayMs: 150, outputLimit: 4 << 20,
  }), /output bound/i)
})

test('the output bound counts bytes across stdout and stderr', async (t) => {
  for (const [name, program] of [
    ['stderr', "process.stderr.write('x'.repeat(4096))"],
    ['combined streams', "process.stdout.write('x'.repeat(48)); process.stderr.write('y'.repeat(48))"],
    ['UTF-8 bytes', "process.stdout.write('é'.repeat(48))"],
  ]) {
    await t.test(name, async () => {
      let forwarded = 0
      await assert.rejects(runLocationOwnerProcess({
        command: process.execPath, args: ['-e', program], outputLimit: 64,
        output: { write(data) { forwarded += Buffer.byteLength(data) } },
      }), /output bound/i)
      assert.ok(forwarded <= 64, `forwarded ${forwarded} bytes beyond the bound`)
    })
  }
})

test('a successful location owner returns its stdout', async () => {
  const result = await runLocationOwnerProcess({
    command: process.execPath, args: ['-e', "console.log('--- PASS: owner')"], output: { write() {} },
  })
  assert.equal(result.stdout, '--- PASS: owner\n')
})

test('the owner is compiled from the app package and run there alone, beyond its work and cleanup budgets', async (t) => {
  const repository = await mkdtemp(join(tmpdir(), 'saefora-location-owner-'))
  t.after(() => rm(repository, { recursive: true, force: true }))
  await mkdir(join(repository, 'internal/platform/app'), { recursive: true })
  const compiled = []
  let binary
  const result = await executeLocationSmokeOwner({
    repository, env: { PATH: process.env.PATH, DATABASE_URL: 'postgres://local' }, output: { write() {} },
    execute: async (command, args, options) => {
      compiled.push({ command, args, cwd: options.cwd, database: options.env.DATABASE_URL })
      binary = args[args.indexOf('-o') + 1]
      await writeFile(binary, '#!/usr/bin/env node\nconsole.log(JSON.stringify({ args: process.argv.slice(2), cwd: process.cwd() }))\n', { mode: 0o700 })
    },
  })
  assert.deepEqual(compiled, [{
    command: 'go', args: ['test', '-c', '-tags=integration', '-o', binary, './internal/platform/app'],
    cwd: repository, database: 'postgres://local',
  }])
  const run = JSON.parse(result.stdout)
  assert.deepEqual(run.args, ['-test.v', '-test.count=1', '-test.timeout=12m', '-test.run=^TestLocationExperienceBrowserSmoke$'])
  assert.equal(await realpath(run.cwd), await realpath(join(repository, 'internal/platform/app')))
  await assert.rejects(readFile(binary), { code: 'ENOENT' })
})

test('interruption during compilation never runs the location owner', async (t) => {
  const repository = await mkdtemp(join(tmpdir(), 'saefora-location-owner-'))
  t.after(() => rm(repository, { recursive: true, force: true }))
  const controller = new AbortController()
  const ran = join(repository, 'owner-ran')
  await assert.rejects(executeLocationSmokeOwner({
    repository, env: {}, signal: controller.signal, output: { write() {} },
    execute: async (command, args) => {
      await writeFile(args[args.indexOf('-o') + 1], `#!/bin/sh\ntouch ${ran}\n`, { mode: 0o700 })
      controller.abort()
    },
  }), /abort/i)
  await assert.rejects(readFile(ran), { code: 'ENOENT' })
})
