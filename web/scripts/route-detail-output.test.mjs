import assert from 'node:assert/strict'
import { mkdir, mkdtemp, readdir, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join, relative } from 'node:path'
import test from 'node:test'

import { messages } from '../app/i18n/messages.ts'
import { sourceMessages, sourceReferences } from '../app/trustandmethodology/source-messages.ts'

import { arrangeRouteRelease, SHELL_ROUTE_ID } from './route-detail-output.mjs'

const ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'
const OTHER = '7e9d1c3b-5a2f-4e6d-8c0b-1a3f5e7d9b22'
const TOKEN = `${'A'.repeat(42)}_`
const OTHER_TOKEN = `${'B'.repeat(42)}-`

// Public catalogue directory and artifact prefix of each locale.
const CATALOGUES = ['rutas', 'es/rutas', 'en/routes', 'fr/itineraires', 'de/routen']
const PREFIXES = ['', 'es/', 'en/', 'fr/', 'de/']

function publication(id, token, name) {
  return {
    route: {
      id,
      name: { gl: name, es: `${name} es` },
      shortDescription: { gl: `Descrición de ${name}` },
      rights: { publicAttribution: `Atribución de ${name}` },
    },
    publicationToken: token,
  }
}

const publications = [publication(ID, TOKEN, 'Fervenza <Toxa>'), publication(OTHER, OTHER_TOKEN, 'Outra ruta')]

async function write(root, path, content) {
  await mkdir(dirname(join(root, path)), { recursive: true })
  await writeFile(join(root, path), content)
}

// A catalogue page and payload listing every publication, as generated.
function listingFiles(catalogue, listed) {
  return {
    [`nuxt/public/${catalogue}/index.html`]: listed
      .map(({ route }) => `<a href="/${catalogue}/${route.id}/">${(route.displayName ?? route.name.gl).replace('<', '&lt;').replace('>', '&gt;')}</a>`).join(''),
    [`nuxt/public/${catalogue}/_payload.json`]: JSON.stringify(listed.map(({ route }) => [route.id, route.name, route.displayName])).replaceAll('<', '\\u003C'),
  }
}

// Mirrors the actual `nuxt generate` layout of a route page build.
async function nuxtOutput(t, extra = {}, listed = publications) {
  const root = await mkdtemp(join(tmpdir(), 'saefora-route-output-'))
  t.after(() => rm(root, { recursive: true, force: true }))
  const files = {
    'nuxt/nitro.json': '{}',
    'nuxt/public/index.html': '<h1>Sae Fora</h1>',
    'nuxt/public/_payload.json': '[{}]',
    'nuxt/public/200.html': 'fallback',
    'nuxt/public/404.html': 'not found',
    'nuxt/public/_nuxt/entry.js': 'console.log(1)',
    'nuxt/public/es/index.html': 'inicio',
  }
  for (const [index, catalogue] of CATALOGUES.entries()) {
    const prefix = PREFIXES[index]
    Object.assign(files, listingFiles(catalogue, listed))
    files[`nuxt/public/${catalogue}/${SHELL_ROUTE_ID}/index.html`] = `shell ${prefix}`
    files[`nuxt/public/${catalogue}/${SHELL_ROUTE_ID}/_payload.json`] = '[null]'
    for (const { route, publicationToken } of publications) {
      // Nuxt's payload escapes "<" and "/" as < and /.
      const name = JSON.stringify(route.name.gl).replaceAll('<', '\\u003C')
      files[`nuxt/public/${catalogue}/${route.id}/index.html`] = `<h1>${route.name.gl.replace('<', '&lt;').replace('>', '&gt;')}</h1>`
      files[`nuxt/public/${catalogue}/${route.id}/_payload.json`] = `["${route.id}",${name},"${publicationToken}"]`
    }
  }
  Object.assign(files, extra)
  for (const [path, content] of Object.entries(files)) {
    if (content !== undefined) {
      await write(root, path, content)
    }
  }
  return { root, nuxt: join(root, 'nuxt'), release: join(root, 'release') }
}

