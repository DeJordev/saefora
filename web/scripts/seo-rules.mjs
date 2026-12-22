// Head and heading conventions of a prerendered page, checked on its static
// HTML. Each rule returns the problems it finds rather than throwing, so one
// run reports every page that drifted.

const origin = 'https://saefora.com'
const openGraphLocales = { gl: 'gl_ES', es: 'es_ES', en: 'en_GB', fr: 'fr_FR', de: 'de_DE' }

function decode(value) {
  return value
    .replaceAll('&quot;', '"')
    .replaceAll('&#39;', '\'')
    .replaceAll('&lt;', '<')
    .replaceAll('&gt;', '>')
    .replaceAll('&amp;', '&')
}

function headOf(document) {
  return document.match(/<head>([\s\S]*?)<\/head>/)?.[1] ?? ''
}

function attributeValues(head, pattern) {
  return [...head.matchAll(pattern)].map((match) => decode(match[1]))
}

function metaContents(head, key, name) {
  return attributeValues(head, new RegExp(`<meta ${key}="${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}" content="([^"]*)"`, 'g'))
}

function exactlyOne(values, label, problems) {
  if (values.length !== 1) {
    problems.push(`${label}: expected exactly one, found ${values.length}`)
    return undefined
  }
  if (values[0].trim() === '') {
    problems.push(`${label}: is empty`)
  }
  return values[0]
}

function expectValue(actual, expected, label, problems) {
  if (actual !== undefined && actual !== expected) {
    problems.push(`${label}: expected ${JSON.stringify(expected)}, found ${JSON.stringify(actual)}`)
  }
}

// Every other locale is declared once, in the locales' own order.
function alternateLocaleProblems(head, locale) {
  const expected = Object.entries(openGraphLocales).filter(([language]) => language !== locale).map(([, value]) => value)
  const found = metaContents(head, 'property', 'og:locale:alternate')
  return found.join() === expected.join()
    ? []
    : [`og:locale:alternate: expected ${JSON.stringify(expected.join())}, found ${JSON.stringify(found.join())}`]
}

// Heading levels must start at a single h1 and never skip a level downwards.
function headingProblems(document) {
  const body = document.slice(document.indexOf('<body'))
  const levels = [...body.matchAll(/<h([1-6])\b/g)].map((match) => Number(match[1]))
  const problems = []
  const h1Count = levels.filter((level) => level === 1).length
  if (h1Count !== 1) {
    problems.push(`h1: expected exactly one, found ${h1Count}`)
  }
  if (levels[0] !== undefined && levels[0] !== 1) {
    problems.push(`headings: the first heading is h${levels[0]}, not h1`)
  }
  levels.forEach((level, index) => {
    if (index > 0 && level > levels[index - 1] + 1) {
      problems.push(`headings: h${levels[index - 1]} is followed by h${level}`)
    }
  })
  return problems
}

function websiteProblems(data, page) {
  const expected = { '@type': 'WebSite', 'url': `${origin}${page.paths[page.locale]}`, 'inLanguage': page.locale }
  return Object.entries(expected)
    .filter(([key, value]) => data[key] !== value)
    .map(([key, value]) => `structured data: ${key} should be ${JSON.stringify(value)}`)
}

// The list must repeat the breadcrumbs the page shows and end at the page.
function breadcrumbProblems(data, page, document) {
  const items = data['@type'] === 'BreadcrumbList' && Array.isArray(data.itemListElement) ? data.itemListElement : []
  if (items.length < 2) {
    return ['structured data: BreadcrumbList needs at least two items']
  }
  const problems = []
  const names = JSON.stringify(items.map(({ name }) => name))
  const visible = JSON.stringify([...document.matchAll(/<(?:a|span)\b[^>]*\bdata-crumb\b[^>]*>([^<]*)</g)].map((match) => decode(match[1])))
  if (names !== visible) {
    problems.push(`structured data: BreadcrumbList names ${names} differ from the visible ${visible}`)
  }
  if (items.some(({ position }, index) => position !== index + 1)) {
    problems.push('structured data: BreadcrumbList positions are not consecutive')
  }
  const url = `${origin}${page.paths[page.locale]}`
  if (items.at(-1).item !== url) {
    problems.push(`structured data: BreadcrumbList must end at ${url}`)
  }
  return problems
}

function structuredDataProblems(document, page) {
  const blocks = [...headOf(document).matchAll(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/g)].map((match) => match[1])
  if (!page.website && !page.breadcrumbs) {
    return blocks.length === 0 ? [] : [`structured data: expected none, found ${blocks.length}`]
  }
  if (blocks.length !== 1) {
    return [`structured data: expected one ${page.website ? 'WebSite' : 'BreadcrumbList'} block, found ${blocks.length}`]
  }
  let data
  try {
    data = JSON.parse(blocks[0])
  } catch {
    return ['structured data: is not valid JSON']
  }
  return page.website ? websiteProblems(data, page) : breadcrumbProblems(data, page, document)
}

