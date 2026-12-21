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
    + '<style>@layer reset, theme, tokens, base, layout, components, utilities;</style><style>@layer components{.site-brand{color:inherit}}</style>'
    + '<script type="module" src="/_nuxt/entry.js" crossorigin></script>'
    + `<link rel="canonical" href="${canonical}">`
    + `<link rel="alternate" hreflang="${alternateLanguage}" href="${alternate}">`
    + `${head}</head><body><div id="__nuxt">${body}</div></body></html>`
}

// The fixtures spell the chrome out literally, independently of the
// verifier's own expectation builder.
const sections = {
  home: { gl: '/', es: '/es/' },
  routes: { gl: '/rutas/', es: '/es/rutas/' },
  locations: { gl: '/localizacions/', es: '/es/localizaciones/' },
  methodology: { gl: '/metodoloxia/', es: '/es/metodologia/' },
  sources: { gl: '/fontes-e-licenzas/', es: '/es/fuentes-y-licencias/' },
  privacy: { gl: '/privacidade-e-condicions/', es: '/es/privacidad-y-condiciones/' },
  status: { gl: '/estado-do-servizo/', es: '/es/estado-del-servicio/' },
}

const current = (section, link) => (section === link ? ' aria-current="page"' : '')

const brandMark = '<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false" class="site-brand-mark"><path d="m3 18 5.5-9.5L13 15l3.5-5L21 18H3Z"></path></svg>'

const globe = '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M12 2a10 10 0 1 0 0 20 10 10 0 1 0 0-20M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20M2 12h20"></path></svg>'
const chevron = '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false" class="language-switch-chevron"><path d="m6 9 6 6 6-6"></path></svg>'

function header(locale, section) {
  const entries = locale === 'gl'
    ? `<li><strong lang="gl" aria-current="true">Galego</strong></li><li><a href="${sections[section].es}" hreflang="es" lang="es">Español</a></li>`
    : `<li><a href="${sections[section].gl}" hreflang="gl" lang="gl">Galego</a></li><li><strong lang="es" aria-current="true">Español</strong></li>`
  const summary = `<summary>${globe}<span class="visually-hidden">Idioma: </span><span>${locale.toUpperCase()}</span>${chevron}</summary>`
  const controls = `<div class="site-header-controls"><details class="language-switch">${summary}<ul><!--[-->${entries}<!--]--></ul></details><span class="site-header-theme-placeholder" aria-hidden="true"></span></div>`
  return locale === 'gl'
    ? `<header class="site-header"><a class="site-brand" href="/">${brandMark}<span>Sae Fora</span></a><nav aria-label="Seccións"><ul>`
      + `<li><a href="/rutas/"${current(section, 'routes')}>Rutas</a></li>`
      + `<li><a href="/localizacions/"${current(section, 'locations')}>Localizacións</a></li>`
      + '<li><a href="/observacions/">Observacións</a></li></ul></nav>'
      + `${controls}</header>`
    : `<header class="site-header"><a class="site-brand" href="/es/">${brandMark}<span>Sae Fora</span></a><nav aria-label="Secciones"><ul>`
      + `<li><a href="/es/rutas/"${current(section, 'routes')}>Rutas</a></li>`
      + `<li><a href="/es/localizaciones/"${current(section, 'locations')}>Localizaciones</a></li>`
      + '<li><a href="/es/observaciones/">Observaciones</a></li></ul></nav>'
      + `${controls}</header>`
}

function footer(locale, section) {
  return locale === 'gl'
    ? '<footer class="site-footer"><nav aria-label="Sobre o servizo"><ul>'
      + `<li><a href="/metodoloxia/"${current(section, 'methodology')}>Metodoloxía</a></li>`
      + `<li><a href="/fontes-e-licenzas/"${current(section, 'sources')}>Fontes e licenzas</a></li>`
      + `<li><a href="/privacidade-e-condicions/"${current(section, 'privacy')}>Privacidade e condicións</a></li>`
      + `<li><a href="/estado-do-servizo/"${current(section, 'status')}>Estado do servizo</a></li></ul></nav>`
      + '<div class="site-footer-meta">'
      + '<p class="site-attribution"><a href="/fontes-e-licenzas/">Predición: MeteoSIX (MeteoGalicia) · Observacións: MeteoGalicia · Cartografía: IGN</a></p>'
      + '<p class="site-footer-brand">Sae Fora</p></div></footer>'
    : '<footer class="site-footer"><nav aria-label="Sobre el servicio"><ul>'
      + `<li><a href="/es/metodologia/"${current(section, 'methodology')}>Metodología</a></li>`
      + `<li><a href="/es/fuentes-y-licencias/"${current(section, 'sources')}>Fuentes y licencias</a></li>`
      + `<li><a href="/es/privacidad-y-condiciones/"${current(section, 'privacy')}>Privacidad y condiciones</a></li>`
      + `<li><a href="/es/estado-del-servicio/"${current(section, 'status')}>Estado del servicio</a></li></ul></nav>`
      + '<div class="site-footer-meta">'
      + '<p class="site-attribution"><a href="/es/fuentes-y-licencias/">Predicción: MeteoSIX (MeteoGalicia) · Observaciones: MeteoGalicia · Cartografía: IGN</a></p>'
      + '<p class="site-footer-brand">Sae Fora</p></div></footer>'
}

