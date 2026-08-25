import { readFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { extname, resolve } from 'node:path'

const staticDirectory = resolve('.output/public')
const rootDocument = resolve(staticDirectory, 'index.html')
const verificationTimeoutMs = 5_000
const contentTypes = {
  '.css': 'text/css; charset=utf-8',
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
}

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

async function serveStaticFile(request, response) {
  if (request.method !== 'GET' || !request.url) {
    response.writeHead(404).end()
    return
  }

  const requestPath = new URL(request.url, 'http://127.0.0.1').pathname
  const filePath = resolve(staticDirectory, `.${requestPath === '/' ? '/index.html' : requestPath}`)
  if (!filePath.startsWith(`${staticDirectory}/`)) {
    response.writeHead(404).end()
    return
  }

  try {
    const file = await readFile(filePath)
    response.writeHead(200, {
      'content-type': contentTypes[extname(filePath)] ?? 'application/octet-stream',
    })
    response.end(file)
  } catch (error) {
    response.writeHead(error.code === 'ENOENT' ? 404 : 500).end()
  }
}

async function verifyReferencedAsset(baseURL, document) {
  const assetPath = document.match(/<script[^>]+src="([^"]+)"/)?.[1]
  if (!assetPath) {
    throw new Error('Static root response does not reference a script asset.')
  }

  const assetResponse = await fetch(`${baseURL}${assetPath}`, {
    signal: AbortSignal.timeout(verificationTimeoutMs),
  })
  if (!assetResponse.ok) {
    throw new Error(`Static asset request failed with HTTP ${assetResponse.status}.`)
  }
}

async function verifyStaticArtifact() {
  try {
    await readFile(rootDocument)
  } catch (error) {
    if (error.code === 'ENOENT') {
      throw new Error(`Static output is missing: ${rootDocument}. Run npm run build first.`)
    }
    throw error
  }

  const server = createServer(serveStaticFile)

  try {
    await listen(server)
    const address = server.address()
    if (!address || typeof address === 'string') {
      throw new Error('Static verification server did not bind to a TCP address.')
    }

    const baseURL = `http://127.0.0.1:${address.port}`
    const response = await fetch(`${baseURL}/`, {
      signal: AbortSignal.timeout(verificationTimeoutMs),
    })
    if (!response.ok) {
      throw new Error(`Static root request failed with HTTP ${response.status}.`)
    }

    const body = await response.text()
    if (!body.includes('Sae Fora')) {
      throw new Error('Static root response does not contain "Sae Fora".')
    }

    await verifyReferencedAsset(baseURL, body)
  } finally {
    if (server.listening) {
      await close(server)
    }
  }
}

try {
  await verifyStaticArtifact()
} catch (error) {
  console.error(error instanceof Error ? error.message : error)
  process.exitCode = 1
}
