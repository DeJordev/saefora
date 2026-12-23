// Turns the output of a route page `nuxt generate` into a release whose route
// data is reachable only through the static route guard:
//
//   public/                                  generic site, no route data
//                                            except catalogue and territory
//                                            listings and sitemap.xml URLs
//   artifacts/routes/[<lang>/]<id>/<token>/  index.html and _payload.json
//   artifacts/shell/[<lang>/]index.html      generic locale loading shells
//   errors/[<lang>/]{404,error}.html         route error documents
//
// Galician has no <lang> prefix.
//
// Nuxt writes each route page under the public site, so the pages are moved
// out and the whole public site and both shells are then scanned for every
// route's identity and text. Anything unexpected fails the release instead of
// being copied or left reachable. Two exceptions are admitted: the page and
// payload of each catalogue list every route's id and name, never its token,
// description, attribution or source; and robots.txt and sitemap.xml, with
// the route URLs, are written for the release origin only after the scan.
import { mkdir, readdir, readFile, rename, rm, writeFile } from 'node:fs/promises'
import { dirname, join, relative } from 'node:path'

import { messages } from '../app/i18n/messages.ts'
import { isRouteId } from '../app/routeexperience/route-publication.ts'
import { territoryMessages } from '../app/routeexperience/territory-messages.ts'
import { sourceMessages, sourceReferences } from '../app/trustandmethodology/source-messages.ts'

import { filesIn, outputError, PAGE_FILES as pageFiles } from './route-output.mjs'
import { assertTerritoryPages, territoryListings } from './route-territory-output.mjs'
import { duplicateProblems, pageReport } from './seo-rules.mjs'
import { DEFAULT_SITE_ORIGIN, robotsTxt, SECTION_PATHS, siteOrigin, sitemapXml } from './sitemap.mjs'

/** Route id prerendered without input to produce the generic loading shell. */
export const SHELL_ROUTE_ID = '00000000-0000-0000-0000-000000000000'

// Each locale's public catalogue directory, and the directory its artifacts
// and error documents live under in the release.
const localeSpaces = Object.entries(SECTION_PATHS.routes).map(([locale, catalogue]) => ({
  locale,
  catalogue,
  prefix: locale === 'gl' ? '' : `${locale}/`,
}))
// Shorter texts could match ordinary interface words; ids and tokens are
// always distinctive.
const MIN_TEXT_LENGTH = 6

// These strings exist independently of route input in shared assets and
// generic shells. Their presence cannot identify an editorial publication.
function interfaceStrings(value) {
  return typeof value === 'string' ? [value] : Object.values(value).flatMap(interfaceStrings)
}
const genericTexts = interfaceStrings([messages, sourceMessages, sourceReferences, territoryMessages])

async function moveRoutePage(source, target, expected) {
  const files = await filesIn(source)
  if (files.join() !== pageFiles.join()) {
    throw outputError(`${source} holds [${files.join(', ')}]`)
  }
  const payload = await readFile(join(source, '_payload.json'), 'utf8')
  const missing = expected.find((text) => !payload.includes(text))
  if (missing !== undefined) {
    throw outputError(`${source} payload does not carry ${missing}`)
  }
  await mkdir(target, { recursive: true })
  for (const file of pageFiles) {
    await rename(join(source, file), join(target, file))
  }
  await rm(source, { recursive: true })
}

async function moveShell(source, target) {
  const files = await filesIn(source)
  if (!files.includes('index.html')) {
    throw outputError(`missing loading shell ${source}`)
  }
  await mkdir(dirname(target), { recursive: true })
  await rename(join(source, 'index.html'), target)
  // The shell's own payload is generic and never served.
  await rm(source, { recursive: true })
}

async function assertNoRouteDirectories(publicDirectory) {
  for (const { catalogue } of localeSpaces) {
    const remaining = (await filesIn(join(publicDirectory, catalogue))).filter(isRouteId)
    if (remaining.length > 0) {
      throw outputError(`unlisted route pages ${remaining.join(', ')}`)
    }
  }
}

