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
import { displayText } from './route-facts'
import { isRouteId, routePublication, type RoutePublication } from './route-publication'

const SITE = 'https://saefora.com'
const detailBase: Record<Locale, string> = { gl: '/rutas/', es: '/es/rutas/' }
const otherLocale: Record<Locale, Locale> = { gl: 'es', es: 'gl' }

/** Document head of a detail page. */
export type DetailHead = {
  title: string
  htmlAttrs: { lang: Locale }
  link: Array<{ rel: 'canonical'; href: string } | { rel: 'alternate'; hreflang: Locale; href: string }>
}

/** Reads the guarded generation input of one route id, or undefined when it has none. */
export type GenerationInputReader = (routeId: string) => Promise<string | undefined>

/** Returns the route id path parameter, or an empty (unavailable) id when it is not one segment. */
export function routeIdParam(param: unknown): string {
  return typeof param === 'string' ? param : ''
}

function canonical(locale: Locale, routeId: string): string {
  return `${SITE}${detailBase[locale]}${routeId}/`
}

/** Head for the shown publication, or for the generic shell when there is none. */
export function detailHead(locale: Locale, publication: RoutePublication | undefined): DetailHead {
  const brand = messages[locale].brand
  if (publication === undefined) {
    return { title: `${messages[locale].detail.title} · ${brand}`, htmlAttrs: { lang: locale }, link: [] }
  }
  const { id, name } = publication.route
  const other = otherLocale[locale]
  return {
    title: `${displayText(name, locale).text} · ${brand}`,
    htmlAttrs: { lang: locale },
    link: [
      { rel: 'canonical', href: canonical(locale, id) },
      { rel: 'alternate', hreflang: other, href: canonical(other, id) },
    ],
  }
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
  if (content === undefined) {
    return null
  }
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
