import assert from 'node:assert/strict'
import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { gzipSync } from 'node:zlib'

import { startStaticProxyServer } from './serve-e2e.mjs'

async function listen(server) {
  await new Promise((resolveListen, rejectListen) => {
    server.once('error', rejectListen)
    server.listen(0, '127.0.0.1', () => {
      server.off('error', rejectListen)
      resolveListen()
    })
  })
}

async function close(server) {
  await new Promise((resolveClose, rejectClose) => {
    server.close((error) => {
      if (error) {
        rejectClose(error)
        return
      }
      resolveClose()
    })
  })
}

async function createStaticArtifact() {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-e2e-static-'))
  await writeFile(join(directory, 'index.html'), '<h1>Galician route</h1>')
  await writeFile(join(directory, 'asset.js'), 'console.log("asset")')
  return directory
}

async function startAPI() {
  const server = createServer((request, response) => {
    response.writeHead(200, { 'content-type': 'application/json' })
    response.end(JSON.stringify({ path: request.url }))
  })
  await listen(server)
  const address = server.address()
  assert.ok(address && typeof address !== 'string')

  return {
    origin: `http://127.0.0.1:${address.port}`,
    close: () => close(server),
  }
}

test('serves static output and proxies only API paths to its loopback target', async (t) => {
  const staticDirectory = await createStaticArtifact()
  const api = await startAPI()
  const proxy = await startStaticProxyServer({ staticDirectory, apiOrigin: api.origin })
  t.after(async () => {
    await proxy.close()
    await api.close()
    await rm(staticDirectory, { recursive: true, force: true })
  })

  const root = await fetch(`${proxy.origin}/`)
  assert.equal(root.status, 200)
  assert.equal(await root.text(), '<h1>Galician route</h1>')

  const proxied = await fetch(`${proxy.origin}/api/v1/health/ready`)
  assert.equal(proxied.status, 200)
  assert.deepEqual(await proxied.json(), { path: '/api/v1/health/ready' })

  const missing = await fetch(`${proxy.origin}/outside-api`)
  assert.equal(missing.status, 404)
})

test('rejects an API target outside loopback', async () => {
  await assert.rejects(
    startStaticProxyServer({
      staticDirectory: '/tmp',
      apiOrigin: 'http://example.com:8080',
    }),
    /loopback/,
  )
})

test('reports a listener conflict with the requested loopback address', async (t) => {
  const staticDirectory = await createStaticArtifact()
  const api = await startAPI()
  const occupiedListener = createServer()
  await listen(occupiedListener)
  const address = occupiedListener.address()
  assert.ok(address && typeof address !== 'string')
  t.after(async () => {
    await close(occupiedListener)
    await api.close()
    await rm(staticDirectory, { recursive: true, force: true })
  })

  await assert.rejects(
    startStaticProxyServer({ staticDirectory, apiOrigin: api.origin, port: address.port }),
    new RegExp(`Static/proxy server could not listen on 127\\.0\\.0\\.1:${address.port}`),
  )
})

test('rejects a static file whose type is not mapped instead of mislabelling it', async (t) => {
  const staticDirectory = await createStaticArtifact()
  await writeFile(join(staticDirectory, 'asset.bin'), 'data')
  const api = await startAPI()
  const proxy = await startStaticProxyServer({ staticDirectory, apiOrigin: api.origin })
  t.after(async () => {
    await proxy.close()
    await api.close()
    await rm(staticDirectory, { recursive: true, force: true })
  })
  const diagnostics = t.mock.method(console, 'error', () => {})

  const response = await fetch(`${proxy.origin}/asset.bin`)

  assert.equal(response.status, 500)
  assert.equal(diagnostics.mock.callCount(), 1)
  assert.match(diagnostics.mock.calls[0].arguments[0], /asset\.bin/)
  assert.match(diagnostics.mock.calls[0].arguments[0], /serve-e2e\.mjs/)
})

test('drops entity headers that no longer describe a proxied response body', async (t) => {
  const staticDirectory = await createStaticArtifact()
  const compressedBody = gzipSync(JSON.stringify({ status: 'unavailable' }))
  const api = createServer((request, response) => {
    response.writeHead(503, {
      'content-type': 'application/json',
      'content-encoding': 'gzip',
      'content-length': String(compressedBody.length),
    })
    response.end(compressedBody)
  })
  await listen(api)
  const address = api.address()
  assert.ok(address && typeof address !== 'string')
  const proxy = await startStaticProxyServer({ staticDirectory, apiOrigin: `http://127.0.0.1:${address.port}` })
  t.after(async () => {
    await proxy.close()
    await close(api)
    await rm(staticDirectory, { recursive: true, force: true })
  })

  const proxied = await fetch(`${proxy.origin}/api/v1/health/ready`)

  assert.equal(proxied.status, 503)
  assert.equal(proxied.headers.get('content-encoding'), null)
  assert.deepEqual(await proxied.json(), { status: 'unavailable' })
})

