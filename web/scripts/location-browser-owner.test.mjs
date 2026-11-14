import assert from 'node:assert/strict'
import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { connect } from 'node:net'
import { once } from 'node:events'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

import { startLocationBrowserOwner } from './location-browser-owner.mjs'
import { startStaticProxyServer } from './serve-e2e.mjs'

const entryPages = {
  'localizacions/index.html': '<!doctype html><html lang="gl"><body>Localización</body></html>',
  'es/localizaciones/index.html': '<!doctype html><html lang="es"><body>Localización</body></html>',
}

async function createArtifact(t, pages = entryPages) {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-location-owner-'))
  t.after(() => rm(directory, { recursive: true, force: true }))
  for (const [path, content] of Object.entries(pages)) {
    await mkdir(join(directory, path, '..'), { recursive: true })
    await writeFile(join(directory, path), content)
  }
  return directory
}

// Listening sockets are the resource the owner must never leak. A closed
// server's handle is released in the close-callback phase after its callback,
// which a zero timer (unlike setImmediate) waits for.
async function listeningServers() {
  await new Promise((resolveTurn) => setTimeout(resolveTurn, 0))
  return process.getActiveResourcesInfo().filter((name) => name === 'TCPServerWrap').length
}

async function assertRefused(origin) {
  await assert.rejects(fetch(`${origin}/localizacions/`), TypeError)
}

/** A loopback server that accepts requests and never answers them. */
async function startHangingServer(t, onRequest = () => {}) {
  const sockets = new Set()
  const server = createServer(onRequest)
  server.on('connection', (socket) => {
    sockets.add(socket)
    socket.once('close', () => sockets.delete(socket))
  })
  await new Promise((resolveListen) => server.listen(0, '127.0.0.1', resolveListen))
  let closed
  const close = () => {
    closed ??= new Promise((resolveClose) => {
      for (const socket of sockets) socket.destroy()
      server.close(() => resolveClose())
    })
    return closed
  }
  t.after(close)
  return { origin: `http://127.0.0.1:${server.address().port}`, close }
}

test('serves both localized entry pages and captures escaped API traffic in a rejecting sink', async (t) => {
  const staticDirectory = await createArtifact(t)
  const before = await listeningServers()
  const owner = await startLocationBrowserOwner({ staticDirectory })
  t.after(() => owner.stop())

  assert.match(owner.origin, /^http:\/\/127\.0\.0\.1:\d+$/)
  assert.equal((await fetch(`${owner.origin}/es/localizaciones/`)).status, 200)
  const escaped = await fetch(`${owner.origin}/api/v1/locations/evaluations?duration=4`, { method: 'POST', body: '{"latitude":42.1}' })
  assert.equal(escaped.status, 503)
  assert.match(await escaped.text(), /intercept/)
  const listed = owner.unexpectedAPIRequests()
  listed.push({ method: 'GET', path: '/api/forged' })
  assert.deepEqual(owner.unexpectedAPIRequests(), [{ method: 'POST', path: '/api/v1/locations/evaluations' }])

  await owner.stop()
  assert.equal(await listeningServers(), before)
  await assertRefused(owner.origin)
})

test('rejects a missing artifact or entry page before acquiring any listener', async (t) => {
  const before = await listeningServers()
  const missing = join(tmpdir(), 'saefora-location-owner-absent')
  await assert.rejects(startLocationBrowserOwner({ staticDirectory: missing }), /localizacions\/index\.html.*npm run build/)

  const partial = await createArtifact(t, { 'localizacions/index.html': entryPages['localizacions/index.html'] })
  await assert.rejects(startLocationBrowserOwner({ staticDirectory: partial }), /es\/localizaciones\/index\.html.*npm run build/)
  assert.equal(await listeningServers(), before)
})

test('rejects an entry page in the wrong language and releases every listener', async (t) => {
  const staticDirectory = await createArtifact(t, {
    ...entryPages,
    'es/localizaciones/index.html': '<!doctype html><html lang="gl"><body>Localización</body></html>',
  })
  const before = await listeningServers()
  await assert.rejects(startLocationBrowserOwner({ staticDirectory }), /\/es\/localizaciones\/ .*lang="es"/)
  assert.equal(await listeningServers(), before)
})

test('fails a static server start and closes the already acquired API sink', async (t) => {
  const staticDirectory = await createArtifact(t)
  const before = await listeningServers()
  const startServer = async () => { throw new Error('port unavailable') }
  await assert.rejects(startLocationBrowserOwner({ staticDirectory, startServer }), (error) => {
    assert.match(error.message, /static server could not start/)
    assert.equal(error.cause.message, 'port unavailable')
    return true
  })
  assert.equal(await listeningServers(), before)
})

test('only ever proxies to its own loopback rejecting sink', async (t) => {
  const staticDirectory = await createArtifact(t)
  let apiOrigin
  const startServer = (options) => {
    apiOrigin = options.apiOrigin
    return startStaticProxyServer(options)
  }
  const owner = await startLocationBrowserOwner({ staticDirectory, startServer })
  t.after(() => owner.stop())

  const sinkAnswer = await fetch(`${apiOrigin}/api/v1/routes`)
  assert.equal(sinkAnswer.status, 503)
  assert.deepEqual(owner.unexpectedAPIRequests(), [{ method: 'GET', path: '/api/v1/routes' }])
})