async function tree(root) {
  const entries = await readdir(root, { recursive: true, withFileTypes: true })
  return entries.filter((entry) => entry.isFile()).map((entry) => relative(root, join(entry.parentPath, entry.name))).sort()
}

function arrange(paths, overrides = {}) {
  return arrangeRouteRelease({ nuxtOutput: paths.nuxt, releaseDirectory: paths.release, publications, ...overrides })
}

test('confines every route page to token-addressed artifacts and shells outside the public site', async (t) => {
  const paths = await nuxtOutput(t)

  await arrange(paths)

  assert.deepEqual(await tree(join(paths.release, 'artifacts')), PREFIXES.flatMap((prefix) => [
    ...[[ID, TOKEN], [OTHER, OTHER_TOKEN]].flatMap(([id, token]) => [
      `routes/${prefix}${id}/${token}/_payload.json`,
      `routes/${prefix}${id}/${token}/index.html`,
    ]),
    `shell/${prefix}index.html`,
  ]).sort())
  assert.equal(await readFile(join(paths.release, 'artifacts/shell/es/index.html'), 'utf8'), 'shell es/')
  assert.deepEqual(await tree(join(paths.release, 'public')), [
    '200.html', '404.html', '_nuxt/entry.js', '_payload.json', 'es/index.html', 'index.html', 'robots.txt', 'sitemap.xml',
    ...CATALOGUES.flatMap((catalogue) => [`${catalogue}/_payload.json`, `${catalogue}/index.html`]),
  ].sort())
  assert.deepEqual((await readdir(paths.release)).sort(), ['artifacts', 'errors', 'public'])
})

test('writes crawl files that list exactly the published routes under the release origin', async (t) => {
  const paths = await nuxtOutput(t, { 'nuxt/public/sitemap.xml': 'generic sitemap', 'nuxt/public/robots.txt': 'generic robots' })

  await arrange(paths, { siteOrigin: 'https://staging.example.org' })

  const sitemap = await readFile(join(paths.release, 'public/sitemap.xml'), 'utf8')
  const routeLocs = [...sitemap.matchAll(/<loc>([^<]*\/rutas\/[^<]+)<\/loc>/g)].map((match) => match[1])
  assert.deepEqual(routeLocs, [ID, OTHER].flatMap((id) => [
    `https://staging.example.org/rutas/${id}/`,
    `https://staging.example.org/es/rutas/${id}/`,
  ]))
  for (const catalogue of CATALOGUES) {
    assert.ok(sitemap.includes(`<loc>https://staging.example.org/${catalogue}/${ID}/</loc>`))
  }
  assert.doesNotMatch(sitemap, new RegExp(`${TOKEN}|${OTHER_TOKEN}|Toxa|Outra|saefora\\.com`))
  assert.equal(await readFile(join(paths.release, 'public/robots.txt'), 'utf8'),
    'User-agent: *\nAllow: /\n\nSitemap: https://staging.example.org/sitemap.xml\n')
})

test('dates a synced route in the sitemap with the day its source was extracted', async (t) => {
  const listed = [syncedPublication({ source: { url: 'https://source.example/1', extractedOn: '2026-11-20' } }), publications[1]]
  const paths = await nuxtOutput(t, {}, listed)

  await arrange(paths, { publications: listed })

  const sitemap = await readFile(join(paths.release, 'public/sitemap.xml'), 'utf8')
  assert.match(sitemap, new RegExp(`<loc>https://saefora\\.com/rutas/${ID}/</loc>\n    <lastmod>2026-11-20</lastmod>`))
  assert.match(sitemap, /<loc>https:\/\/saefora\.com\/rutas\/<\/loc>\n {4}<lastmod>2026-11-20<\/lastmod>/)
  assert.doesNotMatch(sitemap, new RegExp(`rutas/${OTHER}/</loc>\n    <lastmod>`))
})

