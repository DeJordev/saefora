// Serves an already generated static artifact for location browser tests. Every
// location API answer comes from browser-side fixtures; an API request reaching
// this owner escaped them, so a local sink rejects and records it instead of
// forwarding it to any real API. The owner starts no generator, API or database.
import { access } from 'node:fs/promises'
import { createServer } from 'node:http'
import { join, resolve } from 'node:path'

import { startStaticProxyServer } from './serve-e2e.mjs'

/** Default bound for both localized entry pages to answer once the servers listen. */
export const locationOwnerReadinessTimeoutMs = 5_000
/** Default bound for each owned server to close. */
export const locationOwnerShutdownTimeoutMs = 5_000

const entryPages = [
  { file: 'localizacions/index.html', requestPath: '/localizacions/', lang: 'gl' },
  { file: 'es/localizaciones/index.html', requestPath: '/es/localizaciones/', lang: 'es' },
]
const rejectionMessage = 'Location browser owner rejects API requests; intercept them in the browser fixture.\n'

async function assertEntryPagesExist(staticDirectory) {
  for (const { file } of entryPages) {
    const path = join(staticDirectory, file)
    try {
      await access(path)
    } catch {
      throw new Error(`Location entry page is missing: ${path}. Run npm run build (nuxt generate) in web/ first.`)
    }
  }
}

/** Starts the loopback sink that answers every escaped API request with 503 and records it. */
async function startRejectingSink(requests) {
  const server = createServer((request, response) => {
    requests.push({ method: request.method, path: new URL(request.url, 'http://127.0.0.1').pathname })
    request.resume()
    response.writeHead(503, { 'content-type': 'text/plain; charset=utf-8', connection: 'close' }).end(rejectionMessage)
  })
  await new Promise((resolveListen, rejectListen) => {
    server.once('error', rejectListen)
    server.listen(0, '127.0.0.1', () => {
      server.off('error', rejectListen)
      resolveListen()
    })
  })
  return {
    origin: `http://127.0.0.1:${server.address().port}`,
    close: () => new Promise((resolveClose, rejectClose) => {
      server.close((error) => (error ? rejectClose(error) : resolveClose()))
      server.closeAllConnections()
    }),
  }
}

function assertLoopbackOrigin(origin) {
  const { hostname, protocol } = new URL(origin)
  if (protocol !== 'http:' || !['127.0.0.1', '[::1]', 'localhost'].includes(hostname)) {
    throw new Error(`Location static server must use a loopback HTTP origin: ${origin}`)
  }
}

async function verifyEntryPages(origin, signal, timeoutMs) {
  const bounded = AbortSignal.any([signal, AbortSignal.timeout(timeoutMs)].filter(Boolean))
  for (const { requestPath, lang } of entryPages) {
    let document
    try {
      const response = await fetch(`${origin}${requestPath}`, { signal: bounded })
      if (!response.ok) throw new Error(`Location entry page ${requestPath} answered HTTP ${response.status}.`)
      document = await response.text()
    } catch (error) {
      signal?.throwIfAborted()
      if (error?.name === 'TimeoutError') throw new Error(`Location static server was not ready within ${timeoutMs} ms.`)
      throw error
    }
    if (!new RegExp(`<html\\b[^>]*\\blang="${lang}"`).test(document)) {
      throw new Error(`Location entry page ${requestPath} must declare lang="${lang}".`)
    }
  }
}

async function closeWithin(name, resource, timeoutMs) {
  let timer
  const expired = new Promise((_, rejectExpired) => {
    timer = setTimeout(() => rejectExpired(new Error(`Location ${name} did not close within ${timeoutMs} ms.`)), timeoutMs)
  })
  try {
    const closing = resource.close()
    // Close the listener first so no connection can arrive after termination.
    resource.closeAllConnections?.()
    await Promise.race([closing, expired])
  } finally {
    clearTimeout(timer)
  }
}

/** Closes owned resources in reverse acquisition order; one failure never skips the others. */
async function closeAll(resources, timeoutMs) {
  const failures = []
  for (const { name, resource } of resources.toReversed()) {
    try {
      await closeWithin(name, resource, timeoutMs)
    } catch (error) {
      failures.push(error)
    }
  }
  return failures
}

/**
 * Starts the loopback static server for location browser tests and verifies
 * both localized entry pages. Cancellation before readiness releases every
 * listener; cancellation afterwards triggers `stop`. `stop` is idempotent and
 * rejects with an AggregateError when any owned server failed to close.
 */
export async function startLocationBrowserOwner({
  staticDirectory,
  signal,
  readinessTimeoutMs = locationOwnerReadinessTimeoutMs,
  shutdownTimeoutMs = locationOwnerShutdownTimeoutMs,
  startServer = startStaticProxyServer,
}) {
  signal?.throwIfAborted()
  const resolvedStaticDirectory = resolve(staticDirectory)
  await assertEntryPagesExist(resolvedStaticDirectory)

  const requests = []
  const resources = []
  let server
  try {
    const sink = await startRejectingSink(requests)
    resources.push({ name: 'API sink', resource: sink })
    signal?.throwIfAborted()
    try {
      server = await startServer({ staticDirectory: resolvedStaticDirectory, apiOrigin: sink.origin })
    } catch (error) {
      throw new Error('Location static server could not start.', { cause: error })
    }
    resources.push({ name: 'static server', resource: server })
    assertLoopbackOrigin(server.origin)
    await verifyEntryPages(server.origin, signal, readinessTimeoutMs)
  } catch (error) {
    const failures = await closeAll(resources, shutdownTimeoutMs)
    if (failures.length > 0) throw new AggregateError([error, ...failures], 'Location browser owner cleanup failed after a startup failure.')
    throw error
  }

  let stopped
  // The failure stays observable through every caller of `stop`.
  const stopOnAbort = () => stop().catch(() => {})
  const stop = () => {
    stopped ??= (async () => {
      signal?.removeEventListener('abort', stopOnAbort)
      const failures = await closeAll(resources, shutdownTimeoutMs)
      if (failures.length > 0) throw new AggregateError(failures, 'Location browser owner cleanup failed.')
    })()
    return stopped
  }
  signal?.addEventListener('abort', stopOnAbort, { once: true })

  return {
    origin: server.origin,
    unexpectedAPIRequests: () => requests.map((request) => ({ ...request })),
    stop,
  }
}
