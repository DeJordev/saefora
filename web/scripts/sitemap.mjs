// Crawl files of a release: robots.txt and sitemap.xml for one public origin.
// The generic artifact commits the default output under public/; a route
// page release regenerates both with its configured origin and its
// published routes. Only route ids enter the sitemap, never tokens or
// query strings.
import { isRouteId } from '../app/routeexperience/route-publication.ts'

/** Public origin used when SAEFORA_SITE_ORIGIN is not set. */
export const DEFAULT_SITE_ORIGIN = 'https://saefora.com'

/** The public section pages, in sitemap order, with their path in each locale. */
export const SECTION_PATHS = {
  home: { gl: '/', es: '/es/' },
  routes: { gl: '/rutas/', es: '/es/rutas/' },
  locations: { gl: '/localizacions/', es: '/es/localizaciones/' },
  observations: { gl: '/observacions/', es: '/es/observaciones/' },
  methodology: { gl: '/metodoloxia/', es: '/es/metodologia/' },
  sources: { gl: '/fontes-e-licenzas/', es: '/es/fuentes-y-licencias/' },
  privacy: { gl: '/privacidade-e-condicions/', es: '/es/privacidad-y-condiciones/' },
  status: { gl: '/estado-do-servizo/', es: '/es/estado-del-servicio/' },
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

function urlEntries(origin, paths) {
  const alternates = [['gl', paths.gl], ['es', paths.es], ['x-default', paths.gl]]
    .map(([language, path]) => `    <xhtml:link rel="alternate" hreflang="${language}" href="${origin}${path}"/>\n`)
    .join('')
  return [paths.gl, paths.es].map((path) => `  <url>\n    <loc>${origin}${path}</loc>\n${alternates}  </url>\n`).join('')
}

/**
 * Returns the sitemap of every section page and, ordered by id, every route
 * in `routeIds`, each in Galician and Spanish with gl, es and x-default
 * alternates. The output depends only on its arguments.
 */
export function sitemapXml(origin, routeIds = []) {
  const invalid = routeIds.find((id) => !isRouteId(id))
  if (invalid !== undefined) {
    throw new Error(`sitemap entry is not a route id: ${invalid}`)
  }
  const routes = [...routeIds].sort().map((id) => ({ gl: `/rutas/${id}/`, es: `/es/rutas/${id}/` }))
  const entries = [...Object.values(SECTION_PATHS), ...routes].map((paths) => urlEntries(origin, paths)).join('')
  return '<?xml version="1.0" encoding="UTF-8"?>\n'
    + '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n'
    + `${entries}</urlset>\n`
}
