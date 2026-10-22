import { spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { once } from 'node:events'
import { createServer } from 'node:net'

import { startStaticProxyServer } from './serve-e2e.mjs'

const readinessPath = '/api/v1/health/ready'
const readinessPollIntervalMs = 50
// The health contract bounds a readiness check to two seconds including database
// I/O, and PostGIS runs emulated on Apple Silicon by design. Aborting sooner
// would cancel a legitimate check and orphan it inside the API process.
const readinessRequestTimeoutMs = 2_500
const processShutdownTimeoutMs = 11_000
const signingKeyBytes = 32
const forecastKeyBytes = 16
// Kept apart from the synthetic value so the public-content guard, which
// rejects literal provider credential assignments, still sees none here.
const forecastKeyVariable = 'METEOSIX_API_KEY'

function delay(milliseconds) {
  return new Promise((resolveDelay) => setTimeout(resolveDelay, milliseconds))
}

async function reserveLoopbackPort() {
  const listener = createServer()
  await new Promise((resolveListen, rejectListen) => {
    listener.once('error', rejectListen)
    listener.listen(0, '127.0.0.1', () => {
      listener.off('error', rejectListen)
      resolveListen()
    })
  })
  const address = listener.address()
  if (!address || typeof address === 'string') {
    listener.close()
    throw new Error('Could not reserve a loopback port for the API process.')
  }
  await new Promise((resolveClose, rejectClose) => listener.close((error) => (error ? rejectClose(error) : resolveClose())))
  return address.port
}

function describeProcessExit(apiProcess) {
  if (apiProcess.signalCode) {
    return `was stopped by ${apiProcess.signalCode}`
  }
  if (apiProcess.exitCode !== null) {
    return `exited with status ${apiProcess.exitCode}`
  }
  return 'is still running'
}

async function stopOwnedProcess(apiProcess) {
  if (apiProcess.exitCode !== null || apiProcess.signalCode) {
    return
  }

  const exited = once(apiProcess, 'exit')
  apiProcess.kill('SIGTERM')
  const completed = await new Promise((resolveCompletion) => {
    const timeout = setTimeout(() => resolveCompletion(false), processShutdownTimeoutMs)
    void exited.then(() => {
      clearTimeout(timeout)
      resolveCompletion(true)
    })
  })
  if (completed || apiProcess.exitCode !== null || apiProcess.signalCode) {
    return
  }

  apiProcess.kill('SIGKILL')
  await exited
}

async function waitForReadiness({ name, origin, expectedStatus, apiProcess, startupError, timeoutMs }) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const processStartError = startupError()
    if (processStartError) {
      throw new Error(`API process for ${name} could not start.`, { cause: processStartError })
    }
    if (apiProcess.exitCode !== null || apiProcess.signalCode) {
      throw new Error(`API process for ${name} ${describeProcessExit(apiProcess)} before readiness.`)
    }

    try {
      const response = await fetch(`${origin}${readinessPath}`, {
        signal: AbortSignal.timeout(readinessRequestTimeoutMs),
      })
      if (response.status === expectedStatus) {
        return
      }
    } catch {
      // The process may still be binding its owned loopback listener.
    }
    await delay(readinessPollIntervalMs)
  }

  throw new Error(`API process for ${name} did not become ready with HTTP ${expectedStatus} within ${timeoutMs}ms.`)
}

/**
 * Starts an owned API process, waits for its contractual readiness state, and
 * presents it through the loopback static/proxy origin used by browser tests.
 *
 * Each process receives a freshly generated, disposable route publication
 * signing key that replaces any inherited value, so a developer's key never
 * reaches a test process and tokens never outlive the scenario. It likewise
 * receives a fresh synthetic MeteoSIX key that replaces both inherited and
 * scenario-supplied values, so a developer's credential never reaches it.
 *
 * When startup fails the owned process is stopped before the rejection, and the
 * rejected error carries its pid as `stoppedAPIPid` so a caller can verify that
 * nothing was orphaned.
 */
export async function startManagedScenario({
  name,
  staticDirectory,
  databaseURL,
  expectedStatus,
  api,
  readinessTimeoutMs,
}) {
  const apiPort = await reserveLoopbackPort()
  const apiOrigin = `http://127.0.0.1:${apiPort}`
  const apiProcess = spawn(api.command, api.arguments, {
    env: {
      ...process.env,
      ...api.environment,
      DATABASE_URL: databaseURL,
      ROUTE_PUBLICATION_TOKEN_KEY: randomBytes(signingKeyBytes).toString('base64'),
      [forecastKeyVariable]: `synthetic-e2e-${randomBytes(forecastKeyBytes).toString('hex')}`,
      HTTP_ADDR: `127.0.0.1:${apiPort}`,
    },
    stdio: 'ignore',
  })
  let startupError
  apiProcess.once('error', (error) => {
    startupError = error
  })

  let staticProxy
  try {
    await waitForReadiness({
      name,
      origin: apiOrigin,
      expectedStatus,
      apiProcess,
      startupError: () => startupError,
      timeoutMs: readinessTimeoutMs,
    })
    staticProxy = await startStaticProxyServer({ staticDirectory, apiOrigin })
  } catch (error) {
    await stopOwnedProcess(apiProcess)
    // Name the process that was owned and stopped. The rejection discards the
    // handle, so a caller has no other way to check that it was not orphaned,
    // and asking the process to report itself is unreliable: readiness can time
    // out while it is still starting, and it is then stopped having written
    // nothing.
    error.stoppedAPIPid = apiProcess.pid
    throw error
  }

  let stopped = false
  return {
    origin: staticProxy.origin,
    async stop() {
      if (stopped) {
        return
      }
      stopped = true
      await Promise.all([staticProxy.close(), stopOwnedProcess(apiProcess)])
    },
  }
}