const mainContent = {
  home: {
    gl: '<h1>Sae Fora</h1><p>Consulta o tempo previsto para saír camiñar por Galicia e mira que condicións atoparás en cada tramo.</p>'
      + '<ul><li><a href="/rutas/">Escoller unha ruta</a></li><li><a href="/localizacions/">Consultar un punto</a></li></ul>'
      + '<p><a href="/observacions/">Ver as observacións históricas</a></p>'
      + '<p>As valoracións axúdanche a ler a predición, pero non garanten o tempo nin que a saída sexa segura. <a href="/metodoloxia/">Como valoramos as condicións</a></p>',
    es: '<h1>Sae Fora</h1><p>Consulta el tiempo previsto para salir a caminar por Galicia y mira qué condiciones encontrarás en cada tramo.</p>'
      + '<ul><li><a href="/es/rutas/">Elegir una ruta</a></li><li><a href="/es/localizaciones/">Consultar un punto</a></li></ul>'
      + '<p><a href="/es/observaciones/">Ver las observaciones históricas</a></p>'
      + '<p>Las valoraciones te ayudan a leer la predicción, pero no garantizan el tiempo ni que la salida sea segura. <a href="/es/metodologia/">Cómo valoramos las condiciones</a></p>',
  },
  routes: {
    gl: '<h1>Rutas de sendeirismo</h1><p>Cargando as rutas.</p>',
    es: '<h1>Rutas de senderismo</h1><p>Cargando las rutas.</p>',
  },
  locations: {
    gl: '<h1>Consultar o tempo nunha localización</h1>'
      + '<p>Escolle un punto de Galicia para consultar as condicións para o sendeirismo.</p>'
      + '<p>Unha categoría favorable non garante o tempo futuro nin certifica que a actividade sexa segura.</p>'
      + '<p>Que non haxa aviso de neve non significa que non haxa neve.</p>'
      + '<noscript>A consulta dunha localización necesita JavaScript. Esta páxina explica igualmente.</noscript>'
      + '<section aria-labelledby="methodology-heading"><h2 id="methodology-heading">Como valoramos as condicións</h2>'
      + '<p>Os datos proceden de MeteoGalicia (MeteoSIX).</p></section>',
    es: '<h1>Consultar el tiempo en una localización</h1>'
      + '<p>Elige un punto de Galicia para consultar las condiciones para el senderismo.</p>'
      + '<p>Una categoría favorable no garantiza el tiempo futuro ni certifica que la actividad sea segura.</p>'
      + '<p>Que no haya aviso de nieve no significa que no haya nieve.</p>'
      + '<noscript>La consulta de una localización necesita JavaScript. Esta página explica igualmente.</noscript>'
      + '<section aria-labelledby="methodology-heading"><h2 id="methodology-heading">Cómo valoramos las condiciones</h2>'
      + '<p>Los datos proceden de MeteoGalicia (MeteoSIX).</p></section>',
  },
  methodology: { gl: '<h1>Metodoloxía</h1>', es: '<h1>Metodología</h1>' },
  sources: { gl: '<h1>Fontes e licenzas</h1>', es: '<h1>Fuentes y licencias</h1>' },
  privacy: { gl: '<h1>Privacidade e condicións</h1>', es: '<h1>Privacidad y condiciones</h1>' },
  status: { gl: '<h1>Estado do servizo</h1>', es: '<h1>Estado del servicio</h1>' },
}

