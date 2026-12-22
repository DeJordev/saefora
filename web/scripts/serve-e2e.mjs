import { access, readFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { extname, resolve } from 'node:path'
import { Readable } from 'node:stream'

const loopbackHosts = new Set(['127.0.0.1', '::1', '[::1]', 'localhost'])
// `fetch` decodes a compressed response before this server forwards it, so the
// upstream encoding and length no longer describe the body being sent on.
const unforwardableResponseHeaders = new Set(['connection', 'content-encoding', 'content-length', 'keep-alive', 'transfer-encoding'])
const contentTypes = {
  '.css': 'text/css; charset=utf-8',
  '.html': 'text/html; charset=utf-8',
  '.ico': 'image/x-icon',
  '.js': 'text/javascript; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.png': 'image/png',
  '.svg': 'image/svg+xml; charset=utf-8',
  '.txt': 'text/plain; charset=utf-8',
  '.woff2': 'font/woff2',
  '.xml': 'application/xml; charset=utf-8',
}

function loopbackAPIOrigin(apiOrigin) {
  let target
  try {
    target = new URL(apiOrigin)
  } catch {
    throw new Error(`API target must be a valid loopback URL: ${apiOrigin}`)
  }

  if (target.protocol !== 'http:' || !loopbackHosts.has(target.hostname)) {
    throw new Error(`API target must use an explicit loopback HTTP origin: ${apiOrigin}`)
  }

  if (target.pathname !== '/' || target.search || target.hash) {
    throw new Error(`API target must be an origin without a path: ${apiOrigin}`)
  }

  return target.origin
}

async function listen(server, host, port) {
  await new Promise((resolveListen, rejectListen) => {
    server.once('error', rejectListen)
    server.listen(port, host, () => {
      server.off('error', rejectListen)
      resolveListen()
    })
  })
}

function close(server) {
  return new Promise((resolveClose, rejectClose) => {
    server.close((error) => (error ? rejectClose(error) : resolveClose()))
  })
}

async function serveStaticFile(staticDirectory, request, response) {
  if ((request.method !== 'GET' && request.method !== 'HEAD') || !request.url) {
    response.writeHead(404).end()
    return
  }

  const requestPath = new URL(request.url, 'http://127.0.0.1').pathname
  const requestedFile = requestPath.endsWith('/') ? `${requestPath}index.html` : requestPath
  const filePath = resolve(staticDirectory, `.${requestedFile}`)
  // Unreachable while the `URL` above resolves every `..` segment, including for
  // a raw socket that never passes through a client. It is kept as the boundary
  // that must hold if that normalization is ever replaced, and is the reason no
  // test can exercise it.
  if (!filePath.startsWith(`${staticDirectory}/`)) {
    response.writeHead(404).end()
    return
  }

  let file
  try {
    file = await readFile(filePath)
  } catch (error) {
    response.writeHead(error instanceof Error && 'code' in error && error.code === 'ENOENT' ? 404 : 500).end()
    return
  }

  // A silent octet-stream fallback would make the browser refuse the resource and
  // surface as an unexplained console error far from this cause.
  const contentType = contentTypes[extname(filePath)]
  if (!contentType) {
    console.error(`Static artifact contains an unmapped file type: ${filePath}. Add its content type to serve-e2e.mjs.`)
    response.writeHead(500).end()
    return
  }

  response.writeHead(200, { 'content-type': contentType })
  response.end(request.method === 'HEAD' ? undefined : file)
}

async function proxyAPI(apiOrigin, request, response) {
  const headers = new Headers(request.headers)
  headers.delete('host')
  const options = {
    method: request.method,
    headers,
  }
  if (request.method !== 'GET' && request.method !== 'HEAD') {
    options.body = request
    options.duplex = 'half'
  }

  try {
    const proxied = await fetch(`${apiOrigin}${request.url}`, options)
    const forwarded = Object.fromEntries(
      [...proxied.headers].filter(([name]) => !unforwardableResponseHeaders.has(name)),
    )
    response.writeHead(proxied.status, forwarded)
    if (proxied.body) {
      Readable.fromWeb(proxied.body).pipe(response)
      return
    }
    response.end()
  } catch {
    response.writeHead(502).end('Local API target could not be reached.')
  }
}

/**
 * Starts a loopback-only static server that proxies application API requests
 * to the supplied loopback API process. `close` drains requests gracefully;
 * `closeAllConnections` lets bounded test owners terminate incomplete requests
 * after initiating closure.
 */
export async function startStaticProxyServer({ staticDirectory, apiOrigin, host = '127.0.0.1', port = 0 }) {
  const resolvedStaticDirectory = resolve(staticDirectory)
  const resolvedAPIOrigin = loopbackAPIOrigin(apiOrigin)
  if (!loopbackHosts.has(host)) {
    throw new Error(`Static server host must be loopback: ${host}`)
  }

  try {
    await access(resolvedStaticDirectory)
  } catch {
    throw new Error(`Static output is missing: ${resolvedStaticDirectory}. Run npm run build first.`)
  }

  const server = createServer((request, response) => {
    if (request.url?.startsWith('/api/')) {
      void proxyAPI(resolvedAPIOrigin, request, response)
      return
    }
    void serveStaticFile(resolvedStaticDirectory, request, response)
  })
  try {
    await listen(server, host, port)
  } catch (error) {
    throw new Error(`Static/proxy server could not listen on ${host}:${port}.`, { cause: error })
  }

  const address = server.address()
  if (!address || typeof address === 'string') {
    await close(server)
    throw new Error('Static/proxy server did not bind to a TCP address.')
  }

  return {
    origin: `http://${host === '::1' || host === '[::1]' ? `[${host.replaceAll('[', '').replaceAll(']', '')}]` : host}:${address.port}`,
    close: () => close(server),
    closeAllConnections: () => server.closeAllConnections(),
  }
}