test('answers a HEAD request with the file type and no body', async (t) => {
  const staticDirectory = await createStaticArtifact()
  const api = await startAPI()
  const proxy = await startStaticProxyServer({ staticDirectory, apiOrigin: api.origin })
  t.after(async () => {
    await proxy.close()
    await api.close()
    await rm(staticDirectory, { recursive: true, force: true })
  })

  const response = await fetch(`${proxy.origin}/`, { method: 'HEAD' })

  assert.equal(response.status, 200)
  assert.equal(response.headers.get('content-type'), 'text/html; charset=utf-8')
  assert.equal(await response.text(), '')
})

test('refuses a method the static artifact cannot answer', async (t) => {
  const staticDirectory = await createStaticArtifact()
  const api = await startAPI()
  const proxy = await startStaticProxyServer({ staticDirectory, apiOrigin: api.origin })
  t.after(async () => {
    await proxy.close()
    await api.close()
    await rm(staticDirectory, { recursive: true, force: true })
  })

  const response = await fetch(`${proxy.origin}/`, { method: 'POST' })

  assert.equal(response.status, 404)
})

test('separates an unreadable path from a missing file', async (t) => {
  const staticDirectory = await createStaticArtifact()
  await mkdir(join(staticDirectory, 'es'))
  const api = await startAPI()
  const proxy = await startStaticProxyServer({ staticDirectory, apiOrigin: api.origin })
  t.after(async () => {
    await proxy.close()
    await api.close()
    await rm(staticDirectory, { recursive: true, force: true })
  })

  assert.equal((await fetch(`${proxy.origin}/es`)).status, 500)
  assert.equal((await fetch(`${proxy.origin}/absent.html`)).status, 404)
})

test('reports an unreachable API target instead of failing silently', async (t) => {
  const staticDirectory = await createStaticArtifact()
  const api = await startAPI()
  const proxy = await startStaticProxyServer({ staticDirectory, apiOrigin: api.origin })
  t.after(async () => {
    await proxy.close()
    await rm(staticDirectory, { recursive: true, force: true })
  })
  await api.close()

  const response = await fetch(`${proxy.origin}/api/v1/health/ready`)

  assert.equal(response.status, 502)
  assert.match(await response.text(), /Local API target could not be reached/)
})

test('serves the self-hosted fonts with their font type', async (t) => {
  const staticDirectory = await createStaticArtifact()
  await mkdir(join(staticDirectory, 'fonts'))
  await writeFile(join(staticDirectory, 'fonts', 'body.woff2'), 'wOF2')
  const api = await startAPI()
  const proxy = await startStaticProxyServer({ staticDirectory, apiOrigin: api.origin })
  t.after(async () => {
    await proxy.close()
    await api.close()
    await rm(staticDirectory, { recursive: true, force: true })
  })

  const response = await fetch(`${proxy.origin}/fonts/body.woff2`)

  assert.equal(response.status, 200)
  assert.equal(response.headers.get('content-type'), 'font/woff2')
  assert.equal(await response.text(), 'wOF2')
})

test('serves the crawler files with their text and XML types', async (t) => {
  const staticDirectory = await createStaticArtifact()
  await writeFile(join(staticDirectory, 'robots.txt'), 'User-agent: *\n')
  await writeFile(join(staticDirectory, 'sitemap.xml'), '<urlset/>')
  const api = await startAPI()
  const proxy = await startStaticProxyServer({ staticDirectory, apiOrigin: api.origin })
  t.after(async () => {
    await proxy.close()
    await api.close()
    await rm(staticDirectory, { recursive: true, force: true })
  })

  const robots = await fetch(`${proxy.origin}/robots.txt`)
  const sitemap = await fetch(`${proxy.origin}/sitemap.xml`)

  assert.equal(robots.status, 200)
  assert.equal(robots.headers.get('content-type'), 'text/plain; charset=utf-8')
  assert.equal(await robots.text(), 'User-agent: *\n')
  assert.equal(sitemap.status, 200)
  assert.equal(sitemap.headers.get('content-type'), 'application/xml; charset=utf-8')
  assert.equal(await sitemap.text(), '<urlset/>')
})

test('serves the brand icon files with their image types', async (t) => {
  const staticDirectory = await createStaticArtifact()
  await writeFile(join(staticDirectory, 'favicon.ico'), 'ico')
  await writeFile(join(staticDirectory, 'favicon.svg'), '<svg/>')
  await writeFile(join(staticDirectory, 'apple-touch-icon.png'), 'png')
  const api = await startAPI()
  const proxy = await startStaticProxyServer({ staticDirectory, apiOrigin: api.origin })
  t.after(async () => {
    await proxy.close()
    await api.close()
    await rm(staticDirectory, { recursive: true, force: true })
  })

  for (const [path, expectedType, expectedBody] of [
    ['/favicon.ico', 'image/x-icon', 'ico'],
    ['/favicon.svg', 'image/svg+xml; charset=utf-8', '<svg/>'],
    ['/apple-touch-icon.png', 'image/png', 'png'],
  ]) {
    const response = await fetch(`${proxy.origin}${path}`)
    assert.equal(response.status, 200)
    assert.equal(response.headers.get('content-type'), expectedType)
    assert.equal(await response.text(), expectedBody)
  }
})
