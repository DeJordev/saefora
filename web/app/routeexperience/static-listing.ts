/**
 * The catalogue listing written into generated pages: every route of the
 * guarded generation input, reduced to its identity, name and magnitudes.
 *
 * It lets visitors without JavaScript and search engines reach each route.
 * It is as old as its generation, so the live catalogue always replaces it.
 */
import type { RouteSummary } from '../../generated/types.gen'
import { parseGenerationInput } from './detail-page'
import type { NamedRoute } from './route-facts'

/** The facts of one route that a generated listing may disclose. */
export type ListedRoute = NamedRoute & Pick<RouteSummary, 'id' | 'distanceMeters' | 'ascentMeters' | 'intendedDurationMinutes'>

/** Reads every generation input by route id, or undefined when there is no input directory. */
export type GenerationInputsReader = () => Promise<ReadonlyMap<string, string> | undefined>

// The same directory the route pages read (see detail-page.ts), sorted by id.
async function readGenerationInputs(): Promise<ReadonlyMap<string, string> | undefined> {
  if (import.meta.server) {
    const directory = process.env.SAEFORA_ROUTE_DETAIL_INPUT
    if (!directory) {
      return undefined
    }
    const { readdir, readFile } = await import('node:fs/promises')
    const { join } = await import('node:path')
    const inputs = new Map<string, string>()
    for (const file of (await readdir(directory)).filter((name) => name.endsWith('.json')).sort()) {
      inputs.set(file.slice(0, -'.json'.length), await readFile(join(directory, file), 'utf8'))
    }
    return inputs
  }
  return undefined
}

/**
 * Returns the listing of a route page generation, or null when the page must
 * stay generic: outside such a generation or with an empty catalogue. An
 * invalid input fails generation instead of silently omitting its route.
 */
export async function readStaticListing(read: GenerationInputsReader = readGenerationInputs): Promise<ListedRoute[] | null> {
  const inputs = await read()
  if (inputs === undefined || inputs.size === 0) {
    return null
  }
  return [...inputs].map(([routeId, content]) => {
    const { route } = parseGenerationInput(routeId, content)
    const { id, name, distanceMeters, ascentMeters, intendedDurationMinutes } = route
    const naming: NamedRoute = route.origin === 'synced' ? { name, displayName: route.displayName } : { name }
    return { id, ...naming, distanceMeters, ascentMeters, intendedDurationMinutes }
  })
}
