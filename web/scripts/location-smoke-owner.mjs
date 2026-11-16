// The location smoke's Go owner reserves the shared database, owns an
// observed run and starts Caddy and the browser runner. Run its compiled test
// binary directly so cancellation reaches the owner itself, and wait for its
// cleanup before returning; stopping only a `go test` wrapper would orphan it.
import { spawn } from 'node:child_process'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const ownerOutputLimit = 16 * 1024 * 1024

/**
 * Runs one owner process and resolves with its stdout after a clean exit.
 * Aborting `signal` sends SIGTERM and waits for the owner's own cleanup; after
 * `stopDelayMs` its process group is killed. Any interruption, forced stop,
 * combined stdout/stderr beyond `outputLimit` bytes or nonzero exit rejects, because only the owner
 * can confirm that its database and processes were released.
 */
export async function runLocationOwnerProcess({ command, args, cwd, env, signal, output = process.stdout, stopDelayMs = 30_000, outputLimit = ownerOutputLimit }) {
  signal?.throwIfAborted()
  const child = spawn(command, args, { cwd, env, detached: true, stdio: ['ignore', 'pipe', 'pipe'] })
  let stdout = ''
  let outputBytes = 0
  let overflow = false
  let forced = false
  let timer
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
  const receive = (data, stream) => {
    if (overflow) return
    outputBytes += data.length
    if (outputBytes > outputLimit) {
      overflow = true
      stdout = ''
      interrupt()
      return
    }
    const text = data.toString()
    if (stream === 'stdout') stdout += text
    output.write(text)
  }
  child.stdout.on('data', (data) => receive(data, 'stdout'))
  child.stderr.on('data', (data) => receive(data, 'stderr'))
  try {
    const code = await new Promise((resolve, reject) => {
      child.once('error', reject)
      child.once('close', resolve)
    })
    if (forced) throw new Error('Location owner forced to stop; cleanup of its database and processes is unconfirmed.')
    if (signal?.aborted) throw new Error('Location owner interrupted; it exited after its own cleanup, inspect its diagnostics.')
    if (overflow) throw new Error(`Location owner exceeded its ${outputLimit}-byte output bound; inspect its cleanup diagnostics.`)
    if (code !== 0) throw new Error(`Location owner exited unsuccessfully (${code}); cleanup is unconfirmed by the runner, inspect owner diagnostics.`)
    return { stdout }
  } finally {
    clearTimeout(timer)
    signal?.removeEventListener('abort', interrupt)
  }
}

/**
 * Compiles the integration-tagged app package into an owned temporary binary
 * and runs only the real location browser smoke from the package directory,
 * where its relative paths to the generated site resolve. The binary is
 * removed afterwards, whatever the outcome.
 */
export async function executeLocationSmokeOwner({ execute, repository, env, signal, output }) {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-location-owner-'))
  try {
    const binary = join(directory, 'location-smoke.test')
    await execute('go', ['test', '-c', '-tags=integration', '-o', binary, './internal/platform/app'], { cwd: repository, env, signal })
    // Ten minutes of owner work, then margin for browser interruption and cleanup.
    return await runLocationOwnerProcess({
      command: binary, args: ['-test.v', '-test.count=1', '-test.timeout=12m', '-test.run=^TestLocationExperienceBrowserSmoke$'],
      cwd: join(repository, 'internal/platform/app'), env, signal, output,
    })
  } finally {
    await rm(directory, { recursive: true, force: true })
  }
}