for (const [key, head] of [
  ['title', (id) => `<title>Ruta do Río</title><meta name="description" content="${id}">`],
  ['description', (id) => `<title>${id}</title><meta name="description" content="Ruta do Río">`],
]) {
  test(`fails when two route pages share their ${key}`, async (t) => {
    const paths = await nuxtOutput(t, Object.fromEntries([ID, OTHER].map((id) => (
      [`nuxt/public/es/rutas/${id}/index.html`, `<html><head>${head(id)}</head><body></body></html>`]))))

    await assert.rejects(arrange(paths), new RegExp(`route page output: /es/rutas/${OTHER}/ ${key}: same as /es/rutas/${ID}/`))
  })
}

test('defaults the crawl files to the production origin', async (t) => {
  const paths = await nuxtOutput(t)

  await arrange(paths)

  assert.match(await readFile(join(paths.release, 'public/sitemap.xml'), 'utf8'), new RegExp(`<loc>https://saefora\\.com/rutas/${ID}/</loc>`))
  assert.match(await readFile(join(paths.release, 'public/robots.txt'), 'utf8'), /^Sitemap: https:\/\/saefora\.com\/sitemap\.xml$/m)
})

test('rejects an invalid origin before moving any route page', async (t) => {
  const paths = await nuxtOutput(t)

  await assert.rejects(arrange(paths, { siteOrigin: 'https://saefora.com/' }), /SAEFORA_SITE_ORIGIN/)

  assert.ok((await tree(paths.nuxt)).includes(`public/rutas/${ID}/index.html`))
})

test('still rejects a route id left in the generic sitemap before writing its own', async (t) => {
  const paths = await nuxtOutput(t, { 'nuxt/public/sitemap.xml': `<loc>https://saefora.com/rutas/${ID}/</loc>` })

  await assert.rejects(arrange(paths), /route data outside its guarded artifact: sitemap\.xml/)
})

test('adds localized route error documents with catalogue and retry links', async (t) => {
  const paths = await nuxtOutput(t)

  await arrange(paths)

  assert.deepEqual(await tree(join(paths.release, 'errors')),
    PREFIXES.flatMap((prefix) => [`${prefix}404.html`, `${prefix}error.html`]).sort())
  for (const [index, prefix] of PREFIXES.entries()) {
    const document = await readFile(join(paths.release, `errors/${prefix}404.html`), 'utf8')
    assert.ok(document.includes(`<a href="/${CATALOGUES[index]}/">`))
  }
  const notFound = await readFile(join(paths.release, 'errors/404.html'), 'utf8')
  assert.match(notFound, /<html lang="gl">/)
  assert.match(notFound, /<h1>Esta ruta non está dispoñible\.<\/h1>/)
  assert.match(notFound, /<a href="\/rutas\/">Volver ao catálogo de rutas<\/a>/)
  assert.doesNotMatch(notFound, /Reintentar/)
  const failure = await readFile(join(paths.release, 'errors/es/error.html'), 'utf8')
  assert.match(failure, /<html lang="es">/)
  assert.match(failure, /<h1>No pudimos cargar la ruta\. Inténtalo de nuevo\.<\/h1>/)
  assert.match(failure, /<a href="">Reintentar<\/a>/)
  assert.match(failure, /<a href="\/es\/rutas\/">Volver al catálogo de rutas<\/a>/)
  assert.doesNotMatch(failure, /<script/)
})

test('arranges an empty catalogue with only the shells', async (t) => {
  const paths = await nuxtOutput(t, {}, [])
  for (const { route } of publications) {
    for (const catalogue of CATALOGUES) {
      await rm(join(paths.nuxt, 'public', catalogue, route.id), { recursive: true })
    }
  }

  await arrange(paths, { publications: [] })

  assert.deepEqual(await tree(join(paths.release, 'artifacts')), PREFIXES.map((prefix) => `shell/${prefix}index.html`).sort())
})

test('refuses a route artifact that holds another route’s token', async (t) => {
  const paths = await nuxtOutput(t, { [`nuxt/public/rutas/${ID}/index.html`]: `<a data-token="${OTHER_TOKEN}">` })

  await assert.rejects(arrange(paths), /holds another route’s token/)
})