const entities = { '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'", '&#x27;': "'", '&amp;': '&' }

// Undoes the escaping generated HTML and payloads apply (JSON/devalue
// \uXXXX escapes and HTML entities), so a value matches however it was
// encoded. JSON-escaped quotes and backslashes are matched separately.
function decoded(content) {
  return content
    .replace(/\\u([0-9a-fA-F]{4})/g, (_, code) => String.fromCharCode(Number.parseInt(code, 16)))
    .replace(/&(?:lt|gt|quot|#39|#x27|amp);/g, (entity) => entities[entity])
}

function distinctiveTexts(texts) {
  return texts.filter((text) => typeof text === 'string' && text.length >= MIN_TEXT_LENGTH
    && !genericTexts.some((generic) => generic.includes(text)))
}

function needles(values) {
  return [...new Set(values)].flatMap((value) => [...new Set([value, JSON.stringify(value).slice(1, -1)])])
}

// `listing` are the needles no catalogue listing may contain; `everywhere`
// also covers the ids and names that only those listings may contain.
function sentinels(publications) {
  // A synced route has a source name and address and may have no description.
  const names = publications.flatMap(({ route }) => distinctiveTexts([route.name.gl, route.name.es, route.name.text, route.displayName]))
  const guarded = publications.flatMap(({ route, publicationToken }) => [publicationToken, ...distinctiveTexts([
    route.shortDescription?.gl, route.shortDescription?.es, route.rights.publicAttribution, route.source?.url,
  ])])
  return {
    everywhere: needles([...publications.map(({ route }) => route.id), ...names, ...guarded]),
    // A text that is part of a listed name cannot identify anything else.
    listing: needles(guarded.filter((text) => !names.some((name) => name.includes(text)))),
  }
}

async function assertNoRouteData(directory, needlesFor) {
  for (const entry of await readdir(directory, { recursive: true, withFileTypes: true })) {
    if (!entry.isFile()) {
      continue
    }
    const path = join(entry.parentPath, entry.name)
    const raw = await readFile(path, 'utf8')
    const content = `${raw}\n${decoded(raw)}`
    if (needlesFor(path).some((needle) => content.includes(needle))) {
      throw new Error(`route data outside its guarded artifact: ${relative(directory, path)}`)
    }
  }
}

// A route page may name its neighbours, but their tokens stay their own.
async function assertOwnTokens(artifacts, publications) {
  for (const { route, publicationToken } of publications) {
    const others = publications.map((other) => other.publicationToken).filter((token) => token !== publicationToken)
    for (const { prefix } of localeSpaces) {
      const directory = join(artifacts, 'routes', `${prefix}${route.id}`, publicationToken)
      for (const file of pageFiles) {
        const content = await readFile(join(directory, file), 'utf8')
        if (others.some((token) => content.includes(token))) {
          throw outputError(`${prefix}${route.id}/${file} holds another route’s token`)
        }
      }
    }
  }
}

// Every catalogue page must link every route it was generated with.
async function assertListedRoutes(publicDirectory, publications) {
  for (const { catalogue } of localeSpaces) {
    const files = await filesIn(join(publicDirectory, catalogue))
    const page = files.includes('index.html') ? await readFile(join(publicDirectory, catalogue, 'index.html'), 'utf8') : ''
    const missing = publications.find(({ route }) => !page.includes(`href="${catalogue}${route.id}/"`))
    if (missing !== undefined) {
      throw outputError(`${catalogue} does not link route ${missing.route.id}`)
    }
  }
}

function escapeHTML(text) {
  return text.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;')
}

function errorDocument(locale, catalogue, heading, { offersRetry }) {
  const text = messages[locale].detail
  // An empty href reloads the same URL: an HTTP failure before the page
  // loaded cannot be repaired by the page's own retry.
  const retryLink = offersRetry ? `<p><a href="">${escapeHTML(text.retry)}</a></p>` : ''
  return `<!doctype html>
<html lang="${locale}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${escapeHTML(heading)} · ${escapeHTML(messages[locale].brand)}</title>
</head>
<body>
<main>
<h1>${escapeHTML(heading)}</h1>
${retryLink}<p><a href="${catalogue}">${escapeHTML(text.catalogueLink)}</a></p>
</main>
</body>
</html>
`
}

// Static documents the importing site serves for route-space errors before
// any page loads: generic, localized, and free of route data.
async function writeErrorDocuments(directory) {
  for (const { locale, catalogue, prefix } of localeSpaces) {
    const text = messages[locale].detail
    await mkdir(join(directory, prefix), { recursive: true })
    await writeFile(join(directory, prefix, '404.html'), errorDocument(locale, catalogue, text.unavailable, { offersRetry: false }))
    await writeFile(join(directory, prefix, 'error.html'), errorDocument(locale, catalogue, text.error, { offersRetry: true }))
  }
}

async function writeCrawlFiles(publicDirectory, origin, publications) {
  await writeFile(join(publicDirectory, 'robots.txt'), robotsTxt(origin))
  await writeFile(join(publicDirectory, 'sitemap.xml'), sitemapXml(origin, publications.map(({ route }) => (
    { id: route.id, lastModified: route.source?.extractedOn, municipalities: route.municipalities }))))
}

// Search engines must be able to tell every route and territory page apart.
async function assertDistinctPages(publicDirectory, artifacts, publications, territories) {
  const pages = []
  for (const { route, publicationToken } of publications) {
    const paths = Object.fromEntries(localeSpaces.map(({ locale, catalogue }) => [locale, `${catalogue}${route.id}/`]))
    for (const { locale, prefix } of localeSpaces) {
      pages.push({ file: join(artifacts, 'routes', `${prefix}${route.id}`, publicationToken, 'index.html'), locale, paths })
    }
  }
  // Territory listings come in locale order, one group per page.
  for (let start = 0; start < territories.length; start += localeSpaces.length) {
    const group = territories.slice(start, start + localeSpaces.length)
    const paths = Object.fromEntries(localeSpaces.map(({ locale }, index) => [locale, group[index].path]))
    for (const { locale } of localeSpaces) {
      pages.push({ file: join(publicDirectory, paths[locale], 'index.html'), locale, paths })
    }
  }
  const reports = []
  for (const { file, locale, paths } of pages) {
    reports.push(pageReport(await readFile(file, 'utf8'), { locale, paths, breadcrumbs: true }))
  }
  const problems = duplicateProblems(reports)
  if (problems.length > 0) {
    throw outputError(problems.join('; '))
  }
}

/**
 * Moves a route page Nuxt output into `releaseDirectory` and validates that
 * no route identity or text from `publications` remains in the public site
 * or the loading shells, except the ids and names every catalogue page must
 * list, that exactly the territory pages of the publications exist and link
 * their routes, and that no two route or territory pages share a title or
 * description, then writes
 * robots.txt and a sitemap of `publications` for `siteOrigin`. The Nuxt output
 * is consumed.
 */
export async function arrangeRouteRelease({ nuxtOutput, releaseDirectory, publications, siteOrigin: configuredOrigin = DEFAULT_SITE_ORIGIN }) {
  const origin = siteOrigin(configuredOrigin)
  const publicDirectory = join(nuxtOutput, 'public')
  const artifacts = join(releaseDirectory, 'artifacts')
  const ordered = [...publications].sort((a, b) => a.route.id.localeCompare(b.route.id))
  for (const { catalogue, prefix } of localeSpaces) {
    for (const { route, publicationToken } of ordered) {
      await moveRoutePage(
        join(publicDirectory, catalogue, route.id),
        join(artifacts, 'routes', `${prefix}${route.id}`, publicationToken),
        [route.id, publicationToken],
      )
    }
    await moveShell(join(publicDirectory, catalogue, SHELL_ROUTE_ID), join(artifacts, 'shell', prefix, 'index.html'))
  }
  await assertNoRouteDirectories(publicDirectory)
  await assertOwnTokens(artifacts, ordered)
  const territories = territoryListings(ordered, localeSpaces)
  await assertTerritoryPages(publicDirectory, territories)
  await assertDistinctPages(publicDirectory, artifacts, ordered, territories)
  const { everywhere, listing } = sentinels(ordered)
  const listingPaths = [...localeSpaces.map(({ catalogue }) => catalogue), ...territories.map(({ path }) => path)]
  const listingFiles = new Set(listingPaths.flatMap((path) => pageFiles.map((file) => join(publicDirectory, path, file))))
  await assertNoRouteData(publicDirectory, (path) => (listingFiles.has(path) ? listing : everywhere))
  await assertNoRouteData(join(artifacts, 'shell'), () => everywhere)
  await assertListedRoutes(publicDirectory, ordered)
  await writeCrawlFiles(publicDirectory, origin, ordered)
  await rename(publicDirectory, join(releaseDirectory, 'public'))
  await writeErrorDocuments(join(releaseDirectory, 'errors'))
}
