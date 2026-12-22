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
import { siteHead } from '../sitechrome/site-head'
import { displayRouteName } from './route-facts'
import { isRouteId, routePublication, type RoutePublication } from './route-publication'
import { byLocale } from '../i18n/locales'
import { detailPath } from './navigation-query'

/** Document head of a detail page, following the site head conventions. */
export type DetailHead = ReturnType<typeof siteHead>

/** Reads the guarded generation input of one route id, or undefined when it has none. */
export type GenerationInputReader = (routeId: string) => Promise<string | undefined>

/** Returns the route id path parameter, or an empty (unavailable) id when it is not one segment. */
export function routeIdParam(param: unknown): string {
  return typeof param === 'string' ? param : ''
}

/**
 * Head for the shown publication, or for the generic shell when there is
 * none: the shell keeps only its language and generic title.
 */
export function detailHead(locale: Locale, publication: RoutePublication | undefined): DetailHead {
  const text = messages[locale].detail
  if (publication === undefined) {
    return { title: `${text.title} · ${messages[locale].brand}`, htmlAttrs: { lang: locale }, link: [], meta: [], script: [] }
  }
  const { id } = publication.route
  const shownName = displayRouteName(publication.route, locale).text
  // The page type keeps the locales' titles distinct when a route has
  // only a Galician name.
  return siteHead({
    locale,
    title: `${shownName} · ${text.title}`,
    description: text.description.replace('{name}', () => shownName),
    paths: byLocale((target) => detailPath(target, id)),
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