test('produces the same release from the same output', async (t) => {
  const first = await nuxtOutput(t)
  const second = await nuxtOutput(t)

  await arrange(first)
  await arrange(second, { publications: [...publications].reverse() })

  const files = await tree(first.release)
  assert.deepEqual(await tree(second.release), files)
  for (const file of files) {
    assert.equal(await readFile(join(second.release, file), 'utf8'), await readFile(join(first.release, file), 'utf8'))
  }
})

const leaks = [
  ['a shared asset holding a route name', { 'nuxt/public/_nuxt/entry.js': 'const n = "Fervenza <Toxa>"' }],
  ['a public manifest listing a route id', { 'nuxt/public/_nuxt/builds/meta/x.json': `{"prerendered":["/rutas/${ID}"]}` }],
  ['a catalogue page holding a token', { 'nuxt/public/rutas/index.html': `token ${OTHER_TOKEN}` }],
  ['a catalogue payload holding a token', { 'nuxt/public/de/routen/_payload.json': `["${TOKEN}"]` }],
  ['a catalogue page holding an attribution', { 'nuxt/public/en/routes/index.html': 'Atribución de Outra ruta' }],
  ['a catalogue payload holding a description', { 'nuxt/public/es/rutas/_payload.json': '["Descrición de Outra ruta"]' }],
  ['a file beside a catalogue page holding a route name', { 'nuxt/public/rutas/extra.json': '["Outra ruta"]' }],
  ['a loading shell holding a route name', { [`nuxt/public/rutas/${SHELL_ROUTE_ID}/index.html`]: 'Outra ruta' }],
  ['an HTML-escaped description', { 'nuxt/public/404.html': 'Descrición de Outra ruta' }],
  ['a JSON-escaped name', { 'nuxt/public/_payload.json': '["Fervenza \\u003CToxa>"]' }],
  ['a loading shell holding an attribution', { [`nuxt/public/es/rutas/${SHELL_ROUTE_ID}/index.html`]: 'Atribución de Outra ruta' }],
]

for (const [name, extra] of leaks) {
  test(`fails on ${name}`, async (t) => {
    const paths = await nuxtOutput(t, extra)

    await assert.rejects(arrange(paths), /route data outside its guarded artifact/)
  })
}

test('fails on a catalogue page holding the source address of a synced route', async (t) => {
  const listed = [syncedPublication(), publications[1]]
  const paths = await nuxtOutput(t, { 'nuxt/public/fr/itineraires/_payload.json': '["https://source.example/relation/5434597"]' }, listed)

  await assert.rejects(arrange(paths, { publications: listed }), /route data outside its guarded artifact/)
})

test('accepts a listed name that contains its own description', async (t) => {
  const named = publication(ID, TOKEN, 'Ruta da Pedra Alta')
  named.route.shortDescription.gl = 'Pedra Alta'
  const listed = [named, publications[1]]

  await arrange(await nuxtOutput(t, {}, listed), { publications: listed })
})

const incomplete = [
  ['a catalogue page without the link of a route', { 'nuxt/public/es/rutas/index.html': `<a href="/es/rutas/${ID}/">Fervenza</a>` }],
  ['a missing catalogue page', { 'nuxt/public/fr/itineraires/index.html': undefined }],
  ['a missing German route page', { [`nuxt/public/de/routen/${OTHER}/index.html`]: undefined }],
  ['a page for an unlisted French route', { 'nuxt/public/fr/itineraires/11111111-1111-4111-8111-111111111111/index.html': 'x' }],
  ['a missing route page', { [`nuxt/public/es/rutas/${OTHER}/index.html`]: undefined }],
  ['a missing payload', { [`nuxt/public/rutas/${ID}/_payload.json`]: undefined }],
  ['an extra file in a route page', { [`nuxt/public/rutas/${ID}/extra.js`]: 'x' }],
  ['a route page without its token', { [`nuxt/public/rutas/${ID}/_payload.json`]: `["${ID}"]` }],
  ['a page for an unlisted route', { 'nuxt/public/rutas/11111111-1111-4111-8111-111111111111/index.html': 'x' }],
  ['a missing shell', { [`nuxt/public/rutas/${SHELL_ROUTE_ID}/index.html`]: undefined }],
]