/**
 * Reports one page's title, description and convention problems. `page`
 * names its locale, its path in each locale and whether it is the home page
 * carrying WebSite data (`website`) or a route page carrying breadcrumb data
 * (`breadcrumbs`).
 */
export function pageReport(document, page) {
  const problems = []
  const head = headOf(document)
  const url = `${origin}${page.paths[page.locale]}`

  if (!new RegExp(`<html\\b[^>]*\\blang="${page.locale}"`).test(document)) {
    problems.push(`lang: expected "${page.locale}"`)
  }
  const title = exactlyOne(attributeValues(head, /<title>([^<]*)<\/title>/g), 'title', problems)
  const description = exactlyOne(metaContents(head, 'name', 'description'), 'description', problems)
  expectValue(exactlyOne(attributeValues(head, /<link rel="canonical" href="([^"]*)"/g), 'canonical', problems), url, 'canonical', problems)
  const alternates = Object.keys(openGraphLocales).map((language) => [language, page.paths[language]])
  for (const [language, path] of [...alternates, ['x-default', page.paths.gl]]) {
    const values = attributeValues(head, new RegExp(`<link rel="alternate" hreflang="${language}" href="([^"]*)"`, 'g'))
    expectValue(exactlyOne(values, `alternate ${language}`, problems), `${origin}${path}`, `alternate ${language}`, problems)
  }

  const openGraph = {
    'og:type': 'website',
    'og:site_name': 'Sae Fora',
    'og:title': title,
    'og:description': description,
    'og:url': url,
    'og:locale': openGraphLocales[page.locale],
    'og:image': `${origin}/share-image.png`,
    'og:image:width': '1200',
    'og:image:height': '630',
  }
  for (const [property, expected] of Object.entries(openGraph)) {
    expectValue(exactlyOne(metaContents(head, 'property', property), property, problems), expected, property, problems)
  }
  problems.push(...alternateLocaleProblems(head, page.locale))
  exactlyOne(metaContents(head, 'property', 'og:image:alt'), 'og:image:alt', problems)
  expectValue(exactlyOne(metaContents(head, 'name', 'twitter:card'), 'twitter:card', problems), 'summary_large_image', 'twitter:card', problems)

  return {
    page: page.paths[page.locale],
    title,
    description,
    problems: [...problems, ...headingProblems(document), ...structuredDataProblems(document, page)],
  }
}

/** Returns a problem for each title or description that two page reports share. */
export function duplicateProblems(reports) {
  const problems = []
  for (const key of ['title', 'description']) {
    const seen = new Map()
    for (const { page, [key]: value } of reports) {
      if (value === undefined) continue
      if (seen.has(value)) {
        problems.push(`${page} ${key}: same as ${seen.get(value)}`)
      }
      seen.set(value, page)
    }
  }
  return problems
}

/** Returns the problems of a sitemap that must list exactly `paths`. */
export function sitemapProblems(sitemap, paths) {
  const listed = [...sitemap.matchAll(/<loc>([^<]*)<\/loc>/g)].map((match) => match[1])
  const expected = paths.map((path) => `${origin}${path}`)
  const missing = expected.filter((url) => !listed.includes(url))
  const extra = listed.filter((url) => !expected.includes(url))
  return [
    ...missing.map((url) => `sitemap: missing ${url}`),
    ...extra.map((url) => `sitemap: unexpected ${url}`),
    ...(new Set(listed).size === listed.length ? [] : ['sitemap: lists a page twice']),
  ]
}

/** Returns the problems of a robots.txt that must allow crawling and name the sitemap. */
export function robotsProblems(robots) {
  const problems = []
  if (!/^User-agent: \*$/m.test(robots)) problems.push('robots.txt: no rule for every user agent')
  if (/^Disallow: \/\s*$/m.test(robots)) problems.push('robots.txt: disallows the whole site')
  if (!robots.includes(`Sitemap: ${origin}/sitemap.xml`)) problems.push('robots.txt: does not name the sitemap')
  return problems
}

// Nuxt's client-side fallbacks for paths without a prerendered page. They carry
// no page content of their own, so the page conventions do not apply to them.
const appFallbacks = new Set(['200.html', '404.html'])

/**
 * Returns one problem per HTML file of the artifact, given relative to its
 * root, that is neither an app fallback nor the page of a checked path. It
 * keeps a newly prerendered page from leaving the SEO check unnoticed.
 */
export function uncheckedPageProblems(htmlFiles, checkedPaths) {
  const checked = new Set(checkedPaths)
  return htmlFiles
    .filter((file) => !appFallbacks.has(file))
    .map((file) => `/${file}`.replace(/(^|\/)index\.html$/, '$1'))
    .filter((path) => !checked.has(path))
    .map((path) => `${path}: page is not covered by the SEO check`)
}
