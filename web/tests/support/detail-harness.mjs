// Owns the server side of a generated route detail proof: a fixture API, a
// real route page generation against it and the pinned Caddy serving that
// release with the route guard and error fragments. Importing this module
// starts nothing; each invocation owns its own work directory, listener and
// processes, and stopping releases all of them within a bound.
import { execFile, spawn } from 'node:child_process'
import { once } from 'node:events'
import { mkdtemp, readdir, readFile, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

const repository = resolve(dirname(fileURLToPath(import.meta.url)), '../../..')
const run = promisify(execFile)
const CADDY_READY_TIMEOUT_MS = 10_000
const CADDY_POLL_MS = 100
const SHUTDOWN_TIMEOUT_MS = 5_000

const defaultGenerator = { command: process.execPath, arguments: [join(repository, 'web/scripts/build-routes.mjs')] }

/**
 * Runs every cleanup in order, even after one fails, and rejects with an
 * AggregateError of all failures so none is hidden by an earlier one.
 */
export async function runCleanups(cleanups) {
  const failures = []
  for (const cleanup of cleanups) {
    try {
      await cleanup()
    } catch (error) {
      failures.push(error)
    }
  }
  if (failures.length > 0) {
    throw new AggregateError(failures, failures.map((failure) => failure.message).join('; '))
  }
}

async function listen(server) {
  await new Promise((resolveListen, rejectListen) => {
    server.once('error', rejectListen)
    server.listen(0, '127.0.0.1', () => {
      server.off('error', rejectListen)
      resolveListen()
    })
  })
  return `127.0.0.1:${server.address().port}`
}

async function closeServer(server) {
  server.closeAllConnections()
  await new Promise((resolveClose, rejectClose) => server.close((error) => (error ? rejectClose(error) : resolveClose())))
}

async function freeAddress() {
  const server = createServer()
  const address = await listen(server)
  await closeServer(server)
  return address
}

// Sends SIGTERM and escalates to SIGKILL once the bound passes; resolves only
// after the process has exited.
async function stopProcess(child, timeoutMs) {
  if (child.exitCode !== null || child.signalCode) {
    return
  }
  const exited = once(child, 'exit')
  if (!child.killed) child.kill('SIGTERM')
  let timer
  const graceful = await Promise.race([
    exited.then(() => true),
    new Promise((resolveTimeout) => { timer = setTimeout(() => resolveTimeout(false), timeoutMs) }),
  ])
  clearTimeout(timer)
  if (!graceful && child.exitCode === null && !child.signalCode) {
    child.kill('SIGKILL')
    await exited
  }
}

// Forecast data are live-only: no generated file may contain them.
async function assertNoForecastData(directory, sentinels) {
  for (const entry of await readdir(directory, { recursive: true, withFileTypes: true })) {
    if (!entry.isFile()) continue
    const content = await readFile(join(entry.parentPath, entry.name), 'utf8')
    const leaked = sentinels.find((sentinel) => content.includes(sentinel))
    if (leaked) throw new Error(`generated ${entry.name} contains forecast data ${leaked}`)
  }
}

async function generate({ generator, apiOrigin, output, signal, shutdownTimeoutMs }) {
  const execution = run(generator.command, [...generator.arguments, '--api-base', apiOrigin, '--output', output],
    { cwd: repository, maxBuffer: 64 * 1024 * 1024, signal })
  try {
    await execution
  } catch (error) {
    // execFile rejects on abort before the child exits. Keep its API and files
    // alive until graceful shutdown finishes, or force termination at the bound.
    try {
      await stopProcess(execution.child, shutdownTimeoutMs)
    } catch (cleanupFailure) {
      throw new AggregateError([error, cleanupFailure], `${error.message}; generator cleanup failed: ${cleanupFailure.message}`)
    }
    signal?.throwIfAborted()
    throw new Error(`route page generation failed: ${error.stderr?.trim() || error.message}`, { cause: error })
  }
}

async function resolveCaddy(signal) {
  const { stdout } = await run('go', ['tool', '-modfile=tools/caddy/go.mod', '-n', 'caddy'], { cwd: repository, signal })
  return { command: stdout.trim(), arguments: [] }
}

function caddyfile(site, apiAddress, release) {
  const fragment = (name) => join(repository, 'deploy/caddy', name)
  return `{\n\tadmin off\n\tauto_https off\n\tpersist_config off\n}\nimport ${fragment('route-guard.caddy')}\nimport ${fragment('route-errors.caddy')}\n
http://${site} {
	root * ${release}/public
	import saefora_route_guard ${apiAddress} ${release}/artifacts
	handle /api/* {
		reverse_proxy ${apiAddress}
	}
	handle {
		file_server
	}
	import saefora_route_errors ${release}/errors ${release}/public
}\n`
}

async function waitForCaddy(caddy, origin, signal) {
  const deadline = Date.now() + CADDY_READY_TIMEOUT_MS
  while (Date.now() < deadline) {
    signal?.throwIfAborted()
    if (caddy.startError) throw new Error('caddy could not start', { cause: caddy.startError })
    if (caddy.process.exitCode !== null || caddy.process.signalCode) {
      throw new Error(`caddy exited with status ${caddy.process.exitCode ?? caddy.process.signalCode} before serving`)
    }
    const probeSignal = signal ? AbortSignal.any([signal, AbortSignal.timeout(1_000)]) : AbortSignal.timeout(1_000)
    if (await fetch(origin, { signal: probeSignal }).then((answer) => answer.ok, () => false)) return
    await new Promise((resolveWait) => setTimeout(resolveWait, CADDY_POLL_MS))
  }
  throw new Error('caddy did not serve')
}

async function startCaddy({ caddy, work, apiAddress, release, signal, cleanups, shutdownTimeoutMs }) {
  const { command, arguments: prefix } = caddy ?? await resolveCaddy(signal)
  const site = await freeAddress()
  const config = join(work, 'Caddyfile')
  await writeFile(config, caddyfile(site, apiAddress, release))
  const owned = {
    process: spawn(command, [...prefix, 'run', '--config', config, '--adapter', 'caddyfile'],
      { env: { HOME: work, XDG_CONFIG_HOME: work, XDG_DATA_HOME: work }, stdio: 'ignore' }),
  }
  owned.process.once('error', (error) => { owned.startError = error })
  cleanups.unshift(() => stopProcess(owned.process, shutdownTimeoutMs))
  await waitForCaddy(owned, `http://${site}/`, signal)
  return `http://${site}`
}

/**
 * Starts a fixture API with `handleAPI`, generates the route release against
 * it, rejects any generated file containing one of `forecastSentinels`, calls
 * `onGenerated` and serves the release through Caddy. `generator` and `caddy`
 * default to the repository's route generation and pinned Caddy.
 *
 * Aborting `signal` or any startup failure releases everything already owned
 * before rejecting; the rejection carries the removed `work` directory.
 * `stop()` is idempotent and awaits API, Caddy and directory release, killing
 * Caddy after `shutdownTimeoutMs`; it rejects with every cleanup failure.
 */
export async function startDetailHarness({
  handleAPI,
  onGenerated = () => {},
  forecastSentinels,
  signal,
  generator = defaultGenerator,
  caddy,
  shutdownTimeoutMs = SHUTDOWN_TIMEOUT_MS,
}) {
  const work = await mkdtemp(join(tmpdir(), 'saefora-detail-harness-'))
  const cleanups = [() => rm(work, { recursive: true, force: true })]
  try {
    signal?.throwIfAborted()
    const api = createServer(handleAPI)
    const apiAddress = await listen(api)
    cleanups.unshift(() => closeServer(api))
    const pages = join(work, 'pages')
    await generate({ generator, apiOrigin: `http://${apiAddress}`, output: pages, signal, shutdownTimeoutMs })
    await assertNoForecastData(pages, forecastSentinels)
    onGenerated()
    const release = join(pages, 'current')
    const origin = await startCaddy({ caddy, work, apiAddress, release, signal, cleanups, shutdownTimeoutMs })
    let stopping
    return {
      origin,
      apiOrigin: `http://${apiAddress}`,
      release,
      work,
      stop: () => (stopping ??= runCleanups(cleanups)),
    }
  } catch (error) {
    let rejection = error
    try {
      await runCleanups(cleanups)
    } catch (cleanupFailure) {
      rejection = new AggregateError([error, cleanupFailure], `${error.message}; cleanup failed: ${cleanupFailure.message}`)
    }
    rejection.work = work
    throw rejection
  }
}
