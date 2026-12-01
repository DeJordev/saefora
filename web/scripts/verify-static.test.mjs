import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

const verifierPath = fileURLToPath(new URL('./verify-static.mjs', import.meta.url))
const runFile = promisify(execFile)

function staticDocument({ lang, canonical, alternateLanguage, alternate, head = '', body }) {
  return `<!DOCTYPE html><html  lang="${lang}"><head><title>Sae Fora</title>`
    + '<script type="module" src="/_nuxt/entry.js" crossorigin></script>'
    + `<link rel="canonical" href="${canonical}">`
    + `<link rel="alternate" hreflang="${alternateLanguage}" href="${alternate}">`
    + `${head}</head><body><div id="__nuxt">${body}</div></body></html>`
}

const locationBody = '<header>Sae Fora <nav aria-label="Seccións"><ul>'
  + '<li><a href="/rutas/">Rutas</a></li>'
  + '<li><a href="/localizacions/" aria-current="page">Localizacións</a></li>'
  + '<li><a href="/metodoloxia/">Metodoloxía</a></li>'
  + '<li><a href="/fontes-e-licenzas/">Fontes e licenzas</a></li>'
  + '<li><a href="/privacidade-e-condicions/">Privacidade e condicións</a></li><li><a href="/estado-do-servizo/">Estado do servizo</a></li>'
  + '</ul></nav></header><main><h1>Consultar o tempo nunha localización</h1>'
  + '<p>Valóranse as condicións para o sendeirismo nun único punto de Galicia, durante xanelas.</p>'
  + '<p>Unha categoría favorable non garante o tempo futuro nin certifica que a actividade sexa segura.</p>'
  + '<p>Que non haxa aviso de neve non significa que non haxa neve.</p>'
  + '<noscript>A consulta dunha localización necesita JavaScript. Esta páxina explica igualmente.</noscript>'
  + '<section aria-labelledby="methodology-heading"><h2 id="methodology-heading">Como valoramos as condicións</h2>'
  + '<p>Os datos proceden de MeteoGalicia (MeteoSIX).</p></section></main><footer></footer>'

const spanishLocationBody = '<header>Sae Fora <nav aria-label="Secciones"><ul>'
  + '<li><a href="/es/rutas/">Rutas</a></li>'
  + '<li><a href="/es/localizaciones/" aria-current="page">Localizaciones</a></li>'
  + '<li><a href="/es/metodologia/">Metodología</a></li>'
  + '<li><a href="/es/fuentes-y-licencias/">Fuentes y licencias</a></li>'
  + '<li><a href="/es/privacidad-y-condiciones/">Privacidad y condiciones</a></li><li><a href="/es/estado-del-servicio/">Estado del servicio</a></li>'
  + '</ul></nav></header><main><h1>Consultar el tiempo en una localización</h1>'
  + '<p>Se valoran las condiciones para el senderismo en un único punto de Galicia, durante ventanas.</p>'
  + '<p>Una categoría favorable no garantiza el tiempo futuro ni certifica que la actividad sea segura.</p>'
  + '<p>Que no haya aviso de nieve no significa que no haya nieve.</p>'
  + '<noscript>La consulta de una localización necesita JavaScript. Esta página explica igualmente.</noscript>'
  + '<section aria-labelledby="methodology-heading"><h2 id="methodology-heading">Cómo valoramos las condiciones</h2>'
  + '<p>Los datos proceden de MeteoGalicia (MeteoSIX).</p></section></main><footer></footer>'

