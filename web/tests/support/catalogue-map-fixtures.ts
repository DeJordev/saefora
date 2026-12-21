/**
 * Test-owned browser fixtures for the catalogue map.
 *
 * They extend the catalogue list fixture with the deterministic IGN
 * cartography of the static map scenarios (a small real style and tiles
 * intercepted at the official hosts, so the real MapLibre bundle renders
 * without network), a geolocation guard, and an ordered script for list
 * requests that carry an area. An area depends on the rendered view, so its
 * requests are matched by their other parameters and a valid area that is
 * either new or the one applied before; requests without an area fall through
 * to the list script. Cartography the map itself cancels after a view change
 * is the only tolerated failed request.
 */
import type { Locator, Page, Request, Route } from '@playwright/test'

import {
  cancelledCartography,
  guardGeolocation,
  interceptCartography,
  STYLE_PATH,
} from '../e2e/route-detail-map-scenarios.mjs'
import { type CatalogueLocale, expect, listPath, type ListQuery, test as catalogueTest } from './catalogue-fixtures'

/** Localized catalogue map text, mirroring the reviewed locale resources. */
const catalogueMapText = {
  gl: {
    title: 'Mapa das rutas',
    notice: 'O mapa carga a cartografía do Instituto Geográfico Nacional desde os seus servidores, que reciben o teu enderezo IP e a zona que miras. A táboa de rutas funciona igual sen o mapa.',
    retry: 'Reintentar mapa',
    ready: 'Mapa listo coas rutas da táboa.',
    failed: 'Non puidemos mostrar o mapa. As rutas seguen dispoñibles na táboa.',
    approximate: 'Cada marcador indica de forma aproximada unha ruta da lista no centro da caixa do seu trazado; pode non coincidir co camiño exacto.',
    moreRemaining: 'O mapa só mostra as rutas xa cargadas; aínda quedan máis por recibir.',
    allRoutes: 'A táboa inclúe todas as rutas, non só as da zona visible.',
    appliedArea: 'Resultados limitados á zona buscada no mapa.',
    areaDurationEmpty: 'Non hai rutas nesa zona coa duración máxima escollida.',
    pendingArea: 'Moveches o mapa respecto á zona actual. Preme «Buscar nesta zona» para actualizala.',
    search: 'Buscar nesta zona',
    reset: 'Ver toda Galicia',
    selected: 'Seleccionada no mapa',
    credit: '© Instituto Geográfico Nacional',
    zoomIn: 'Achegar',
    approximation: ', posición aproximada',
  },
  es: {
    title: 'Mapa de las rutas',
    notice: 'El mapa carga la cartografía del Instituto Geográfico Nacional desde sus servidores, que reciben tu dirección IP y la zona que miras. La tabla de rutas funciona igual sin el mapa.',
    retry: 'Reintentar mapa',
    ready: 'Mapa listo con las rutas de la tabla.',
    failed: 'No pudimos mostrar el mapa. Las rutas siguen disponibles en la tabla.',
    approximate: 'Cada marcador indica de forma aproximada una ruta de la lista en el centro de la caja de su trazado; puede no coincidir con el camino exacto.',
    moreRemaining: 'El mapa solo muestra las rutas ya cargadas; aún quedan más por recibir.',
    allRoutes: 'La tabla incluye todas las rutas, no solo las de la zona visible.',
    appliedArea: 'Resultados limitados a la zona buscada en el mapa.',
    areaDurationEmpty: 'No hay rutas en esa zona con la duración máxima elegida.',
    pendingArea: 'Has movido el mapa respecto a la zona actual. Pulsa «Buscar en esta zona» para actualizarla.',
    search: 'Buscar en esta zona',
    reset: 'Ver toda Galicia',
    selected: 'Seleccionada en el mapa',
    credit: '© Instituto Geográfico Nacional',
    zoomIn: 'Acercar',
    approximation: ', posición aproximada',
  },
} as const

export type CatalogueMapText = (typeof catalogueMapText)[keyof typeof catalogueMapText]

/** A valid Galician area as a shared link carries it. */
export const linkedArea = '-9.3,41.8,-6.7,43.8'

/**
 * One scripted area request: `area` is "new" for a search of the visible view
 * or "applied" for a request that must reuse the previously answered area.
 */
export type AreaAnswer = { query: ListQuery; area: 'new' | 'applied' | string; status?: number; body: unknown }

type Cartography = {
  failStyle: boolean
  requests: string[]
  referrers: string[]
  foreign: string[]
}

export class CatalogueMapFixture {
  readonly #page: Page
  readonly #cartography: Cartography
  readonly #cancelled: string[] = []
  readonly #answers: AreaAnswer[] = []
  readonly #unmatched: string[] = []
  readonly #areas: string[] = []
  readonly #requests: string[] = []

  private constructor(page: Page, cartography: Cartography) {
    this.#page = page
    this.#cartography = cartography
  }

