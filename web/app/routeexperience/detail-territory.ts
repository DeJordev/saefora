/**
 * Where a generated route detail leads: the territory pages of the route and
 * the nearest routes around it. Read during route page generation only, so
 * every linked page belongs to the same release. Of other routes it keeps
 * only what a listing may disclose.
 */
import type { RouteDetail } from '../../generated/types.gen'
import type { NamedRoute } from './route-facts'
import { readPublications, type GenerationInputsReader } from './static-listing'
import { territorySlug, territoryTree } from './territory'

/** At most this many neighbours are offered. */
const NEARBY_LIMIT = 5

export type TerritoryPlace = { name: string, segments: string[] }

export type NearbyRoute = NamedRoute & Pick<RouteDetail, 'id' | 'distanceMeters'>

export type DetailTerritory = {
  /** The province of the main concello. */
  province: TerritoryPlace
  /** The route's concellos that have a page. */
  concellos: TerritoryPlace[]
  nearby: NearbyRoute[]
}

// The middle of the track's bounding box, as longitude and latitude.
function centre({ track }: RouteDetail): [number, number] {
  const [firstLon, firstLat] = track.coordinates[0]!
  let minLon = firstLon!
  let maxLon = firstLon!
  let minLat = firstLat!
  let maxLat = firstLat!
  for (const [lon, lat] of track.coordinates) {
    if (lon! < minLon) minLon = lon!
    if (lon! > maxLon) maxLon = lon!
    if (lat! < minLat) minLat = lat!
    if (lat! > maxLat) maxLat = lat!
  }
  return [(minLon + maxLon) / 2, (minLat + maxLat) / 2]
}

// Squared equirectangular distance: enough to order routes within a province.
function separation([longitude, latitude]: [number, number], [otherLongitude, otherLatitude]: [number, number]): number {
  const east = (otherLongitude - longitude) * Math.cos((latitude * Math.PI) / 180)
  return east ** 2 + (otherLatitude - latitude) ** 2
}

function nearbyRoute(route: RouteDetail): NearbyRoute {
  const { id, name, distanceMeters } = route
  const naming: NamedRoute = route.origin === 'synced' ? { name, displayName: route.displayName } : { name }
  return { id, distanceMeters, ...naming }
}

function nearest(route: RouteDetail, candidates: readonly RouteDetail[]): NearbyRoute[] {
  const from = centre(route)
  return candidates
    .filter(({ id }) => id !== route.id)
    .map((other) => ({ other, away: separation(from, centre(other)) }))
    .sort((a, b) => a.away - b.away || a.other.id.localeCompare(b.other.id))
    .slice(0, NEARBY_LIMIT)
    .map(({ other }) => nearbyRoute(other))
}

/** Null for a route that is not among `routes` or has no territory. */
export function detailTerritory(routes: readonly RouteDetail[], routeId: string): DetailTerritory | null {
  const route = routes.find(({ id }) => id === routeId)
  const main = route?.municipalities?.[0]
  if (route === undefined || main === undefined) {
    return null
  }
  const tree = territoryTree(routes)
  const province = tree.find(({ slug }) => slug === territorySlug(main.province))!
  const concellos = (route.municipalities ?? []).flatMap(({ name, province: within }) => {
    const segments = [territorySlug(within), territorySlug(name)]
    const paged = tree.find(({ slug }) => slug === segments[0])?.concellos.some(({ slug }) => slug === segments[1])
    return paged ? [{ name, segments }] : []
  })
  return {
    province: { name: main.province, segments: [province.slug] },
    concellos,
    nearby: nearest(route, province.routes),
  }
}

// Every page of a generation reads the same immutable input, so it is parsed once.
let generation: Promise<RouteDetail[]> | undefined

const readRoutes = async (read?: GenerationInputsReader) => (await readPublications(read) ?? []).map(({ route }) => route)

/** The territory links of one route, or null outside a route page generation. */
export async function readDetailTerritory(routeId: string, read?: GenerationInputsReader): Promise<DetailTerritory | null> {
  return detailTerritory(await (read ? readRoutes(read) : (generation ??= readRoutes())), routeId)
}