// A complete artifact that satisfies every page the verifier requires.
function validArtifact() {
  const files = { '_nuxt/entry.js': 'export {}' }
  for (const [section, paths] of Object.entries(sections)) {
    for (const locale of ['gl', 'es']) {
      const other = locale === 'gl' ? 'es' : 'gl'
      const directory = paths[locale].slice(1)
      files[`${directory}index.html`] = staticDocument({
        lang: locale,
        canonical: `https://saefora.com${paths[locale]}`,
        alternateLanguage: other,
        alternate: `https://saefora.com${paths[other]}`,
        head: section === 'locations' ? '<meta name="referrer" content="same-origin">' : '',
        body: `<div class="site">${header(locale, section)}<main id="main-content">${mainContent[section][locale]}</main>${footer(locale, section)}</div>`,
      })
      files[`${directory}_payload.json`] = '[{}]'
    }
  }
  return files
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

const replaceInHome = (search, replacement) => replaceIn('index.html', search, replacement)
const replaceInLocation = (search, replacement) => replaceIn('localizacions/index.html', search, replacement)
const replaceInSpanishLocation = (search, replacement) => replaceIn('es/localizaciones/index.html', search, replacement)
const replaceInCatalogue = (search, replacement) => replaceIn('rutas/index.html', search, replacement)
const replaceInSpanishCatalogue = (search, replacement) => replaceIn('es/rutas/index.html', search, replacement)

const catalogueNavigation = header('gl', 'routes').match(/<nav\b.*<\/nav>/)[0]
const spanishCatalogueNavigation = header('es', 'routes').match(/<nav\b.*<\/nav>/)[0]

test('accepts a complete artifact with the home, catalogue, location and editorial pages', async (t) => {
  const root = await writeArtifact(t, validArtifact())

  assert.deepEqual(await verify(root), { exitCode: 0, stderr: '' })
})

test('accepts location landmarks that carry attributes', async (t) => {
  const files = validArtifact()
  replaceInLocation('<main id="main-content">', '<main id="main-content" class="contido">')(files)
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

const chromeMismatch = (path) => new RegExp(`${path.replaceAll('/', '\\/').replaceAll('.', '\\.')} does not contain its exact site header and footer once`)
const otherNavigation = (path) => new RegExp(`${path.replaceAll('/', '\\/').replaceAll('.', '\\.')} contains navigation other than its exact site navigation`)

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
    name: 'missing Spanish home document',
    mutate: (files) => { delete files['es/index.html'] },
    message: /Static output is missing: .*es\/index\.html/,
  },
  {
    name: 'missing editorial document',
    mutate: (files) => { delete files['es/estado-del-servicio/index.html'] },
    message: /Static output is missing: .*es\/estado-del-servicio\/index\.html/,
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
    mutate: replaceInLocation('hreflang="es" href="https://saefora.com/es/localizaciones/"', 'hreflang="en" href="https://saefora.com/es/localizaciones/"'),
    message: /\/localizacions\/index\.html does not contain "rel=\\"alternate\\" hreflang=\\"es\\"/,
  },
  {
    name: 'missing referrer policy',
    mutate: replaceInLocation('<meta name="referrer" content="same-origin">', ''),
    message: /does not contain "<meta name=\\"referrer\\" content=\\"same-origin\\">"/,
  },
  {
    name: 'missing explanation',
    mutate: replaceInLocation('un punto de Galicia', 'un lugar'),
    message: /does not contain "Escolle un punto de Galicia para consultar as condicións para o sendeirismo"/,
  },
  {
    name: 'missing uncertainty statement',
    mutate: replaceInLocation('non garante o tempo futuro', 'garante o tempo'),
    message: /does not contain "Unha categoría favorable non garante o tempo futuro"/,
  },
  {
    name: 'missing current navigation',
    mutate: replaceInLocation(' aria-current="page"', ''),
    message: chromeMismatch('/localizacions/index.html'),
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
    mutate: replaceInLocation('<footer class="site-footer">', '<main id="extra"></main><footer class="site-footer">'),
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
    mutate: replaceInSpanishLocation('hreflang="gl" href="https://saefora.com/localizacions/"', 'hreflang="en" href="https://saefora.com/localizacions/"'),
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
    message: chromeMismatch('/es/localizaciones/index.html'),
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
    name: 'a route list in the catalogue shell beside the site navigation',
    mutate: replaceInCatalogue('</main>', '<ul><li>Ruta do Pindo</li></ul></main>'),
    message: /\/rutas\/index\.html must not contain <ul/,
  },
  {
    name: 'route facts in a Spanish catalogue list beside the site navigation',
    mutate: replaceInSpanishCatalogue('</main>', '<dl><dt>Distancia</dt><dd>12 km</dd></dl></main>'),
    message: /\/es\/rutas\/index\.html must not contain <dl/,
  },
  {
    name: 'a detail link outside main beside the site navigation',
    mutate: replaceInCatalogue('</main>', '</main><a href="/rutas/pindo/">Pindo</a>'),
    message: /\/rutas\/index\.html must not contain .*rutas/,
  },
  {
    name: 'a Spanish detail link outside main beside the site navigation',
    mutate: replaceInSpanishCatalogue('</main>', '</main><a href="/es/rutas/pindo/">Pindo</a>'),
    message: /\/es\/rutas\/index\.html must not contain .*rutas/,
  },
  {
    name: 'a detail link inside the footer',
    mutate: replaceInCatalogue('<p class="site-footer-brand">', '<a href="/rutas/pindo/">Pindo</a><p class="site-footer-brand">'),
    message: chromeMismatch('/rutas/index.html'),
  },
  {
    name: 'a detail link inside a fake section navigation',
    mutate: replaceInCatalogue('<main id="main-content">', '<main id="main-content">' + catalogueNavigation.replace('</ul>', '<li><a href="/rutas/pindo/">Pindo</a></li></ul>')),
    message: otherNavigation('/rutas/index.html'),
  },
  {
    name: 'an extra link in the section navigation',
    mutate: replaceInSpanishCatalogue(spanishCatalogueNavigation, spanishCatalogueNavigation.replace('</ul>', '<li><a href="https://example.com/">Externo</a></li></ul>')),
    message: chromeMismatch('/es/rutas/index.html'),
  },
  {
    name: 'Galician section navigation on the Spanish catalogue',
    mutate: replaceInSpanishCatalogue(spanishCatalogueNavigation, catalogueNavigation),
    message: chromeMismatch('/es/rutas/index.html'),
  },
  {
    name: 'section navigation that marks Locations as current on the catalogue',
    mutate: replaceInCatalogue(catalogueNavigation, catalogueNavigation
      .replace(' aria-current="page"', '')
      .replace('href="/localizacions/"', 'href="/localizacions/" aria-current="page"')),
    message: chromeMismatch('/rutas/index.html'),
  },
  {
    name: 'a second section navigation',
    mutate: replaceInCatalogue('</main>', `${catalogueNavigation}</main>`),
    message: otherNavigation('/rutas/index.html'),
  },
  {
    name: 'an unclosed section navigation',
    mutate: replaceInCatalogue(catalogueNavigation, catalogueNavigation.replace('</nav>', '')),
    message: chromeMismatch('/rutas/index.html'),
  },
  {
    name: 'site navigation that carries component scope attributes',
    mutate: replaceInCatalogue(catalogueNavigation, catalogueNavigation.replace(/<(nav|ul|li|a)\b([^>]*)>/g, '<$1$2 data-v-0a1b2c3d>')),
    message: chromeMismatch('/rutas/index.html'),
  },
  {
    name: 'a language switch pointing to another page',
    mutate: replaceInCatalogue('<a href="/es/rutas/" hreflang="es"', '<a href="/es/rutas/pindo/" hreflang="es"'),
    message: chromeMismatch('/rutas/index.html'),
  },
  {
    name: 'component styles declared before the layer order',
    mutate: replaceInCatalogue('<style>@layer reset, theme, tokens, base, layout, components, utilities;</style>', ''),
    message: /\/rutas\/index\.html must declare "@layer reset, theme, tokens, base, layout, components, utilities;" before any other layer/,
  },
  {
    name: 'route facts copied into the catalogue payload',
    mutate: (files) => { files['rutas/_payload.json'] = '[{"distanceMeters":12000}]' },
    message: /\/rutas\/_payload\.json must not contain distanceMeters/,
  },
  {
    name: 'a home page without its methodology note',
    mutate: replaceInHome('As valoracións axúdanche a ler a predición, pero non garanten o tempo nin que a saída sexa segura.', ''),
    message: /\/index\.html does not contain "As valoracións axúdanche/,
  },
  {
    name: 'a safety promise on the home page',
    mutate: replaceInHome('<h1>Sae Fora</h1>', '<h1>Sae Fora</h1><p>Garantimos a túa seguridade.</p>'),
    message: /\/index\.html must not contain seguridade/,
  },
  {
    name: 'an editorial page without its heading',
    mutate: replaceIn('es/metodologia/index.html', '<h1>Metodología</h1>', '<h1>Otra página</h1>'),
    message: /\/es\/metodologia\/index\.html does not contain "<h1>Metodología<\/h1>"/,
  },
  {
    name: 'the current editorial page unmarked in the footer',
    mutate: replaceIn('fontes-e-licenzas/index.html', '<a href="/fontes-e-licenzas/" aria-current="page">', '<a href="/fontes-e-licenzas/">'),
    message: chromeMismatch('/fontes-e-licenzas/index.html'),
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
