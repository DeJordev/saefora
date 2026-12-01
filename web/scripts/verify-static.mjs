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

function rejectDocumentContent(document, forbidden, documentPath) {
  for (const content of forbidden) {
    const found = content instanceof RegExp ? content.test(document) : document.includes(content)
    if (found) {
      throw new Error(`Static document ${documentPath} must not contain ${String(content)}.`)
    }
  }
}

function requireLandmarks(document, documentPath) {
  for (const landmark of ['header', 'main', 'footer']) {
    if ((document.match(new RegExp(`<${landmark}(?:\\s[^>]*)?>`, 'g')) ?? []).length !== 1) {
      throw new Error(`Static document ${documentPath} must contain exactly one ${landmark} landmark.`)
    }
  }
}

// The exact section navigation is the only list and route link a catalogue
// shell may carry. A component scope attribute is the only variation allowed.
function catalogueNavigation({ label, routesHref, locationsHref, locations, methodologyHref, methodology, sourcesHref, sources, privacyHref, privacy, statusHref, status }) {
  const scope = '(?: data-v-[0-9a-f]{8})*'
  return new RegExp(`<nav aria-label="${label}"${scope}><ul${scope}>`
    + `<li${scope}><a href="${routesHref}" aria-current="page"${scope}>Rutas</a></li>`
    + `<li${scope}><a href="${locationsHref}"${scope}>${locations}</a></li>`
    + `<li${scope}><a href="${methodologyHref}"${scope}>${methodology}</a></li>`
    + `<li${scope}><a href="${sourcesHref}"${scope}>${sources}</a></li>`
    + `<li${scope}><a href="${privacyHref}"${scope}>${privacy}</a></li>`
    + `<li${scope}><a href="${statusHref}"${scope}>${status}</a></li></ul></nav>`)
}

// Removes the recognized navigation so the shell's leak checks still apply to
// everything else; any other navigation fails closed rather than being trusted.
function withoutCatalogueNavigation(document, page) {
  const navigationCount = (document.match(/<nav\b/g) ?? []).length
  if (navigationCount === 0) {
    return document
  }
  if (navigationCount > 1 || !page.navigation.test(document)) {
    throw new Error(`Static document ${page.path} contains navigation other than its exact section navigation.`)
  }
  return document.replace(page.navigation, '')
}

// A prerendered catalogue is a generic loading shell: live route facts,
// detail links and outcome states must never enter unguarded static output.
const catalogueShellForbidden = [
  '<ul',
  '<dl',
  /<a\b[^>]*\bhref="\/(?:es\/)?rutas\//,
  'Reintentar',
  'Rutas cargadas.',
  'intendedDurationMinutes',
  'distanceMeters',
]

// An entry page only points to its catalogue: no readiness check, safety
// promise or route facts.
const entryForbidden = [
  'Comprobando',
  'seguridade',
  'seguridad',
  'intendedDurationMinutes',
]

// The location entry must stay meaningful without JavaScript: consultation
// controls exist only after hydration and never in prerendered output.
const locationEntryForbidden = [
  // Devalue encodes an undefined payload.path as -1. A concrete rendered path
  // makes Nuxt temporarily discard the query/fragment before ClientOnly mounts.
  /"path":(?!-1(?:[,}]))/,
  /<(?:form|input|button|select|textarea)\b/,
]