// A complete artifact that satisfies every page the verifier requires.
function validArtifact() {
  return {
    'index.html': staticDocument({
      lang: 'gl',
      canonical: 'https://saefora.com/rutas/',
      alternateLanguage: 'es',
      alternate: 'https://saefora.com/es/rutas/',
      body: '<header>Sae Fora</header><main><p>Información meteorolóxica para escoller rutas de sendeirismo e entender as condicións previstas.</p>'
        + '<a href="/rutas/">Ir ao catálogo de rutas</a></main><footer></footer>',
    }),
    'es/index.html': staticDocument({
      lang: 'es',
      canonical: 'https://saefora.com/es/rutas/',
      alternateLanguage: 'gl',
      alternate: 'https://saefora.com/rutas/',
      body: '<header>Sae Fora</header><main><p>Información meteorológica para elegir rutas de senderismo y entender las condiciones previstas.</p>'
        + '<a href="/es/rutas/">Ir al catálogo de rutas</a></main><footer></footer>',
    }),
    'rutas/index.html': staticDocument({
      lang: 'gl',
      canonical: 'https://saefora.com/rutas/',
      alternateLanguage: 'es',
      alternate: 'https://saefora.com/es/rutas/',
      body: '<header>Sae Fora</header><main><h1>Rutas de sendeirismo</h1><p>Cargando as rutas.</p></main><footer></footer>',
    }),
    'es/rutas/index.html': staticDocument({
      lang: 'es',
      canonical: 'https://saefora.com/es/rutas/',
      alternateLanguage: 'gl',
      alternate: 'https://saefora.com/rutas/',
      body: '<header>Sae Fora</header><main><h1>Rutas de senderismo</h1><p>Cargando las rutas.</p></main><footer></footer>',
    }),
    'localizacions/index.html': staticDocument({
      lang: 'gl',
      canonical: 'https://saefora.com/localizacions/',
      alternateLanguage: 'es',
      alternate: 'https://saefora.com/es/localizaciones/',
      head: '<meta name="referrer" content="same-origin">',
      body: locationBody,
    }),
    'es/localizaciones/index.html': staticDocument({
      lang: 'es',
      canonical: 'https://saefora.com/es/localizaciones/',
      alternateLanguage: 'gl',
      alternate: 'https://saefora.com/localizacions/',
      head: '<meta name="referrer" content="same-origin">',
      body: spanishLocationBody,
    }),
    '_payload.json': '[{}]',
    'es/_payload.json': '[{}]',
    'rutas/_payload.json': '[{}]',
    'es/rutas/_payload.json': '[{}]',
    'localizacions/_payload.json': '[{}]',
    'es/localizaciones/_payload.json': '[{}]',
    '_nuxt/entry.js': 'export {}',
  }
}

async function writeArtifact(t, files) {
  const root = await mkdtemp(join(tmpdir(), 'saefora-verify-static-'))
  t.after(() => rm(root, { recursive: true, force: true }))
  for (const [path, content] of Object.entries(files)) {
    const filePath = join(root, '.output/public', path)
    await mkdir(dirname(filePath), { recursive: true })
    await writeFile(filePath, content)
  }
  return root
}

// The verifier resolves .output/public from its working directory, so each
// fixture runs it as a bounded child process rooted in its own artifact.
async function verify(root) {
  try {
    await runFile(process.execPath, [verifierPath], { cwd: root, timeout: 15_000 })
    return { exitCode: 0, stderr: '' }
  } catch (error) {
    if (typeof error.code !== 'number') {
      throw error
    }
    return { exitCode: error.code, stderr: error.stderr }
  }
}

function replaceIn(path, search, replacement) {
  return (files) => {
    const document = files[path]
    assert.ok(document.includes(search), `fixture must contain ${search}`)
    files[path] = document.replace(search, replacement)
  }
}

const replaceInLocation = (search, replacement) => replaceIn('localizacions/index.html', search, replacement)
const replaceInSpanishLocation = (search, replacement) => replaceIn('es/localizaciones/index.html', search, replacement)
const replaceInCatalogue = (search, replacement) => replaceIn('rutas/index.html', search, replacement)
const replaceInSpanishCatalogue = (search, replacement) => replaceIn('es/rutas/index.html', search, replacement)

const catalogueNavigation = '<nav aria-label="Seccións"><ul>'
  + '<li><a href="/rutas/" aria-current="page">Rutas</a></li>'
  + '<li><a href="/localizacions/">Localizacións</a></li>'
  + '<li><a href="/metodoloxia/">Metodoloxía</a></li>'
  + '<li><a href="/fontes-e-licenzas/">Fontes e licenzas</a></li>'
  + '<li><a href="/privacidade-e-condicions/">Privacidade e condicións</a></li><li><a href="/estado-do-servizo/">Estado do servizo</a></li></ul></nav>'
