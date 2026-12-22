import { readFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { extname, resolve } from 'node:path'

import { pages } from './static-pages.mjs'

const staticDirectory = resolve('.output/public')
const verificationTimeoutMs = 5_000
const contentTypes = {
  '.css': 'text/css; charset=utf-8',
  '.html': 'text/html; charset=utf-8',
  '.ico': 'image/x-icon',
  '.js': 'text/javascript; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.png': 'image/png',
  '.svg': 'image/svg+xml; charset=utf-8',
}

const brandIcons = [
  { href: '/favicon.ico', link: 'rel="icon" href="/favicon.ico" sizes="32x32"', contentType: 'image/x-icon' },
  { href: '/favicon.svg', link: 'rel="icon" href="/favicon.svg" type="image/svg+xml"', contentType: 'image/svg+xml; charset=utf-8' },
  { href: '/apple-touch-icon.png', link: 'rel="apple-touch-icon" href="/apple-touch-icon.png"', contentType: 'image/png' },
]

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

async function verifyBrandIcons(baseURL) {
  for (const icon of brandIcons) {
    const response = await fetchSuccessful(`${baseURL}${icon.href}`, `Static icon ${icon.href} request failed with HTTP`)
    const contentType = response.headers.get('content-type')
    if (contentType !== icon.contentType) {
      throw new Error(`Static icon ${icon.href} returned content-type ${JSON.stringify(contentType)}, expected ${JSON.stringify(icon.contentType)}.`)
    }
  }
}

// Pages declare these dimensions, so the file must have them: a PNG starts
// with its signature and an IHDR chunk holding the width and height.
async function verifyShareImage(baseURL) {
  const response = await fetchSuccessful(`${baseURL}/share-image.png`, 'Static share image request failed with HTTP')
  const image = Buffer.from(await response.arrayBuffer())
  const isPNG = image.length >= 24 && image.toString('latin1', 0, 8) === '\x89PNG\r\n\x1a\n'
  if (response.headers.get('content-type') !== 'image/png' || !isPNG || image.readUInt32BE(16) !== 1200 || image.readUInt32BE(20) !== 630) {
    throw new Error('Static share image must be a 1200×630 PNG.')
  }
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
    ...brandIcons.map(({ link }) => link),
    `rel="canonical" href="${page.canonical}"`,
    ...page.alternates.map(({ language, url }) => `rel="alternate" hreflang="${language}" href="${url}"`),
  ], page.path)

  if ((document.match(/rel="canonical"/g) ?? []).length !== 1) {
    throw new Error(`Static document ${page.path} must contain exactly one canonical link.`)
  }
}

function rejectDocumentContent(document, forbidden, documentPath) {
  for (const content of forbidden) {
    const found = content instanceof RegExp ? content.test(document) : document.includes(content)
    if (found) {
      throw new Error(`Static document ${documentPath} must not contain ${String(content)}.`)
    }
  }
}

// Component styles are inlined before the global stylesheet, so the layer
// order must be the first layer rule of the document or @layer components
// would be created first and lose to the base layer.
const layerOrder = '@layer reset, theme, tokens, base, layout, components, utilities;'

function requireLayerOrder(document, documentPath) {
  const firstLayer = document.match(/@layer [^{;]*[{;]/)?.[0]
  if (firstLayer !== layerOrder) {
    throw new Error(`Static document ${documentPath} must declare ${JSON.stringify(layerOrder)} before any other layer.`)
  }
}

function requireLandmarks(document, documentPath) {
  for (const landmark of ['header', 'main', 'footer']) {
    if ((document.match(new RegExp(`<${landmark}(?:\\s[^>]*)?>`, 'g')) ?? []).length !== 1) {
      throw new Error(`Static document ${documentPath} must contain exactly one ${landmark} landmark.`)
    }
  }
}

// Removes the exact header and footer so the leak checks still apply to
// everything else. Their two navigations are the only ones allowed; any
// other navigation fails closed rather than being trusted.
function withoutSiteChrome(document, page) {
  let remaining = document
  for (const part of page.chrome) {
    const matches = remaining.match(new RegExp(part.source, 'g')) ?? []
    if (matches.length !== 1) {
      throw new Error(`Static document ${page.path} does not contain its exact site header and footer once.`)
    }
    remaining = remaining.replace(part, '')
  }
  if (/<nav\b/.test(remaining)) {
    throw new Error(`Static document ${page.path} contains navigation other than its exact site navigation.`)
  }
  return remaining
}

async function verifyStaticArtifact() {
  for (const page of pages) {
    const documentPath = resolve(staticDirectory, `.${page.path}`)
    try {
      const document = await readFile(documentPath, 'utf8')
      requireMetadata(document, page)
      requireLayerOrder(document, page.path)
      requireLandmarks(document, page.path)
      requireDocumentContent(document, page.content, page.path)
      const checkedDocument = withoutSiteChrome(document, page)
      rejectDocumentContent(checkedDocument, page.forbidden, page.path)
      const payloadPath = page.path.replace(/index\.html$/, '_payload.json')
      const payload = await readFile(resolve(staticDirectory, `.${payloadPath}`), 'utf8')
      rejectDocumentContent(payload, page.forbidden, payloadPath)
    } catch (error) {
      if (error.code === 'ENOENT') {
        throw new Error(`Static output is missing: ${error.path}. Run npm run build first.`)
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
    for (const page of pages) {
      const response = await fetchSuccessful(`${baseURL}${page.requestPath}`, 'Static document request failed with HTTP')
      const body = await response.text()
      requireDocumentContent(body, page.content, page.requestPath)

      if (page.requestPath === '/') {
        await verifyReferencedAsset(baseURL, body)
        await verifyBrandIcons(baseURL)
        await verifyShareImage(baseURL)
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
