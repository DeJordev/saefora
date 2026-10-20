// The detail smoke mutates a shared archive pointer. Run its test binary
// directly so cancellation reaches the owner and wait for its cleanup before
// returning; killing only the `go test` wrapper would orphan that owner.
import { spawn } from 'node:child_process'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

/** Runs a detail owner, awaiting exit after cooperative interruption or a bounded forced stop. */
export async function runDetailOwnerProcess({ command, args, cwd, env, signal, output = process.stdout, stopDelayMs = 30_000 }) {
  signal?.throwIfAborted()
  const child = spawn(command, args, { cwd, env, detached: true, stdio: ['ignore', 'pipe', 'pipe'] })
  let stdout = ''
  let overflow = false
  let timer
  let forced = false
  const interrupt = () => {
    if (timer !== undefined) return
    child.kill('SIGTERM')
    timer = setTimeout(() => {
      forced = true
      try { process.kill(-child.pid, 'SIGKILL') } catch (error) {
        if (error.code !== 'ESRCH') child.kill('SIGKILL')
      }
    }, stopDelayMs)
  }
  signal?.addEventListener('abort', interrupt, { once: true })
  child.stdout.on('data', (data) => {
    if (overflow) return
    stdout += data.toString()
    if (stdout.length > 16 * 1024 * 1024) {
      overflow = true
      stdout = ''
      if (timer === undefined) interrupt()
    } else output.write(data.toString())
  })
  child.stderr.on('data', (data) => output.write(data.toString()))
  try {
    const code = await new Promise((resolve, reject) => {
      child.once('error', reject)
      child.once('close', resolve)
    })
    if (forced) throw new Error('Detail owner forced to stop; cleanup of its fixtures and processes is unconfirmed.')
    if (signal?.aborted) throw new Error('Detail owner interrupted after it exited; inspect its cleanup diagnostics.')
    if (overflow) throw new Error('Detail owner exceeded its 16 MiB output bound; inspect its cleanup diagnostics.')
    if (code !== 0) throw new Error(`Detail owner exited unsuccessfully (${code}); fixture cleanup is unconfirmed by the runner; inspect owner diagnostics.`)
    return { stdout }
  } finally {
    clearTimeout(timer)
    signal?.removeEventListener('abort', interrupt)
  }
}

/** Compiles and runs the single real detail smoke without a `go test` process between it and cancellation. */
export async function executeDetailSmokeOwner({ execute, cwd, env, signal, output }) {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-detail-owner-'))
  try {
    const binary = join(directory, 'detail-smoke.test')
    await execute('go', ['test', '-c', '-tags=integration', '-o', binary, './tests/integration/'], { cwd: join(cwd, '../..'), env, signal })
    // Ten minutes of owner work, then margin for browser interruption and fixture cleanup.
    return await runDetailOwnerProcess({
      command: binary, args: ['-test.v', '-test.count=1', '-test.timeout=12m', '-test.run=^TestRouteExperienceDetailBrowserSmoke$'],
      cwd, env, signal, output,
    })
  } finally {
    await rm(directory, { recursive: true, force: true })
  }
}