const spanishCatalogueNavigation = '<nav aria-label="Secciones"><ul>'
  + '<li><a href="/es/rutas/" aria-current="page">Rutas</a></li>'
  + '<li><a href="/es/localizaciones/">Localizaciones</a></li>'
  + '<li><a href="/es/metodologia/">Metodología</a></li>'
  + '<li><a href="/es/fuentes-y-licencias/">Fuentes y licencias</a></li>'
  + '<li><a href="/es/privacidad-y-condiciones/">Privacidad y condiciones</a></li><li><a href="/es/estado-del-servicio/">Estado del servicio</a></li></ul></nav>'

// The shared navigation renders before the page's own landmarks.
function withCatalogueNavigation(files) {
  replaceInCatalogue('<header>', `${catalogueNavigation}<header>`)(files)
  replaceInSpanishCatalogue('<header>', `${spanishCatalogueNavigation}<header>`)(files)
}

test('accepts a complete artifact with both location entries', async (t) => {
  const root = await writeArtifact(t, validArtifact())

  assert.deepEqual(await verify(root), { exitCode: 0, stderr: '' })
})

test('accepts catalogues with their exact section navigation', async (t) => {
  const files = validArtifact()
  withCatalogueNavigation(files)
  const root = await writeArtifact(t, files)

  assert.deepEqual(await verify(root), { exitCode: 0, stderr: '' })
})

test('accepts section navigation that carries component scope attributes', async (t) => {
  const files = validArtifact()
  const scoped = catalogueNavigation.replace(/<(nav|ul|li|a)\b([^>]*)>/g, '<$1$2 data-v-0a1b2c3d>')
  replaceInCatalogue('<header>', `${scoped}<header>`)(files)
  const root = await writeArtifact(t, files)

  assert.deepEqual(await verify(root), { exitCode: 0, stderr: '' })
})

test('accepts location landmarks that carry attributes', async (t) => {
  const files = validArtifact()
  replaceInLocation('<main>', '<main id="contido">')(files)
  replaceInLocation('<header>', '<header class="cabeceira">')(files)
  const root = await writeArtifact(t, files)

  assert.deepEqual(await verify(root), { exitCode: 0, stderr: '' })
})

// Nuxt must hydrate these generic entries at the browser's query/fragment,
// rather than temporarily replacing it with their generated path.
for (const path of ['localizacions', 'es/localizaciones']) {
  test(`rejects a rendered hydration path in ${path}`, async (t) => {
    const files = validArtifact()
    files[`${path}/index.html`] += `<script type="application/json" id="__NUXT_DATA__">[{"path":1},"/${path}"]</script>`
    const root = await writeArtifact(t, files)
    const result = await verify(root)
    assert.equal(result.exitCode, 1)
    assert.match(result.stderr, /must not contain/)
  })

  test(`accepts an undefined hydration path in ${path}`, async (t) => {
    const files = validArtifact()
    files[`${path}/index.html`] += '<script type="application/json" id="__NUXT_DATA__">[{"path":-1}]</script>'
    const root = await writeArtifact(t, files)
    assert.deepEqual(await verify(root), { exitCode: 0, stderr: '' })
  })
}

