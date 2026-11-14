/**
 * Deterministic cartography for the location browser fixtures.
 *
 * Every HTTP request that leaves the site is intercepted for the whole
 * browser context. Only a GET of the exact configured style URL is answered,
 * with a style holding nothing but a background, so the real MapLibre bundle
 * becomes ready without requesting a tile, glyph or sprite. Everything else
 * is aborted and recorded, never forwarded. This proves fixture readiness
 * only: neither tile or relief coverage nor the live provider.
 */
import type { BrowserContext } from '@playwright/test'

/** The style URL the generated pages embed unless their build configures another. */
export const defaultStyleURL = 'https://vt-mapabase.idee.es/files/styles/mapaBase_scn_color1_CNIG.json'

const fixtureStyle = {
  version: 8,
  name: 'location-fixture',
  sources: {},
  layers: [{ id: 'background', type: 'background', paint: { 'background-color': '#e8efe0' } }],
}

/**
 * What the pages asked of other hosts. While `failStyle` is set the style
 * answers 500; `foreign` lists every aborted request as `METHOD URL`.
 */
export type LocationCartography = {
  failStyle: boolean
  readonly styleURL: string
  readonly styleRequests: string[]
  readonly foreign: string[]
}

/**
 * Installs the interception on `context` before any navigation. `origin` is
 * the site under test; the route is removed with the context's other routes
 * by the location fixture's cleanup.
 */
export async function serveLocationCartography(
  context: BrowserContext,
  origin: string,
  styleURL: string = defaultStyleURL,
): Promise<LocationCartography> {
  const cartography: LocationCartography = { failStyle: false, styleURL, styleRequests: [], foreign: [] }
  await context.route((url) => url.protocol.startsWith('http') && url.origin !== origin, (route) => {
    const request = route.request()
    if (request.method() !== 'GET' || request.url() !== styleURL) {
      cartography.foreign.push(`${request.method()} ${request.url()}`)
      return route.abort('blockedbyclient')
    }
    cartography.styleRequests.push(request.url())
    return cartography.failStyle
      ? route.fulfill({ status: 500, body: '' })
      : route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(fixtureStyle) })
  })
  return cartography
}
