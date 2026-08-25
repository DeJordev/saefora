import { readFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { extname, resolve } from 'node:path'

const staticDirectory = resolve('.output/public')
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
  const requestedFile = requestPath.endsWith('/') ? `${requestPath}index.html` : requestPath
  const filePath = resolve(staticDirectory, `.${requestedFile}`)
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

async function fetchSuccessful(url, failurePrefix) {
  const response = await fetch(url, {
    signal: AbortSignal.timeout(verificationTimeoutMs),
  })
  if (!response.ok) {
    throw new Error(`${failurePrefix} ${response.status}.`)
  }

  return response
}

async function verifyReferencedAsset(baseURL, document) {
  const assetPath = document.match(/<script[^>]+src="([^"]+)"/)?.[1]
  if (!assetPath) {
    throw new Error('Static root response does not reference a script asset.')
  }

  await fetchSuccessful(`${baseURL}${assetPath}`, 'Static asset request failed with HTTP')
}

function requireDocumentContent(document, expected, documentPath) {
  for (const content of expected) {
    if (!document.includes(content)) {
      throw new Error(`Static document ${documentPath} does not contain ${JSON.stringify(content)}.`)
    }
  }
}

function requireMetadata(document, page) {
  if (!new RegExp(`<html\\b[^>]*\\blang="${page.lang}"`).test(document)) {
    throw new Error(`Static document ${page.path} does not have lang="${page.lang}".`)
  }

  requireDocumentContent(document, [
    `rel="canonical" href="${page.canonical}"`,
    `rel="alternate" hreflang="${page.alternateLanguage}" href="${page.alternate}"`,
  ], page.path)

  if ((document.match(/rel="canonical"/g) ?? []).length !== 1) {
    throw new Error(`Static document ${page.path} must contain exactly one canonical link.`)
  }
}

function requireLandmarks(document, documentPath) {
  for (const landmark of ['header', 'main', 'footer']) {
    if ((document.match(new RegExp(`<${landmark}>`, 'g')) ?? []).length !== 1) {
      throw new Error(`Static document ${documentPath} must contain exactly one ${landmark} landmark.`)
    }
  }
}

const pages = [
  {
    path: '/index.html',
    requestPath: '/',
    lang: 'gl',
    canonical: 'https://saefora.com/',
    alternateLanguage: 'es',
    alternate: 'https://saefora.com/es/',
    content: [
      'Sae Fora',
      'Información meteorolóxica para planificar actividades ao aire libre con máis seguridade.',
      'Comprobando a dispoñibilidade do servizo.',
    ],
  },
  {
    path: '/es/index.html',
    requestPath: '/es/',
    lang: 'es',
    canonical: 'https://saefora.com/es/',
    alternateLanguage: 'gl',
    alternate: 'https://saefora.com/',
    content: [
      'Sae Fora',
      'Información meteorológica para planificar actividades al aire libre con mayor seguridad.',
      'Comprobando la disponibilidad del servicio.',
    ],
  },
]

async function verifyStaticArtifact() {
  const documents = []
  for (const page of pages) {
    const documentPath = resolve(staticDirectory, `.${page.path}`)
    try {
      const document = await readFile(documentPath, 'utf8')
      requireMetadata(document, page)
      requireLandmarks(document, page.path)
      requireDocumentContent(document, page.content, page.path)
      documents.push({ ...page, document })
    } catch (error) {
      if (error.code === 'ENOENT') {
        throw new Error(`Static output is missing: ${documentPath}. Run npm run build first.`)
      }
      throw error
    }
  }

  const server = createServer(serveStaticFile)

  try {
    await listen(server)
    const address = server.address()
    if (!address || typeof address === 'string') {
      throw new Error('Static verification server did not bind to a TCP address.')
    }

    const baseURL = `http://127.0.0.1:${address.port}`
    for (const page of documents) {
      const response = await fetchSuccessful(`${baseURL}${page.requestPath}`, 'Static document request failed with HTTP')
      const body = await response.text()
      requireDocumentContent(body, page.content, page.requestPath)

      if (page.requestPath === '/') {
        await verifyReferencedAsset(baseURL, body)
      }
    }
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