const rejectedArtifacts = [
  {
    name: 'missing location document',
    mutate: (files) => { delete files['localizacions/index.html'] },
    message: /Static output is missing: .*localizacions\/index\.html/,
  },
  {
    name: 'missing location payload',
    mutate: (files) => { delete files['localizacions/_payload.json'] },
    message: /Static output is missing: .*localizacions\/_payload\.json/,
  },
  {
    name: 'missing catalogue document',
    mutate: (files) => { delete files['rutas/index.html'] },
    message: /Static output is missing: .*rutas\/index\.html/,
  },
  {
    name: 'wrong language',
    mutate: replaceInLocation('lang="gl"', 'lang="es"'),
    message: /\/localizacions\/index\.html does not have lang="gl"/,
  },
  {
    name: 'missing canonical',
    mutate: replaceInLocation('<link rel="canonical" href="https://saefora.com/localizacions/">', ''),
    message: /\/localizacions\/index\.html does not contain "rel=\\"canonical\\"/,
  },
  {
    name: 'duplicated canonical',
    mutate: replaceInLocation('<title>', '<link rel="canonical" href="https://saefora.com/rutas/"><title>'),
    message: /\/localizacions\/index\.html must contain exactly one canonical link/,
  },
  {
    name: 'missing Spanish alternate',
    mutate: replaceInLocation('hreflang="es"', 'hreflang="en"'),
    message: /\/localizacions\/index\.html does not contain "rel=\\"alternate\\" hreflang=\\"es\\"/,
  },
  {
    name: 'missing referrer policy',
    mutate: replaceInLocation('<meta name="referrer" content="same-origin">', ''),
    message: /does not contain "<meta name=\\"referrer\\" content=\\"same-origin\\">"/,
  },
  {
    name: 'missing explanation',
    mutate: replaceInLocation('nun único punto de Galicia', 'nun lugar'),
    message: /does not contain "Valóranse as condicións para o sendeirismo nun único punto de Galicia"/,
  },
  {
    name: 'missing uncertainty statement',
    mutate: replaceInLocation('non garante o tempo futuro', 'garante o tempo'),
    message: /does not contain "Unha categoría favorable non garante o tempo futuro"/,
  },
  {
    name: 'missing current navigation',
    mutate: replaceInLocation(' aria-current="page"', ''),
    message: /does not contain "href=\\"\/localizacions\/\\" aria-current=\\"page\\""/,
  },
  {
    name: 'missing methodology section',
    mutate: replaceInLocation('aria-labelledby="methodology-heading"', ''),
    message: /does not contain "<section aria-labelledby=\\"methodology-heading\\">"/,
  },
  {
    name: 'missing noscript notice',
    mutate: replaceInLocation('<noscript>', '<p>'),
    message: /does not contain "<noscript>A consulta dunha localización necesita JavaScript\."/,
  },
  {
    name: 'duplicated main landmark',
    mutate: replaceInLocation('<footer>', '<main id="extra"></main><footer>'),
    message: /\/localizacions\/index\.html must contain exactly one main landmark/,
  },
  {
    name: 'static consultation control',
    mutate: replaceInLocation('<noscript>', '<form><input name="latitude"></form><noscript>'),
    message: /\/localizacions\/index\.html must not contain .*form/,
  },
  {
    name: 'missing Spanish location document',
    mutate: (files) => { delete files['es/localizaciones/index.html'] },
    message: /Static output is missing: .*es\/localizaciones\/index\.html/,
  },
  {
    name: 'missing Spanish location payload',
    mutate: (files) => { delete files['es/localizaciones/_payload.json'] },
    message: /Static output is missing: .*es\/localizaciones\/_payload\.json/,
  },
  {
    name: 'Galician language on the Spanish location entry',
    mutate: replaceInSpanishLocation('lang="es"', 'lang="gl"'),
    message: /\/es\/localizaciones\/index\.html does not have lang="es"/,
  },
  {
    name: 'a Galician canonical on the Spanish location entry',
    mutate: replaceInSpanishLocation('rel="canonical" href="https://saefora.com/es/localizaciones/"', 'rel="canonical" href="https://saefora.com/localizacions/"'),
    message: /\/es\/localizaciones\/index\.html does not contain "rel=\\"canonical\\" href=\\"https:\/\/saefora\.com\/es\/localizaciones\/\\""/,
  },
  {
    name: 'missing Galician alternate on the Spanish location entry',
    mutate: replaceInSpanishLocation('hreflang="gl"', 'hreflang="en"'),
    message: /\/es\/localizaciones\/index\.html does not contain "rel=\\"alternate\\" hreflang=\\"gl\\"/,
  },
  {
    name: 'missing referrer policy on the Spanish location entry',
    mutate: replaceInSpanishLocation('<meta name="referrer" content="same-origin">', ''),
    message: /\/es\/localizaciones\/index\.html does not contain "<meta name=\\"referrer\\" content=\\"same-origin\\">"/,
  },
  {
    name: 'Galician navigation on the Spanish location entry',
    mutate: replaceInSpanishLocation('href="/es/rutas/"', 'href="/rutas/"'),
    message: /\/es\/localizaciones\/index\.html does not contain "href=\\"\/es\/rutas\/\\""/,
  },
  {
    name: 'missing Spanish noscript notice',
    mutate: replaceInSpanishLocation('<noscript>', '<p>'),
    message: /does not contain "<noscript>La consulta de una localización necesita JavaScript\."/,
  },
  {
    name: 'static consultation control on the Spanish location entry',
    mutate: replaceInSpanishLocation('<noscript>', '<button>Consultar el punto</button><noscript>'),
    message: /\/es\/localizaciones\/index\.html must not contain .*button/,
  },
  {
    name: 'a route list in the catalogue shell',
    mutate: replaceInCatalogue('</main>', '<ul><li>Ruta do Pindo</li></ul></main>'),
    message: /\/rutas\/index\.html must not contain <ul/,
  },
  {
    name: 'a route list in main beside the section navigation',
    mutate: (files) => {
      withCatalogueNavigation(files)
      replaceInCatalogue('</main>', '<ul><li>Ruta do Pindo</li></ul></main>')(files)
    },
    message: /\/rutas\/index\.html must not contain <ul/,
  },
  {
    name: 'route facts in a Spanish catalogue list beside the section navigation',
    mutate: (files) => {
      withCatalogueNavigation(files)
      replaceInSpanishCatalogue('</main>', '<dl><dt>Distancia</dt><dd>12 km</dd></dl></main>')(files)
    },
    message: /\/es\/rutas\/index\.html must not contain <dl/,
  },
  {
    name: 'a detail link outside main beside the section navigation',
    mutate: (files) => {
      withCatalogueNavigation(files)
      replaceInCatalogue('<footer></footer>', '<footer><a href="/rutas/pindo/">Pindo</a></footer>')(files)
    },
    message: /\/rutas\/index\.html must not contain .*rutas/,
  },
  {
    name: 'a Spanish detail link outside main beside the section navigation',
    mutate: (files) => {
      withCatalogueNavigation(files)
      replaceInSpanishCatalogue('<footer></footer>', '<footer><a href="/es/rutas/pindo/">Pindo</a></footer>')(files)
    },
    message: /\/es\/rutas\/index\.html must not contain .*rutas/,
  },
  {
    name: 'a detail link inside a fake section navigation',
    mutate: replaceInCatalogue('<header>', catalogueNavigation.replace('</ul>', '<li><a href="/rutas/pindo/">Pindo</a></li></ul>') + '<header>'),
    message: /\/rutas\/index\.html contains navigation other than its exact section navigation/,
  },
  {
    name: 'an extra link in the section navigation',
    mutate: replaceInSpanishCatalogue('<header>', spanishCatalogueNavigation.replace('</ul>', '<li><a href="https://example.com/">Externo</a></li></ul>') + '<header>'),
    message: /\/es\/rutas\/index\.html contains navigation other than its exact section navigation/,
  },
  {
    name: 'Galician section navigation on the Spanish catalogue',
    mutate: replaceInSpanishCatalogue('<header>', `${catalogueNavigation}<header>`),
    message: /\/es\/rutas\/index\.html contains navigation other than its exact section navigation/,
  },
  {
    name: 'section navigation that marks Locations as current on the catalogue',
    mutate: replaceInCatalogue('<header>', catalogueNavigation
      .replace(' aria-current="page"', '')
      .replace('href="/localizacions/"', 'href="/localizacions/" aria-current="page"') + '<header>'),
    message: /\/rutas\/index\.html contains navigation other than its exact section navigation/,
  },
  {
    name: 'a second section navigation',
    mutate: replaceInCatalogue('<header>', `${catalogueNavigation}${catalogueNavigation}<header>`),
    message: /\/rutas\/index\.html contains navigation other than its exact section navigation/,
  },
  {
    name: 'an unclosed section navigation',
    mutate: replaceInCatalogue('<header>', `${catalogueNavigation.replace('</nav>', '')}<header>`),
    message: /\/rutas\/index\.html contains navigation other than its exact section navigation/,
  },
  {
    name: 'route facts copied into the catalogue payload',
    mutate: (files) => {
      withCatalogueNavigation(files)
      files['rutas/_payload.json'] = '[{"distanceMeters":12000}]'
    },
    message: /\/rutas\/_payload\.json must not contain distanceMeters/,
  },
]

for (const artifact of rejectedArtifacts) {
  test(`rejects an artifact with ${artifact.name}`, async (t) => {
    const files = validArtifact()
    artifact.mutate(files)
    const root = await writeArtifact(t, files)

    const result = await verify(root)

    assert.equal(result.exitCode, 1)
    assert.match(result.stderr, artifact.message)
  })
}
