/**
 * Provinces and concellos of the published routes, and the addresses of their
 * pages. Route page generation, the pages, the sitemap and the output guards
 * share it, so it has no runtime imports: Node scripts load it directly.
 */
import type { RouteMunicipality } from '../../generated/types.gen'
import type { Locale } from '../i18n/locales'

/** The territory index of each locale; province and concello pages hang from it. */
export const TERRITORY_PATHS: Record<Locale, string> = {
  gl: '/sendeirismo/',
  es: '/es/senderismo/',
  en: '/en/hiking/',
  fr: '/fr/randonnee/',
  de: '/de/wandern/',
}

/** A concello with fewer routes has too little of its own to deserve a page. */
const CONCELLO_PAGE_MINIMUM = 3

/** What a route needs to be placed; unassigned routes belong nowhere. */
export type TerritoryRoute = { id: string, municipalities?: readonly RouteMunicipality[] }

export type Concello<R> = { slug: string, name: string, routes: R[] }

/** A province with every route in it and only the concellos that have a page. */
export type Province<R> = Concello<R> & { concellos: Concello<R>[] }

/** The path segment of an official toponym. */
export function territorySlug(name: string): string {
  return name.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')
}

const bySlug = (a: { slug: string }, b: { slug: string }) => (a.slug < b.slug ? -1 : a.slug > b.slug ? 1 : 0)

// Two toponyms sharing an address would silently merge or hide a page.
function assertDistinct(places: readonly { slug: string, name: string }[]) {
  const clash = places.find((place, index) => places.findIndex(({ slug }) => slug === place.slug) !== index)
  if (clash !== undefined) {
    throw new Error(`two toponyms share the address ${clash.slug}: ${clash.name}`)
  }
}

function concellosOf<R extends TerritoryRoute>(province: string, routes: readonly R[]): Concello<R>[] {
  const concellos = new Map<string, Concello<R>>()
  for (const route of routes) {
    for (const { code, name } of (route.municipalities ?? []).filter((place) => place.province === province)) {
      const concello = concellos.get(code) ?? { slug: territorySlug(name), name, routes: [] }
      concello.routes.push(route)
      concellos.set(code, concello)
    }
  }
  const paged = [...concellos.values()].filter((concello) => concello.routes.length >= CONCELLO_PAGE_MINIMUM).sort(bySlug)
  assertDistinct(paged)
  return paged
}

/** Groups routes by province and concello, ordered by slug; routes keep their order. */
export function territoryTree<R extends TerritoryRoute>(routes: readonly R[]): Province<R>[] {
  const names = new Set(routes.flatMap((route) => (route.municipalities ?? []).map(({ province }) => province)))
  const provinces = [...names].map((name) => {
    const within = routes.filter((route) => route.municipalities?.some(({ province }) => province === name))
    return { slug: territorySlug(name), name, routes: within, concellos: concellosOf(name, within) }
  }).sort(bySlug)
  assertDistinct(provinces)
  return provinces
}

/** The segments of every territory page: the index, then each province and its concellos. */
export function territoryPages(tree: readonly Province<unknown>[]): string[][] {
  if (tree.length === 0) {
    return []
  }
  return [[], ...tree.flatMap(({ slug, concellos }) => [[slug], ...concellos.map((concello) => [slug, concello.slug])])]
}

export function territoryPath(locale: Locale, segments: readonly string[]): string {
  return `${TERRITORY_PATHS[locale]}${segments.map((segment) => `${segment}/`).join('')}`
}

/** A linked territory below the shown one. */
export type TerritoryLink = { name: string, segments: string[], count: number }

/** What one territory page shows: the index has neither province nor concello. */
export type TerritoryView<R> = {
  segments: string[]
  province?: string
  concello?: string
  /** Provinces on the index, concello pages on a province. */
  places: TerritoryLink[]
  /** The listed routes; the index links provinces instead. */
  routes: R[]
  count: number
  /** Shortest and longest, in metres and in minutes. */
  distance: [number, number]
  duration: [number, number]
}

type MeasuredRoute = TerritoryRoute & { distanceMeters: number, intendedDurationMinutes: number }

const range = (values: number[]): [number, number] => [Math.min(...values), Math.max(...values)]

function measured<R extends MeasuredRoute>(routes: readonly R[]) {
  return {
    count: routes.length,
    distance: range(routes.map((route) => route.distanceMeters)),
    duration: range(routes.map((route) => route.intendedDurationMinutes)),
  }
}

/** The page at `segments`, or undefined when the tree has none there. */
export function territoryView<R extends MeasuredRoute>(tree: readonly Province<R>[], segments: readonly string[]): TerritoryView<R> | undefined {
  if (!territoryPages(tree).some((page) => page.join('/') === segments.join('/'))) {
    return undefined
  }
  const province = tree.find(({ slug }) => slug === segments[0])
  const concello = province?.concellos.find(({ slug }) => slug === segments[1])
  const shown = concello ?? province
  const below = concello ? [] : (province?.concellos ?? tree)
  const routes = shown?.routes ?? [...new Map(tree.flatMap((place) => place.routes).map((route) => [route.id, route])).values()]
  return {
    segments: [...segments],
    ...(province && { province: province.name }),
    ...(concello && { concello: concello.name }),
    places: below.map(({ slug, name, routes: within }) => ({ name, segments: [...segments, slug], count: within.length })),
    routes: shown ? routes : [],
    ...measured(routes),
  }
}
