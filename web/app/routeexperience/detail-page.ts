/**
 * Page-level identity of a route detail: the route id taken from the browser
 * URL, the document head for one locale, and the guarded static publication
 * read during route page generation.
 *
 * Identity metadata appears only for a validated publication. A generic
 * loading shell is shared by every route, so it carries no canonical or
 * alternate link of any one route.
 */
import type { Locale } from '../i18n/messages'
import { messages } from '../i18n/messages'
import { siteChromeMessages } from '../sitechrome/messages'
import { siteHead, type Breadcrumb } from '../sitechrome/site-head'
import { displayRouteName, routeFactFormat, stageText, type DisplayText } from './route-facts'
import { isRouteId, routePublication, type RoutePublication } from './route-publication'
import { byLocale } from '../i18n/locales'
import type { DetailTerritory } from './detail-territory'
import { territoryPath } from './territory'
import { cataloguePath, detailPath } from './navigation-query'

/** Document head of a detail page, following the site head conventions. */
export type DetailHead = ReturnType<typeof siteHead>

/** Reads the guarded generation input of one route id, or undefined when it has none. */
export type GenerationInputReader = (routeId: string) => Promise<string | undefined>

/** Returns the route id path parameter, or an empty (unavailable) id when it is not one segment. */
export function routeIdParam(param: unknown): string {
  return typeof param === 'string' ? param : ''
}

/**
 * Breadcrumbs of a detail page: the catalogue and, once a publication is
 * shown, the province of its main concello, if assigned, and the route. The
 * page shows them and its structured data repeats them. The province links
 * its page only when the generation that placed the route made one.
 */
export function detailBreadcrumbs(
  locale: Locale,
  publication: RoutePublication | undefined,
  territory?: DetailTerritory,
): (Breadcrumb & Pick<DisplayText, 'lang'>)[] {
  const catalogue = { name: siteChromeMessages[locale].sections.routes, path: cataloguePath(locale) }
  if (publication === undefined) {
    return [catalogue]
  }
  const { text, lang } = displayRouteName(publication.route, locale)
  const province = publication.route.municipalities?.[0]?.province
  return [
    catalogue,
    ...(province
      ? [{
          name: province,
          lang: 'gl' as const,
          ...(territory?.province.name === province && { path: territoryPath(locale, territory.province.segments) }),
        }]
      : []),
    { name: text, lang, path: detailPath(locale, publication.route.id) },
  ]
}

/**
 * Head for the shown publication, or for the generic shell when there is
 * none: the shell keeps only its language and generic title.
 */
export function detailHead(locale: Locale, publication: RoutePublication | undefined, territory?: DetailTerritory): DetailHead {
  const text = messages[locale].detail
  if (publication === undefined) {
    return { title: `${text.title} · ${messages[locale].brand}`, htmlAttrs: { lang: locale }, link: [], meta: [], script: [] }
  }
  const { route } = publication
  const format = routeFactFormat(locale)
  const facts: Record<string, string> = {
    name: displayRouteName(route, locale).text,
    kind: stageText(route, locale) ?? text.title,
    distance: format.distance(route.distanceMeters),
    ascent: format.ascent(route.ascentMeters),
    duration: format.duration(route.intendedDurationMinutes),
  }
  const main = route.municipalities?.[0]
  const description = text.description.replace(/\{(\w+)\}/g, (placeholder, fact) => facts[fact] ?? placeholder)
  // The kind keeps the locales' titles distinct when a route has only a
  // Galician name, and the distance those of routes that share a name.
  return siteHead({
    locale,
    title: [facts.name, facts.kind, main?.name, facts.distance].filter(Boolean).join(' · '),
    description: main
      ? `${description} ${text.mainMunicipality.replace(/\{(municipality|province)\}/g, (_, key) => (key === 'municipality' ? main.name : main.province))}`
      : description,
    paths: byLocale((target) => detailPath(target, route.id)),
    breadcrumbs: detailBreadcrumbs(locale, publication, territory),
  })
}

// The generation input is a directory of public publications named <id>.json,
// given by SAEFORA_ROUTE_DETAIL_INPUT. It exists only while route pages are
// generated; browsers and the generic build read nothing.
async function readGenerationInput(routeId: string): Promise<string | undefined> {
  if (import.meta.server) {
    const directory = process.env.SAEFORA_ROUTE_DETAIL_INPUT
    if (!directory) {
      return undefined
    }
    const { readFile } = await import('node:fs/promises')
    const { join } = await import('node:path')
    try {
      return await readFile(join(directory, `${routeId}.json`), 'utf8')
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code === 'ENOENT') {
        return undefined
      }
      throw error
    }
  }
  return undefined
}

/** Parses the generation input of one route; anything but its valid publication fails generation. */
export function parseGenerationInput(routeId: string, content: string): RoutePublication {
  let body: unknown
  try {
    body = JSON.parse(content)
  } catch {
    body = undefined
  }
  const publication = routePublication(body, routeId)
  if (publication === undefined) {
    throw new Error(`invalid route detail generation input for ${routeId}`)
  }
  return publication
}

/**
 * Returns the static publication of a route for generation, or null when the
 * page must be the generic loading shell. Input that exists but is not the
 * requested route's valid publication fails generation instead of silently
 * producing a shell.
 */
export async function readStaticPublication(
  routeId: string,
  read: GenerationInputReader = readGenerationInput,
): Promise<RoutePublication | null> {
  if (!isRouteId(routeId)) {
    return null
  }
  const content = await read(routeId)
  return content === undefined ? null : parseGenerationInput(routeId, content)
}
