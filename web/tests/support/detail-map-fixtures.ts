/**
 * Deterministic cartography for the generated route detail map cases.
 *
 * The generated pages embed the default IGN style URL. Its host answers here
 * with a style holding only a background, so the real MapLibre bundle draws
 * the route track the page supplies without requesting any tile: no tile is
 * cancelled and no relief error is logged, so the detail fixture needs no
 * cartography tolerance. Any other request that leaves the site is aborted
 * and recorded, which also fails the detail fixture's failed-request check.
 * The routes belong to the page and are removed by the detail fixture's
 * cleanup; the static map scenarios keep the tiled and relief style.
 */
import { expect, type Locator, type Page } from '@playwright/test'

import { abortedCartography, CARTOGRAPHY_HOSTS, serveBlankCartography, STYLE_PATH } from '../e2e/route-detail-map-scenarios.mjs'
import { revisedPublication } from './detail-evaluations'

export { abortedCartography, serveBlankCartography }

const fixtureStyle = {
  version: 8,
  name: 'detail-fixture',
  sources: {},
  layers: [{ id: 'background', type: 'background', paint: { 'background-color': '#e8efe0' } }],
}

/** What the page asked of external hosts; `failStyle` makes the style answer 500. */
export type Cartography = { failStyle: boolean; requests: string[]; referrers: string[]; foreign: string[] }

/** The style URL the generated pages embed. */
export const styleURL = `https://${CARTOGRAPHY_HOSTS[0]}${STYLE_PATH}`

/**
 * Answers the IGN style and records every request that leaves the site. Route
 * handlers are drained on teardown by `DetailFixture.dispose()`.
 */
export async function serveDetailCartography(page: Page, site: string): Promise<Cartography> {
  const cartography: Cartography = { failStyle: false, requests: [], referrers: [], foreign: [] }
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.protocol === 'data:' || url.protocol === 'blob:' || url.host === site) return
    ;(request.url() === styleURL ? cartography.requests : cartography.foreign).push(request.url())
    cartography.referrers.push(request.headers().referer ?? '')
  })
  await page.route((url) => url.host !== site && url.protocol.startsWith('http'), (route) => {
    if (route.request().url() !== styleURL) return route.abort('blockedbyclient')
    return cartography.failStyle
      ? route.fulfill({ status: 500, body: '' })
      : route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(fixtureStyle) })
  })
  return cartography
}

/** Asserts that only the style left the site and that nothing named the route. */
export function expectPrivateCartography(cartography: Cartography, secrets: string[]): void {
  expect(cartography.foreign, 'requests to other hosts').toEqual([])
  const leaked = [...cartography.requests, ...cartography.referrers].filter((value) => secrets.some((secret) => value.includes(secret)))
  expect(leaked, 'cartography requests naming the route').toEqual([])
}

/** Geolocation calls counted by the static module's guardGeolocation init script. */
export function geolocationCalls(page: Page): Promise<number> {
  return page.evaluate(() => (window as unknown as { __geolocationCalls: number }).__geolocationCalls)
}

/** A later publication of the reviewed route whose track runs west to east. */
export const retrackedPublication = {
  ...revisedPublication,
  route: { ...revisedPublication.route, track: { type: 'LineString', coordinates: [[-8.2, 42.65], [-8.1, 42.65]] } },
}

/** The map block of a detail page, its control and its status line. */
export function routeMap(page: Page): { block: Locator; control: Locator; status: Locator } {
  const block = page.locator('section[data-route-map]')
  return { block, control: block.locator('button[data-map-control]'), status: block.getByRole('status') }
}