test('bounds readiness and releases every listener when the entry pages never answer', async (t) => {
  const staticDirectory = await createArtifact(t)
  const hanging = await startHangingServer(t)
  const before = await listeningServers()
  await assert.rejects(
    startLocationBrowserOwner({ staticDirectory, readinessTimeoutMs: 50, startServer: async () => hanging }),
    /not ready within 50 ms/,
  )
  // The hanging stand-in is the static server the owner acquired, so the owner closed it.
  assert.equal(await listeningServers(), before - 1)
})

test('does nothing when cancelled before startup', async (t) => {
  const staticDirectory = await createArtifact(t)
  const before = await listeningServers()
  let started = false
  const startServer = async () => { started = true }
  await assert.rejects(
    startLocationBrowserOwner({ staticDirectory, signal: AbortSignal.abort(), startServer }),
    { name: 'AbortError' },
  )
  assert.equal(started, false)
  assert.equal(await listeningServers(), before)
})

test('releases every listener when cancelled during readiness', async (t) => {
  const staticDirectory = await createArtifact(t)
  const controller = new AbortController()
  const hanging = await startHangingServer(t, () => controller.abort())
  const before = await listeningServers()
  await assert.rejects(
    startLocationBrowserOwner({ staticDirectory, signal: controller.signal, startServer: async () => hanging }),
    { name: 'AbortError' },
  )
  assert.equal(await listeningServers(), before - 1)
})

test('stops itself when cancelled after startup', async (t) => {
  const staticDirectory = await createArtifact(t)
  const before = await listeningServers()
  const controller = new AbortController()
  const owner = await startLocationBrowserOwner({ staticDirectory, signal: controller.signal })
  controller.abort()

  await owner.stop()
  assert.equal(await listeningServers(), before)
  await assertRefused(owner.origin)
})

test('shares one shutdown between concurrent and repeated stops', async (t) => {
  const staticDirectory = await createArtifact(t)
  const before = await listeningServers()
  let closes = 0
  const startServer = async (options) => {
    const server = await startStaticProxyServer(options)
    return { ...server, close: () => { closes += 1; return server.close() } }
  }
  const owner = await startLocationBrowserOwner({ staticDirectory, startServer })

  await Promise.all([owner.stop(), owner.stop()])
  await owner.stop()
  assert.equal(closes, 1)
  assert.equal(await listeningServers(), before)
})

test('reports a static server close failure after still closing the sink', async (t) => {
  const staticDirectory = await createArtifact(t)
  const before = await listeningServers()
  const startServer = async (options) => {
    const server = await startStaticProxyServer(options)
    return { ...server, close: async () => { await server.close(); throw new Error('close failed') } }
  }
  const owner = await startLocationBrowserOwner({ staticDirectory, startServer })

  await assert.rejects(owner.stop(), (error) => {
    assert.match(error.message, /owner cleanup failed/)
    assert.deepEqual(error.errors.map(({ message }) => message), ['close failed'])
    return true
  })
  await assert.rejects(owner.stop(), /owner cleanup failed/)
  assert.equal(await listeningServers(), before)
})

test('reports a cleanup failure alongside the readiness failure that caused it', async (t) => {
  const staticDirectory = await createArtifact(t, {
    ...entryPages,
    'localizacions/index.html': '<!doctype html><html lang="es"></html>',
  })
  const startServer = async (options) => {
    const server = await startStaticProxyServer(options)
    return { ...server, close: async () => { await server.close(); throw new Error('close failed') } }
  }
  await assert.rejects(startLocationBrowserOwner({ staticDirectory, startServer }), (error) => {
    assert.ok(error instanceof AggregateError)
    assert.match(error.message, /owner cleanup failed/)
    assert.equal(error.errors.length, 2)
    assert.match(error.errors[0].message, /\/localizacions\/ .*lang="gl"/)
    assert.equal(error.errors[1].message, 'close failed')
    return true
  })
})

test('bounds a shutdown that never completes', async (t) => {
  const staticDirectory = await createArtifact(t)
  let release
  const startServer = async (options) => {
    const server = await startStaticProxyServer(options)
    t.after(() => server.close().catch(() => {}))
    return { ...server, close: () => new Promise((resolveClose) => { release = resolveClose }) }
  }
  const owner = await startLocationBrowserOwner({ staticDirectory, startServer, shutdownTimeoutMs: 50 })

  await assert.rejects(owner.stop(), (error) => {
    assert.match(error.errors[0].message, /did not close within 50 ms/)
    return true
  })
  release()
})


test('stops and disconnects a client whose request body is incomplete', async (t) => {
  const staticDirectory = await createArtifact(t)
  const before = await listeningServers()
  const owner = await startLocationBrowserOwner({ staticDirectory, shutdownTimeoutMs: 100 })
  const socket = connect({ host: '127.0.0.1', port: Number(new URL(owner.origin).port) })
  t.after(() => socket.destroy())
  t.after(() => owner.stop().catch(() => {}))
  await once(socket, 'connect')
  const disconnected = once(socket, 'close')
  // Waiting for the response proves the server accepted this request; the body
  // remains incomplete so graceful shutdown alone cannot release its socket.
  socket.write('GET /localizacions/ HTTP/1.1\r\nHost: localhost\r\nContent-Length: 10\r\n\r\nx')
  await once(socket, 'data')

  await owner.stop()
  await disconnected
  assert.equal(socket.destroyed, true)
  assert.equal(await listeningServers(), before)
})