const pages = [
  {
    path: '/index.html',
    requestPath: '/',
    lang: 'gl',
    canonical: 'https://saefora.com/rutas/',
    alternateLanguage: 'es',
    alternate: 'https://saefora.com/es/rutas/',
    content: [
      'Sae Fora',
      'Información meteorolóxica para escoller rutas de sendeirismo e entender as condicións previstas.',
      'href="/rutas/"',
      'Ir ao catálogo de rutas',
    ],
    forbidden: entryForbidden,
  },
  {
    path: '/es/index.html',
    requestPath: '/es/',
    lang: 'es',
    canonical: 'https://saefora.com/es/rutas/',
    alternateLanguage: 'gl',
    alternate: 'https://saefora.com/rutas/',
    content: [
      'Sae Fora',
      'Información meteorológica para elegir rutas de senderismo y entender las condiciones previstas.',
      'href="/es/rutas/"',
      'Ir al catálogo de rutas',
    ],
    forbidden: entryForbidden,
  },
  {
    path: '/rutas/index.html',
    requestPath: '/rutas/',
    lang: 'gl',
    canonical: 'https://saefora.com/rutas/',
    alternateLanguage: 'es',
    alternate: 'https://saefora.com/es/rutas/',
    content: [
      'Sae Fora',
      'Rutas de sendeirismo',
      'Cargando as rutas.',
    ],
    navigation: catalogueNavigation({
      label: 'Seccións',
      routesHref: '/rutas/',
      locationsHref: '/localizacions/',
      locations: 'Localizacións',
      methodologyHref: '/metodoloxia/',
      methodology: 'Metodoloxía',
      sourcesHref: '/fontes-e-licenzas/',
      sources: 'Fontes e licenzas',
      privacyHref: '/privacidade-e-condicions/',
      privacy: 'Privacidade e condicións',
      statusHref: '/estado-do-servizo/',
      status: 'Estado do servizo',
    }),
    forbidden: catalogueShellForbidden,
  },
  {
    path: '/es/rutas/index.html',
    requestPath: '/es/rutas/',
    lang: 'es',
    canonical: 'https://saefora.com/es/rutas/',
    alternateLanguage: 'gl',
    alternate: 'https://saefora.com/rutas/',
    content: [
      'Sae Fora',
      'Rutas de senderismo',
      'Cargando las rutas.',
    ],
    navigation: catalogueNavigation({
      label: 'Secciones',
      routesHref: '/es/rutas/',
      locationsHref: '/es/localizaciones/',
      locations: 'Localizaciones',
      methodologyHref: '/es/metodologia/',
      methodology: 'Metodología',
      sourcesHref: '/es/fuentes-y-licencias/',
      sources: 'Fuentes y licencias',
      privacyHref: '/es/privacidad-y-condiciones/',
      privacy: 'Privacidad y condiciones',
      statusHref: '/es/estado-del-servicio/',
      status: 'Estado del servicio',
    }),
    forbidden: catalogueShellForbidden,
  },
  {
    path: '/localizacions/index.html',
    requestPath: '/localizacions/',
    lang: 'gl',
    canonical: 'https://saefora.com/localizacions/',
    alternateLanguage: 'es',
    alternate: 'https://saefora.com/es/localizaciones/',
    content: [
      '<meta name="referrer" content="same-origin">',
      'Consultar o tempo nunha localización',
      'Valóranse as condicións para o sendeirismo nun único punto de Galicia',
      'Unha categoría favorable non garante o tempo futuro',
      'Que non haxa aviso de neve non significa que non haxa neve.',
      '<nav aria-label="Seccións">',
      'href="/rutas/"',
      'href="/localizacions/" aria-current="page"',
      'href="/metodoloxia/"',
      'href="/fontes-e-licenzas/"',
      'href="/privacidade-e-condicions/"',
      'href="/estado-do-servizo/"',
      '<section aria-labelledby="methodology-heading">',
      'Como valoramos as condicións',
      'MeteoGalicia (MeteoSIX)',
      '<noscript>A consulta dunha localización necesita JavaScript.',
    ],
    forbidden: locationEntryForbidden,
  },
  {
    path: '/es/localizaciones/index.html',
    requestPath: '/es/localizaciones/',
    lang: 'es',
    canonical: 'https://saefora.com/es/localizaciones/',
    alternateLanguage: 'gl',
    alternate: 'https://saefora.com/localizacions/',
    content: [
      '<meta name="referrer" content="same-origin">',
      'Consultar el tiempo en una localización',
      'Se valoran las condiciones para el senderismo en un único punto de Galicia',
      'Una categoría favorable no garantiza el tiempo futuro',
      'Que no haya aviso de nieve no significa que no haya nieve.',
      '<nav aria-label="Secciones">',
      'href="/es/rutas/"',
      'href="/es/localizaciones/" aria-current="page"',
      'href="/es/metodologia/"',
      'href="/es/fuentes-y-licencias/"',
      'href="/es/privacidad-y-condiciones/"',
      'href="/es/estado-del-servicio/"',
      '<section aria-labelledby="methodology-heading">',
      'Cómo valoramos las condiciones',
      'MeteoGalicia (MeteoSIX)',
      '<noscript>La consulta de una localización necesita JavaScript.',
    ],
    forbidden: locationEntryForbidden,
  },
]

async function verifyStaticArtifact() {
  for (const page of pages) {
    const documentPath = resolve(staticDirectory, `.${page.path}`)
    try {
      const document = await readFile(documentPath, 'utf8')
      requireMetadata(document, page)
      requireLandmarks(document, page.path)
      requireDocumentContent(document, page.content, page.path)
      const checkedDocument = page.navigation ? withoutCatalogueNavigation(document, page) : document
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
