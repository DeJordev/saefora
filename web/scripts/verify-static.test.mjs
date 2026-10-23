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

test('accepts a complete artifact with both location entries', async (t) => {
  const root = await writeArtifact(t, validArtifact())

  assert.deepEqual(await verify(root), { exitCode: 0, stderr: '' })
})

test('accepts location landmarks that carry attributes', async (t) => {
  const files = validArtifact()
  replaceInLocation('<main>', '<main id="contido">')(files)
  replaceInLocation('<header>', '<header class="cabeceira">')(files)
  const root = await writeArtifact(t, files)

  assert.deepEqual(await verify(root), { exitCode: 0, stderr: '' })
})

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
