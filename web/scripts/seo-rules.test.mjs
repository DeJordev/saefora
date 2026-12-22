import assert from 'node:assert/strict'
import test from 'node:test'

import { duplicateProblems, pageReport, robotsProblems, sitemapProblems, uncheckedPageProblems } from './seo-rules.mjs'

const paths = { gl: '/metodoloxia/', es: '/es/metodologia/', en: '/en/methodology/', fr: '/fr/methodologie/', de: '/de/methodik/' }
const homePaths = { gl: '/', es: '/es/', en: '/en/', fr: '/fr/', de: '/de/' }
const alternatesOf = (byLocale) => Object.fromEntries([...Object.entries(byLocale), ['x-default', byLocale.gl]]
  .map(([language, path]) => [language, `https://saefora.com${path}`]))
const otherLocales = ['es_ES', 'en_GB', 'fr_FR', 'de_DE']
  .map((locale) => `<meta property="og:locale:alternate" content="${locale}">`).join('')
const shareImage = '<meta property="og:image" content="https://saefora.com/share-image.png">'
  + '<meta property="og:image:width" content="1200"><meta property="og:image:height" content="630">'
  + '<meta property="og:image:alt" content="Isotipo de Sae Fora."><meta name="twitter:card" content="summary_large_image">'

function document({
  lang = 'gl',
  title = 'Metodoloxía · Sae Fora',
  description = 'Como valora Sae Fora as condicións.',
  url = 'https://saefora.com/metodoloxia/',
  alternates = alternatesOf(paths),
  extraHead = '',
  body = '<h1>Metodoloxía</h1><h2>Indicadores</h2><h3>Precipitación</h3><h2>Observacións</h2>',
} = {}) {
  const links = Object.entries(alternates)
    .map(([language, href]) => `<link rel="alternate" hreflang="${language}" href="${href}">`).join('')
  return `<!DOCTYPE html><html lang="${lang}"><head><meta charset="utf-8"><title>${title}</title>`
    + `<link rel="canonical" href="${url}">${links}`
    + `<meta name="description" content="${description}">`
    + '<meta property="og:type" content="website"><meta property="og:site_name" content="Sae Fora">'
    + `<meta property="og:title" content="${title}"><meta property="og:description" content="${description}">`
    + `<meta property="og:url" content="${url}"><meta property="og:locale" content="gl_ES">`
    + `${otherLocales}${shareImage}${extraHead}</head><body>${body}</body></html>`
}

const website = '<script type="application/ld+json">{"@context":"https://schema.org","@type":"WebSite","name":"Sae Fora","url":"https://saefora.com/","inLanguage":"gl"}</script>'
const home = (overrides = {}) => document({
  title: 'Tempo para o sendeirismo en Galicia · Sae Fora',
  url: 'https://saefora.com/',
  alternates: alternatesOf(homePaths),
  extraHead: website,
  body: '<h1>Sae Fora</h1><h2>Por onde comezar</h2>',
  ...overrides,
})

const routePaths = { gl: '/rutas/x/', es: '/es/rutas/x/', en: '/en/routes/x/', fr: '/fr/itineraires/x/', de: '/de/routen/x/' }
const breadcrumbData = (...crumbs) => `<script type="application/ld+json">${JSON.stringify({
  '@context': 'https://schema.org',
  '@type': 'BreadcrumbList',
  'itemListElement': crumbs.map(([name, item], index) => ({ '@type': 'ListItem', 'position': index + 1, name, item })),
})}</script>`
const visibleCrumbs = '<nav><ol><li><a href="/rutas/" data-crumb>Rutas</a></li><li><span data-crumb aria-current="page">Muíños &amp; río</span></li></ol></nav>'
const crumbs = [['Rutas', 'https://saefora.com/rutas/'], ['Muíños & río', 'https://saefora.com/rutas/x/']]
const routePage = (overrides) => document({
  url: 'https://saefora.com/rutas/x/',
  alternates: alternatesOf(routePaths),
  extraHead: breadcrumbData(...crumbs),
  body: `${visibleCrumbs}<h1>Muíños</h1>`,
  ...overrides,
})
const routeProblems = (html) => pageReport(html, { locale: 'gl', paths: routePaths, breadcrumbs: true }).problems

const problemsOf = (html, page = { locale: 'gl', paths }) => pageReport(html, page).problems

test('accepts an editorial page that follows every convention', () => {
  assert.deepEqual(problemsOf(document()), [])
})