for (const [name, change] of incomplete) {
  test(`fails on ${name}`, async (t) => {
    const paths = await nuxtOutput(t)
    for (const [path, content] of Object.entries(change)) {
      if (content === undefined) {
        await rm(join(paths.root, path))
      } else {
        await write(paths.root, path, content)
      }
    }

    await assert.rejects(arrange(paths), /route page output/)
  })
}

for (const [locale, catalogue] of [['gl', 'rutas'], ['de', 'de/routen']]) {
  test(`accepts ${locale} editorial text also present in the generic interface`, async (t) => {
    const generic = messages[locale]
    const colliding = publication(ID, TOKEN, generic.detail.title)
    colliding.route.shortDescription.gl = generic.detail.loading
    colliding.route.rights.publicAttribution = generic.brand
    const extra = {
      'nuxt/public/_nuxt/entry.js': JSON.stringify(generic),
      [`nuxt/public/${catalogue}/${SHELL_ROUTE_ID}/index.html`]: `<h1>${generic.detail.title}</h1>`,
    }
    const paths = await nuxtOutput(t, extra)
    await arrange(paths, { publications: [colliding, publications[1]] })
    assert.equal(await readFile(join(paths.release, 'public/_nuxt/entry.js'), 'utf8'), JSON.stringify(generic))
  })
}

test('still rejects a publication token beside coincident generic editorial text', async (t) => {
  const colliding = publication(ID, TOKEN, messages.gl.detail.title)
  const paths = await nuxtOutput(t, { 'nuxt/public/_nuxt/entry.js': JSON.stringify([messages.gl, TOKEN]) })
  await assert.rejects(arrange(paths, { publications: [colliding, publications[1]] }), /route data outside its guarded artifact/)
})

function syncedPublication(route = {}) {
  return {
    route: {
      origin: 'synced',
      id: ID,
      name: { text: 'RUTA_DA_PEDRA', lang: 'gl' },
      displayName: 'Ruta da Pedra',
      rights: { publicAttribution: '© Contribuidores da fonte' },
      source: { url: 'https://source.example/relation/5434597' },
      ...route,
    },
    publicationToken: TOKEN,
  }
}

test('arranges a synced route without a description', async (t) => {
  const listed = [syncedPublication(), publications[1]]
  const paths = await nuxtOutput(t, {}, listed)

  await arrange(paths, { publications: listed })

  assert.ok((await tree(join(paths.release, 'artifacts'))).includes(`routes/${ID}/${TOKEN}/index.html`))
})

for (const [name, text] of [
  ['source name', 'RUTA_DA_PEDRA'],
  ['display name', 'Ruta da Pedra'],
  ['description', 'Descrición da fonte'],
  ['attribution', '© Contribuidores da fonte'],
  ['source address', 'https://source.example/relation/5434597'],
]) {
  test(`fails on a shared asset holding the ${name} of a synced route`, async (t) => {
    const paths = await nuxtOutput(t, { 'nuxt/public/_nuxt/entry.js': `const n = "${text}"` })
    const synced = syncedPublication({ shortDescription: { gl: 'Descrición da fonte' } })

    await assert.rejects(
      arrange(paths, { publications: [synced, publications[1]] }),
      /route data outside its guarded artifact/,
    )
  })
}

