// Crawl files of a release: robots.txt and sitemap.xml for one public origin.
// The generic artifact commits the default output under public/; a route
// page release regenerates both with its configured origin and its
// published routes. Only route ids enter the sitemap, never tokens or
// query strings.
import { isRouteId } from '../app/routeexperience/route-publication.ts'
import { territoryPages, territoryPath, territoryTree } from '../app/routeexperience/territory.ts'

/** Public origin used when SAEFORA_SITE_ORIGIN is not set. */
export const DEFAULT_SITE_ORIGIN = 'https://saefora.com'

const CALENDAR_DAY = /^\d{4}-\d{2}-\d{2}$/

/** The public section pages, in sitemap order, with their path in each locale. */
export const SECTION_PATHS = {
  home: {
    gl: '/',
    es: '/es/',
    en: '/en/',
    fr: '/fr/',
    de: '/de/',
  },
  routes: {
    gl: '/rutas/',
    es: '/es/rutas/',
    en: '/en/routes/',
    fr: '/fr/itineraires/',
    de: '/de/routen/',
  },
  locations: {
    gl: '/localizacions/',
    es: '/es/localizaciones/',
    en: '/en/locations/',
    fr: '/fr/lieux/',
    de: '/de/orte/',
  },
  observations: {
    gl: '/observacions/',
    es: '/es/observaciones/',
    en: '/en/observations/',
    fr: '/fr/observations/',
    de: '/de/beobachtungen/',
  },
  methodology: {
    gl: '/metodoloxia/',
    es: '/es/metodologia/',
    en: '/en/methodology/',
    fr: '/fr/methodologie/',
    de: '/de/methodik/',
  },
  sources: {
    gl: '/fontes-e-licenzas/',
    es: '/es/fuentes-y-licencias/',
    en: '/en/sources-and-licenses/',
    fr: '/fr/sources-et-licences/',
    de: '/de/quellen-und-lizenzen/',
  },
  privacy: {
    gl: '/privacidade-e-condicions/',
    es: '/es/privacidad-y-condiciones/',
    en: '/en/privacy-and-terms/',
    fr: '/fr/confidentialite-et-conditions/',
    de: '/de/datenschutz-und-bedingungen/',
  },
  status: {
    gl: '/estado-do-servizo/',
    es: '/es/estado-del-servicio/',
    en: '/en/service-status/',
    fr: '/fr/etat-du-service/',
    de: '/de/dienststatus/',
  },
}

/**
 * Returns the configured public origin, or the default when `value` is
 * empty. Throws unless `value` is a bare lowercase HTTP(S) origin: no path,
 * trailing slash, credentials, query or fragment.
 */
export function siteOrigin(value) {
  if (value === undefined || value === '') {
    return DEFAULT_SITE_ORIGIN
  }
  let parsed
  try {
    parsed = new URL(value)
  } catch {
    parsed = undefined
  }
  if (parsed === undefined || !['http:', 'https:'].includes(parsed.protocol) || parsed.origin !== value) {
    throw new Error(`SAEFORA_SITE_ORIGIN must be an http(s) origin without path or trailing slash: ${value}`)
  }
  return value
}

/** Returns the robots.txt that allows crawling and names the origin's sitemap. */
export function robotsTxt(origin) {
  return `User-agent: *\nAllow: /\n\nSitemap: ${origin}/sitemap.xml\n`
}

const latestDay = (routes) => routes.map(({ lastModified }) => lastModified).filter((day) => day !== undefined).sort().at(-1)

// Each territory page is as recent as the latest of its routes.
function territoryEntries(origin, routes) {
  const tree = territoryTree(routes)
  return territoryPages(tree).map((segments) => {
    const [province, concello] = segments
    const shown = tree.find(({ slug }) => slug === province)
    const within = concello === undefined ? shown?.routes : shown.concellos.find(({ slug }) => slug === concello).routes
    const paths = Object.fromEntries(Object.keys(SECTION_PATHS.routes)
      .map((locale) => [locale, territoryPath(locale, segments)]))
    return urlEntries(origin, paths, latestDay(within ?? tree.flatMap((place) => place.routes)))
  })
}

function urlEntries(origin, paths, lastModified) {
  const date = lastModified === undefined ? '' : `    <lastmod>${lastModified}</lastmod>\n`
  const alternates = [...Object.entries(paths), ['x-default', paths.gl]]
    .map(([language, path]) => `    <xhtml:link rel="alternate" hreflang="${language}" href="${origin}${path}"/>\n`)
    .join('')
  return Object.values(paths).map((path) => `  <url>\n    <loc>${origin}${path}</loc>\n${date}${alternates}  </url>\n`).join('')
}

/**
 * Returns the sitemap of every section page, the territory pages of the routes'
 * `municipalities` and, ordered by id, every route in `routes`, each in every locale with one alternate per locale and
 * x-default. A route's optional `lastModified` calendar day dates its pages,
 * and the latest one the catalogues; no other page has a reliable date. The
 * output depends only on its arguments.
 */
export function sitemapXml(origin, routes = []) {
  const invalid = routes.find(({ id }) => !isRouteId(id))
  if (invalid !== undefined) {
    throw new Error(`sitemap entry is not a route id: ${invalid.id}`)
  }
  const invalidDate = routes.find(({ lastModified }) => lastModified !== undefined && !CALENDAR_DAY.test(lastModified))
  if (invalidDate !== undefined) {
    throw new Error(`sitemap entry lastModified is not a calendar day: ${invalidDate.lastModified}`)
  }
  const latest = latestDay(routes)
  const sections = Object.values(SECTION_PATHS)
    .map((paths) => urlEntries(origin, paths, paths === SECTION_PATHS.routes ? latest : undefined))
  const ordered = [...routes].sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0))
  const details = ordered.map(({ id, lastModified }) => urlEntries(
    origin,
    Object.fromEntries(Object.entries(SECTION_PATHS.routes).map(([locale, catalogue]) => [locale, `${catalogue}${id}/`])),
    lastModified,
  ))
  const entries = [...sections, ...territoryEntries(origin, ordered), ...details].join('')
  return '<?xml version="1.0" encoding="UTF-8"?>\n'
    + '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n'
    + `${entries}</urlset>\n`
}