test('accepts the home page with its WebSite data', () => {
  assert.deepEqual(problemsOf(home(), { locale: 'gl', paths: homePaths, website: true }), [])
})

test('reports the title and description for duplicate detection', () => {
  const report = pageReport(document({ title: 'Metodoloxía &amp; fontes · Sae Fora' }), { locale: 'gl', paths })
  assert.equal(report.title, 'Metodoloxía & fontes · Sae Fora')
  assert.equal(report.description, 'Como valora Sae Fora as condicións.')
})

const defects = [
  ['the wrong language', document({ lang: 'es' }), /lang: expected "gl"/],
  ['no title', document().replace(/<title>.*?<\/title>/, ''), /title: expected exactly one, found 0/],
  ['an empty description', document({ description: '' }), /description: is empty/],
  ['two descriptions', document({ extraHead: '<meta name="description" content="Outra">' }), /description: expected exactly one, found 2/],
  ['a canonical to another page', document({ url: 'https://saefora.com/rutas/' }), /canonical: expected "https:\/\/saefora.com\/metodoloxia\/"/],
  ['no x-default alternate', document({ alternates: { gl: 'https://saefora.com/metodoloxia/', es: 'https://saefora.com/es/metodologia/' } }), /alternate x-default: expected exactly one, found 0/],
  ['a Spanish x-default', document({ alternates: { gl: 'https://saefora.com/metodoloxia/', es: 'https://saefora.com/es/metodologia/', 'x-default': 'https://saefora.com/es/metodologia/' } }), /alternate x-default: expected "https:\/\/saefora.com\/metodoloxia\/"/],
  ['no self-referencing alternate', document({ alternates: { es: 'https://saefora.com/es/metodologia/', 'x-default': 'https://saefora.com/metodoloxia/' } }), /alternate gl: expected exactly one, found 0/],
  ['an Open Graph title that differs from the title', document().replace('<meta property="og:title" content="Metodoloxía · Sae Fora">', '<meta property="og:title" content="Outro">'), /og:title: expected "Metodoloxía · Sae Fora"/],
  ['a missing Open Graph locale', document().replace('<meta property="og:locale" content="gl_ES">', ''), /og:locale: expected exactly one, found 0/],
  ['no German alternate', document({ alternates: { ...alternatesOf(paths), de: undefined } }).replace('<link rel="alternate" hreflang="de" href="undefined">', ''), /alternate de: expected exactly one, found 0/],
  ['a missing Open Graph locale alternate', document().replace('<meta property="og:locale:alternate" content="fr_FR">', ''), /og:locale:alternate: expected "es_ES,en_GB,fr_FR,de_DE"/],
  ['no share image', document().replace(shareImage, ''), /og:image: expected exactly one, found 0/],
  ['a second share image', document({ extraHead: '<meta property="og:image" content="https://saefora.com/x.png">' }), /og:image: expected exactly one, found 2/],
  ['a relative share image', document().replace('https://saefora.com/share-image.png', '/share-image.png'), /og:image: expected "https:\/\/saefora.com\/share-image.png"/],
  ['another share image width', document().replace('content="1200"', 'content="600"'), /og:image:width: expected "1200"/],
  ['another share image height', document().replace('content="630"', 'content="600"'), /og:image:height: expected "630"/],
  ['a share image without alternative text', document().replace('Isotipo de Sae Fora.', ''), /og:image:alt: is empty/],
  ['no large card', document().replace('summary_large_image', 'summary'), /twitter:card: expected "summary_large_image"/],
  ['two h1 headings', document({ body: '<h1>Metodoloxía</h1><h1>Outra</h1>' }), /h1: expected exactly one, found 2/],
  ['no h1 heading', document({ body: '<h2>Indicadores</h2>' }), /h1: expected exactly one, found 0/],
  ['a skipped heading level', document({ body: '<h1>Metodoloxía</h1><h3>Precipitación</h3>' }), /headings: h1 is followed by h3/],
  ['a heading before the h1', document({ body: '<h2>Antes</h2><h1>Metodoloxía</h1>' }), /the first heading is h2/],
  ['WebSite data outside the home page', document({ extraHead: website }), /structured data: expected none, found 1/],
]

for (const [name, html, message] of defects) {
  test(`reports ${name}`, () => {
    const problems = problemsOf(html)
    assert.ok(problems.some((problem) => message.test(problem)), `expected ${message} in ${JSON.stringify(problems)}`)
  })
}