  /** Installs cartography, geolocation guard and area route before navigation. */
  static async install(page: Page, baseURL: string): Promise<CatalogueMapFixture> {
    const fixture = new CatalogueMapFixture(page, await interceptCartography(page, baseURL))
    page.on('requestfailed', (request) => {
      if (cancelledCartography(`failed ${request.url()} ${request.failure()?.errorText}`)) {
        fixture.#cancelled.push(request.url())
      }
    })
    await guardGeolocation(page)
    await page.route((url) => url.pathname === listPath && url.searchParams.has('bbox'), (route) => fixture.#answer(route))
    return fixture
  }

  /** Appends area answers, consumed in order by matching area requests. */
  answerArea(...answers: AreaAnswer[]): void {
    this.#answers.push(...answers)
  }

  /** Makes the configured style answer 500 (or succeed again). */
  failStyle(failing: boolean): void {
    this.#cartography.failStyle = failing
  }

  /** The areas sent so far, in request order. */
  get areas(): readonly string[] {
    return this.#areas
  }

  /** URLs of the answered area requests, for matching an induced failure. */
  get requests(): readonly string[] {
    return this.#requests
  }

  /** Cartography requests the map cancelled, to tolerate exactly those. */
  get cancelledCartography(): string[] {
    return [...this.#cancelled]
  }

  /** The style URL, whose induced 500 a failure case tolerates. */
  get styleURL(): string {
    return this.#cartography.requests.find((request) => new URL(request).pathname === STYLE_PATH) ?? ''
  }

  /**
   * Asserts the area script was consumed exactly, that only the intercepted
   * IGN hosts were contacted with no more than the site origin as referrer,
   * and that geolocation was never requested.
   */
  async expectPrivateAndAnswered(): Promise<void> {
    expect(this.#unmatched, 'area requests outside the script').toEqual([])
    expect(this.#areas.length, 'scripted area answers requested').toBe(this.#answers.length)
    expect(this.#cartography.foreign, 'external requests').toEqual([])
    const leaked = this.#cartography.referrers.filter((referrer) => referrer !== '' && new URL(referrer).pathname !== '/')
    expect(leaked, 'cartography referrers beyond the origin').toEqual([])
    expect(await this.#page.evaluate(() => (window as unknown as { __geolocationCalls: number }).__geolocationCalls)).toBe(0)
  }

  async #answer(route: Route): Promise<void> {
    const request = route.request()
    const answer = this.#answers[this.#areas.length]
    const area = new URL(request.url()).searchParams.get('bbox') ?? ''
    if (answer === undefined || !matchesArea(request, answer, this.#areas.at(-1))) {
      this.#unmatched.push(request.url())
      await route.abort('blockedbyclient')
      return
    }
    this.#areas.push(area)
    this.#requests.push(request.url())
    await route.fulfill({ status: answer.status ?? 200, json: answer.body })
  }
}

function validArea(value: string): boolean {
  const area = value.split(',').map(Number)
  const [west, south, east, north] = area
  return area.length === 4 && area.every(Number.isFinite) && west! < east! && south! < north!
    && west! >= -180 && east! <= 180 && south! >= -90 && north! <= 90
}

function matchesArea(request: Request, answer: AreaAnswer, previous: string | undefined): boolean {
  const { bbox = '', ...others } = Object.fromEntries(new URL(request.url()).searchParams)
  const expectedArea = answer.area === 'applied' ? previous : answer.area === 'new' ? undefined : answer.area
  const areaMatches = expectedArea === undefined ? validArea(bbox) && bbox !== previous : bbox === expectedArea
  const names = new Set([...Object.keys(others), ...Object.keys(answer.query)])
  return areaMatches && [...names].every((name) => others[name] === answer.query[name])
}

/** Catalogue test with the list fixture plus a per-test map fixture. */
export const test = catalogueTest.extend<{ catalogueMap: CatalogueMapFixture }>({
  catalogueMap: async ({ page, catalogue, baseURL }, use) => {
    void catalogue // the list route must be registered first so area routes take precedence
    await use(await CatalogueMapFixture.install(page, baseURL!))
  },
})

export { expect }

/** The map block, a region labelled by its heading. */
export function mapBlock(page: Page, text: CatalogueMapText): Locator {
  return page.getByRole('region', { name: text.title, exact: true })
}

/** The retry control a failed map offers. */
export function mapControl(page: Page, text: CatalogueMapText): Locator {
  return mapBlock(page, text).getByRole('button', { name: text.retry, exact: true })
}

/** The map's own live status, separate from the list status. */
export function mapStatus(page: Page, text: CatalogueMapText): Locator {
  return mapBlock(page, text).getByRole('status')
}

/** Approximate route markers, named by route and approximation. */
export function markers(page: Page, text: CatalogueMapText): Locator {
  return mapBlock(page, text).getByRole('button', { name: new RegExp(`${text.approximation}$`) })
}

export function marker(page: Page, text: CatalogueMapText, routeName: string): Locator {
  return mapBlock(page, text).getByRole('button', { name: `${routeName}${text.approximation}` })
}

/**
 * Presses Tab until `target` has focus, failing after `limit` presses. The
 * default exceeds one full tab cycle of a route detail with a real forecast
 * day, whose candidate list adds one stop per window.
 */
export async function tabTo(page: Page, target: Locator, limit = 80): Promise<void> {
  for (let presses = 0; presses < limit; presses++) {
    if (await target.evaluate((element) => element === document.activeElement)) {
      return
    }
    await page.keyboard.press('Tab')
  }
  await expect(target).toBeFocused()
}

/** The catalogue map text for a list locale. */
export function mapTextFor(locale: CatalogueLocale): CatalogueMapText {
  return catalogueMapText[locale.language]
}