test('accepts synced route attributions matching the static sources page while rejecting real leaks', async (t) => {
  const xunta = syncedPublication({
    rights: { publicAttribution: 'Fonte dos datos: Xunta de Galicia' },
    source: { url: sourceReferences.caminoIngles },
  })
  const osm = { ...syncedPublication({ id: OTHER, rights: { publicAttribution: '© OpenStreetMap contributors' } }), publicationToken: OTHER_TOKEN }
  const sourcesHTML = {
    'nuxt/public/fontes-e-licenzas/index.html': JSON.stringify([sourceMessages.gl, sourceReferences]),
    'nuxt/public/es/fuentes-y-licencias/index.html': JSON.stringify([sourceMessages.es, sourceReferences]),
  }

  await arrange(await nuxtOutput(t, sourcesHTML), { publications: [xunta, osm] })

  for (const leak of [ID, TOKEN, 'Ruta da Pedra']) {
    const paths = await nuxtOutput(t, { 'nuxt/public/fontes-e-licenzas/index.html': `${sourcesHTML['nuxt/public/fontes-e-licenzas/index.html']} ${leak}` })
    await assert.rejects(arrange(paths, { publications: [xunta, osm] }), /route data outside its guarded artifact/)
  }
})

const CHANTADA = { code: '27016', name: 'Chantada', province: 'Lugo' }
const TERRITORIES = ['sendeirismo', 'es/senderismo', 'en/hiking', 'fr/randonnee', 'de/wandern']

// Two routes in one province and too few for a concello page.
const placed = publications.map(({ route, publicationToken }) => ({ route: { ...route, municipalities: [CHANTADA] }, publicationToken }))

function territoryFiles(listed = placed) {
  const links = TERRITORIES.map((territory, index) => listed
    .map(({ route }) => `<a href="/${CATALOGUES[index]}/${route.id}/">${route.id}</a>`).join(''))
  return Object.fromEntries(TERRITORIES.flatMap((territory, index) => [
    [`nuxt/public/${territory}/index.html`, `<a href="/${territory}/lugo/">Lugo</a>`],
    [`nuxt/public/${territory}/_payload.json`, '[{}]'],
    [`nuxt/public/${territory}/lugo/index.html`, links[index]],
    [`nuxt/public/${territory}/lugo/_payload.json`, JSON.stringify(listed.map(({ route }) => route.id))],
  ]))
}

test('keeps the territory pages public and lists them in the sitemap', async (t) => {
  const listed = [{ ...placed[0], route: { ...placed[0].route, source: { url: 'https://source.example/1', extractedOn: '2026-11-20' } } }, placed[1]]
  const paths = await nuxtOutput(t, territoryFiles(listed), listed)

  await arrange(paths, { publications: listed })

  const files = await tree(join(paths.release, 'public'))
  assert.ok(TERRITORIES.every((territory) => files.includes(`${territory}/lugo/index.html`)))
  const sitemap = await readFile(join(paths.release, 'public/sitemap.xml'), 'utf8')
  for (const territory of TERRITORIES) {
    assert.ok(sitemap.includes(`<loc>https://saefora.com/${territory}/</loc>\n    <lastmod>2026-11-20</lastmod>`))
    assert.ok(sitemap.includes(`<loc>https://saefora.com/${territory}/lugo/</loc>\n    <lastmod>2026-11-20</lastmod>`))
    assert.ok(!sitemap.includes(`${territory}/lugo/chantada/`))
  }
})

for (const [title, extra, failure] of [
  ['a territory page does not link one of its routes', { 'nuxt/public/es/senderismo/lugo/index.html': 'nada' }, /es\/senderismo\/lugo\/ does not link route/],
  ['a territory page is missing', { 'nuxt/public/en/hiking/lugo/index.html': undefined }, /en\/hiking\/lugo\//],
  ['there is an unexpected territory page', { 'nuxt/public/de/wandern/lugo/chantada/index.html': 'x' }, /unexpected route page output: .*de\/wandern/],
  ['a territory page carries a token', { 'nuxt/public/sendeirismo/lugo/_payload.json': TOKEN }, /route data outside its guarded artifact: sendeirismo\/lugo/],
]) {
  test(`fails when ${title}`, async (t) => {
    const paths = await nuxtOutput(t, { ...territoryFiles(), ...extra }, placed)

    await assert.rejects(arrange(paths, { publications: placed }), failure)
  })
}