test('reports a home page without WebSite data', () => {
  const problems = problemsOf(home({ extraHead: '' }), { locale: 'gl', paths: homePaths, website: true })
  assert.deepEqual(problems, ['structured data: expected one WebSite block, found 0'])
})

test('reports WebSite data in another language', () => {
  const problems = problemsOf(home({ extraHead: website.replace('"inLanguage":"gl"', '"inLanguage":"es"') }), { locale: 'gl', paths: homePaths, website: true })
  assert.deepEqual(problems, ['structured data: inLanguage should be "gl"'])
})

test('accepts a route page whose BreadcrumbList repeats its visible breadcrumbs', () => {
  assert.deepEqual(routeProblems(routePage()), [])
})

for (const [name, overrides, message] of [
  ['without breadcrumb data', { extraHead: '' }, 'structured data: expected one BreadcrumbList block, found 0'],
  ['with malformed breadcrumb data', { extraHead: '<script type="application/ld+json">{</script>' }, 'structured data: is not valid JSON'],
  ['with breadcrumb data that differs from the visible names', { extraHead: breadcrumbData(crumbs[0], ['Outra', crumbs[1][1]]) }, 'structured data: BreadcrumbList names ["Rutas","Outra"] differ from the visible ["Rutas","Muíños & río"]'],
  ['with breadcrumb data that ends on another page', { extraHead: breadcrumbData(crumbs[0], [crumbs[1][0], 'https://saefora.com/rutas/y/']) }, 'structured data: BreadcrumbList must end at https://saefora.com/rutas/x/'],
  ['with a single breadcrumb', { extraHead: breadcrumbData(crumbs[1]), body: '<span data-crumb>Muíños &amp; río</span><h1>Muíños</h1>' }, 'structured data: BreadcrumbList needs at least two items'],
]) {
  test(`reports a route page ${name}`, () => {
    assert.deepEqual(routeProblems(routePage(overrides)), [message])
  })
}

test('reports titles and descriptions shared by two pages', () => {
  const problems = duplicateProblems([
    { page: '/', title: 'Sae Fora', description: 'A' },
    { page: '/es/', title: 'Sae Fora', description: 'B' },
    { page: '/metodoloxia/', title: 'Metodoloxía · Sae Fora', description: 'A' },
  ])
  assert.deepEqual(problems, ['/es/ title: same as /', '/metodoloxia/ description: same as /'])
})

test('accepts a sitemap that lists exactly the expected pages', () => {
  const sitemap = '<urlset><url><loc>https://saefora.com/</loc></url><url><loc>https://saefora.com/es/</loc></url></urlset>'
  assert.deepEqual(sitemapProblems(sitemap, ['/', '/es/']), [])
})

test('reports missing, unexpected and repeated sitemap entries', () => {
  const sitemap = '<loc>https://saefora.com/</loc><loc>https://saefora.com/</loc><loc>https://saefora.com/rutas/abc/</loc>'
  assert.deepEqual(sitemapProblems(sitemap, ['/', '/es/']), [
    'sitemap: missing https://saefora.com/es/',
    'sitemap: unexpected https://saefora.com/rutas/abc/',
    'sitemap: lists a page twice',
  ])
})

test('accepts a robots.txt that allows crawling and names the sitemap', () => {
  assert.deepEqual(robotsProblems('User-agent: *\nAllow: /\n\nSitemap: https://saefora.com/sitemap.xml\n'), [])
})

test('reports a robots.txt that blocks the site or omits the sitemap', () => {
  assert.deepEqual(robotsProblems('User-agent: *\nDisallow: /\n'), [
    'robots.txt: disallows the whole site',
    'robots.txt: does not name the sitemap',
  ])
})

test('accepts an artifact whose pages are all checked, besides the app fallbacks', () => {
  const files = ['200.html', '404.html', 'index.html', 'es/index.html', 'metodoloxia/index.html']

  assert.deepEqual(uncheckedPageProblems(files, ['/', '/es/', '/metodoloxia/']), [])
})

test('reports an HTML page of the artifact that no SEO check covers', () => {
  const files = ['200.html', 'index.html', 'rutas/ruta-toxa/index.html', 'es/legacy.html']

  assert.deepEqual(uncheckedPageProblems(files, ['/']), [
    '/rutas/ruta-toxa/: page is not covered by the SEO check',
    '/es/legacy.html: page is not covered by the SEO check',
  ])
})
