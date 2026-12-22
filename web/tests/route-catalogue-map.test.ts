import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp, nextTick } from 'vue'
import { renderToString } from 'vue/server-renderer'

import RouteCatalogueMap from '../app/routeexperience/RouteCatalogueMap.vue'
import type { CatalogueMapCallbacks, CatalogueMapRequest, CatalogueMarker, MapView } from '../app/routeexperience/catalogue-map'
import { messages, type Locale } from '../app/i18n/messages'
import type { Bbox } from '../app/routeexperience/navigation-query'
import type { RouteSummary } from '../generated/types.gen'

type FakeSession = {
  request: CatalogueMapRequest
  callbacks: CatalogueMapCallbacks
  markers: CatalogueMarker[][]
  selections: Array<string | undefined>
  area: Bbox | undefined
  view: MapView | undefined
  galicia: number
  disposals: number
}

const sessions = vi.hoisted(() => [] as FakeSession[])

vi.mock('../app/routeexperience/catalogue-map', () => ({
  openCatalogueMap(request: CatalogueMapRequest, callbacks: CatalogueMapCallbacks) {
    const session: FakeSession = { request, callbacks, markers: [], selections: [], area: undefined, view: undefined, galicia: 0, disposals: 0 }
    sessions.push(session)
    return {
      setMarkers: (markers: CatalogueMarker[]) => session.markers.push([...markers]),
      select: (routeId: string | undefined) => session.selections.push(routeId),
      visibleArea: () => session.area,
      currentView: () => session.view,
      showGalicia: () => (session.galicia += 1),
      dispose: () => (session.disposals += 1),
    }
  },
}))

const STYLE_URL = 'https://tiles.example/style.json'
const AREA: Bbox = [-8.6, 42.4, -8.0, 42.9]

function summary(id: string, overrides: Partial<RouteSummary> = {}): RouteSummary {
  return {
    id,
    name: { gl: `Ruta ${id}` },
    shortDescription: { gl: 'Descrición.' },
    distanceMeters: 1000,
    ascentMeters: 100,
    intendedDurationMinutes: 120,
    bbox: [-8.9, 42.6, -8.2, 43.1],
    ...overrides,
  }
}

type Props = {
  locale: Locale
  styleUrl: string
  routes: readonly RouteSummary[]
  moreRemaining: boolean
  appliedArea?: Bbox
  selectedRouteId?: string
  restoredView?: MapView
}

let wrapper: VueWrapper | undefined

beforeEach(() => {
  sessions.length = 0
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})

function mountMap(overrides: Partial<Props> = {}) {
  const props: Props = { locale: 'gl', styleUrl: STYLE_URL, routes: [summary('a')], moreRemaining: false, ...overrides }
  wrapper = mount(RouteCatalogueMap, { props, attachTo: document.body })
  return wrapper
}

function control(map: VueWrapper) {
  return map.get<HTMLButtonElement>('button[data-map-control]')
}

function searchButton(map: VueWrapper) {
  return map.find<HTMLButtonElement>('button[data-area-search]')
}

function resetButton(map: VueWrapper) {
  return map.get<HTMLButtonElement>('button[data-area-reset]')
}

function status(map: VueWrapper) {
  return map.get('[role="status"]').text()
}

function areaState(map: VueWrapper) {
  return map.get('[data-area-state]').text()
}

/** Lets the session opened on mount start, and returns it. */
async function opened() {
  await nextTick()
  await nextTick()
  return sessions.at(-1)!
}

async function openedReady() {
  const session = await opened()
  session.callbacks.ready()
  await nextTick()
  return session
}

describe('RouteCatalogueMap generated HTML', () => {
  it.each<Locale>(['gl', 'es'])('explains the external cartography, reserves the map and opens nothing (%s)', async (locale) => {
    const text = messages[locale].catalogueMap
    const html = await renderToString(createSSRApp(RouteCatalogueMap, { locale, styleUrl: STYLE_URL, routes: [summary('a')], moreRemaining: false }))
    expect(html).toContain(text.notice)
    expect(html).toContain(`${text.creditLabel} ${text.credit}, ${text.licence}`)
    expect(html).toContain(`<noscript>${text.noScript}</noscript>`)
    expect(html).toContain('data-map-canvas')
    expect(html).not.toContain('data-map-control')
    expect(html).not.toContain('data-area-search')
    expect(html).not.toContain(text.loading)
    expect(sessions).toHaveLength(0)
  })
})

describe('RouteCatalogueMap loading', () => {
  it.each<Locale>(['gl', 'es'])('opens one session on mount with the configured style and no control (%s)', async (locale) => {
    const text = messages[locale].catalogueMap
    const map = mountMap({ locale })
    expect(map.get('h2').text()).toBe(text.title)
    expect(map.get('section').attributes('aria-labelledby')).toBe(map.get('h2').attributes('id'))
    const session = await opened()
    expect(sessions).toHaveLength(1)
    expect(session.request).toMatchObject({ styleUrl: STYLE_URL, uiStrings: text.controls })
    expect(session.request.area).toBeUndefined()
    expect(session.request.container).toBe(map.get('[data-map-canvas]').element)
    expect(status(map)).toBe(text.loading)
    expect(map.find('[data-map-control]').exists()).toBe(false)
    session.callbacks.ready()
    await nextTick()
    expect(status(map)).toBe(text.ready)
    expect(document.activeElement).toBe(document.body)
  })

  it('keeps an applied area explicit and resettable after the map failed', async () => {
    const text = messages.gl.catalogueMap
    const map = mountMap({ appliedArea: AREA })
    const session = await opened()
    session.callbacks.failed('resource')
    await nextTick()
    expect(areaState(map)).toBe(text.appliedArea)
    expect(resetButton(map).text()).toBe(text.reset)
    expect(resetButton(map).attributes('aria-disabled')).toBeUndefined()
    resetButton(map).element.focus()
    await resetButton(map).trigger('click')
    expect(map.emitted('reset')).toHaveLength(1)
    await map.setProps({ appliedArea: undefined })
    expect(document.activeElement).toBe(resetButton(map).element)
    expect(resetButton(map).attributes('aria-disabled')).toBe('true')
    await resetButton(map).trigger('click')
    expect(map.emitted('reset')).toHaveLength(1)
  })

  it('starts from the applied area', async () => {
    mountMap({ appliedArea: AREA })
    const session = await opened()
    expect(session.request.area).toEqual(AREA)
  })

  it('offers an explicit retry after a failure, moving focus taken from the map to it', async () => {
    const text = messages.gl.catalogueMap
    const map = mountMap()
    const session = await openedReady()
    const marker = document.createElement('button')
    map.get('[data-map-canvas]').element.append(marker)
    marker.focus()
    session.callbacks.failed('resource')
    await nextTick()
    await nextTick()
    expect(session.disposals).toBe(1)
    expect(map.find('[data-map-canvas]').exists()).toBe(false)
    expect(status(map)).toBe(text.failed)
    expect(control(map).text()).toBe(text.retry)
    expect(document.activeElement).toBe(control(map).element)
    await control(map).trigger('click')
    await nextTick()
    expect(sessions).toHaveLength(2)
    expect(document.activeElement).toBe(control(map).element)
    expect(control(map).attributes('aria-disabled')).toBe('true')
  })

  it('leaves focus a visitor moved elsewhere when the map fails', async () => {
    const outside = document.createElement('button')
    document.body.append(outside)
    mountMap()
    const session = await openedReady()
    outside.focus()
    session.callbacks.failed('timeout')
    await nextTick()
    await nextTick()
    expect(document.activeElement).toBe(outside)
  })

  it('disposes the session once on unmount', async () => {
    const map = mountMap()
    const session = await openedReady()
    map.unmount()
    wrapper = undefined
    expect(session.disposals).toBe(1)
  })

  it('opens nothing when unmounted before the mount tick settles', async () => {
    const map = mountMap()
    map.unmount()
    wrapper = undefined
    await nextTick()
    expect(sessions).toHaveLength(0)
  })
})

describe('RouteCatalogueMap markers', () => {
  it('shows only recognized loaded routes, named in their language, and explains approximation', async () => {
    const text = messages.es.catalogueMap
    const routes = [
      summary('a', { name: { gl: 'Fervenza', es: 'Cascada' }, bbox: [-9, 42, -8, 43] }),
      summary('b', { name: { gl: 'Souto' }, bbox: [-8, 42, -8, 42] }),
      {
        id: 'd', origin: 'synced', name: { text: 'A_RÚA-QUIROGA', lang: 'und' }, displayName: 'A Rúa – Quiroga', camino: 'inverno',
        distanceMeters: 1000, ascentMeters: 100, intendedDurationMinutes: 120, bbox: [-8, 43, -8, 43],
      } satisfies RouteSummary,
      summary('c', { bbox: [-8, 43, -9, 42] }),
    ]
    const map = mountMap({ locale: 'es', routes })
    const session = await openedReady()
    expect(session.markers.at(-1)).toEqual([
      { id: 'a', position: [-8.5, 42.5], name: 'Cascada', lang: 'es', approximation: text.markerApproximation },
      { id: 'b', position: [-8, 42], name: 'Souto', lang: 'gl', approximation: text.markerApproximation },
      { id: 'd', position: [-8, 43], name: 'A Rúa – Quiroga', lang: '', approximation: text.markerApproximation },
    ])
    expect(map.text()).toContain(text.approximate)
    expect(map.text()).toContain(text.unplaced)
  })

  it('follows loaded pages and discloses remaining ones', async () => {
    const text = messages.gl.catalogueMap
    const map = mountMap({ moreRemaining: true })
    const session = await openedReady()
    expect(map.text()).toContain(text.moreRemaining)
    expect(map.text()).not.toContain(text.unplaced)
    await map.setProps({ routes: [summary('a'), summary('b')], moreRemaining: false })
    expect(session.markers.at(-1)!.map((marker) => marker.id)).toEqual(['a', 'b'])
    expect(map.text()).not.toContain(text.moreRemaining)
  })

  it('reports a marker selection and reflects the selected route', async () => {
    const map = mountMap({ selectedRouteId: 'a' })
    const session = await openedReady()
    expect(session.selections.at(-1)).toBe('a')
    session.callbacks.selected('a')
    expect(map.emitted('select')).toEqual([['a']])
    await map.setProps({ selectedRouteId: undefined })
    expect(session.selections.at(-1)).toBeUndefined()
  })
})

describe('RouteCatalogueMap area', () => {
  it('states that results cover every route until an area is applied', async () => {
    const text = messages.gl.catalogueMap
    const map = mountMap()
    await openedReady()
    expect(areaState(map)).toBe(text.allRoutes)
    expect(searchButton(map).text()).toBe(text.search)
  })

  it('only marks a moved view as pending and applies it on explicit search', async () => {
    const text = messages.gl.catalogueMap
    const map = mountMap()
    const session = await openedReady()
    session.area = AREA
    session.callbacks.moved()
    await nextTick()
    expect(areaState(map)).toBe(text.pendingArea)
    expect(map.emitted('apply')).toBeUndefined()
    searchButton(map).element.focus()
    await searchButton(map).trigger('click')
    expect(map.emitted('apply')).toEqual([[AREA]])
    await map.setProps({ appliedArea: AREA })
    expect(areaState(map)).toBe(text.appliedArea)
    expect(document.activeElement).toBe(searchButton(map).element)
    expect(session.galicia).toBe(0)
  })

  it('keeps results and explains an invalid view instead of searching', async () => {
    const text = messages.gl.catalogueMap
    const map = mountMap({ appliedArea: AREA })
    const session = await openedReady()
    session.area = undefined
    session.callbacks.moved()
    await searchButton(map).trigger('click')
    expect(map.emitted('apply')).toBeUndefined()
    expect(status(map)).toBe(text.invalidArea)
    session.area = AREA
    session.callbacks.moved()
    await nextTick()
    expect(status(map)).toBe(text.ready)
  })

  it('removes an applied area and returns the map to Galicia', async () => {
    const text = messages.gl.catalogueMap
    const map = mountMap({ appliedArea: AREA })
    const session = await openedReady()
    session.callbacks.moved()
    await resetButton(map).trigger('click')
    expect(map.emitted('reset')).toHaveLength(1)
    expect(session.galicia).toBe(1)
    await map.setProps({ appliedArea: undefined })
    expect(areaState(map)).toBe(text.allRoutes)
  })

  it('returns a moved map to Galicia without restarting results when no area is applied', async () => {
    const map = mountMap()
    const session = await openedReady()
    session.callbacks.moved()
    await nextTick()
    expect(resetButton(map).attributes('aria-disabled')).toBeUndefined()
    await resetButton(map).trigger('click')
    expect(session.galicia).toBe(1)
    expect(map.emitted('reset')).toBeUndefined()
    expect(areaState(map)).toBe(messages.gl.catalogueMap.allRoutes)
  })
})

describe('RouteCatalogueMap view restoration', () => {
  const VIEW: MapView = { center: [-8.4, 42.7], zoom: 11 }

  it('reports the view of a ready map only', async () => {
    const map = mountMap()
    const exposed = map.vm as unknown as { activatedView(): MapView | undefined }
    expect(exposed.activatedView()).toBeUndefined()
    const session = await opened()
    session.view = VIEW
    expect(exposed.activatedView()).toBeUndefined()
    session.callbacks.ready()
    await nextTick()
    expect(exposed.activatedView()).toEqual({ ...VIEW, pendingArea: false })
    session.callbacks.failed('resource')
    await nextTick()
    expect(exposed.activatedView()).toBeUndefined()
  })

  it('recreates the map at its earlier view with its canvas in the first render, keeping focus', async () => {
    const outside = document.createElement('a')
    outside.href = '#'
    document.body.append(outside)
    outside.focus()
    const map = mountMap({ restoredView: VIEW, appliedArea: AREA, selectedRouteId: 'a' })
    expect(map.find('[data-map-canvas]').exists()).toBe(true)
    await opened()
    expect(sessions).toHaveLength(1)
    expect(sessions[0]!.request).toMatchObject({ view: VIEW, area: AREA })
    expect(sessions[0]!.markers.at(-1)!.map((marker) => marker.id)).toEqual(['a'])
    expect(sessions[0]!.selections.at(-1)).toBe('a')
    expect(document.activeElement).toBe(outside)
    expect(areaState(map)).toBe(messages.gl.catalogueMap.appliedArea)
    sessions[0]!.callbacks.failed('import')
    await nextTick()
    await nextTick()
    expect(document.activeElement).toBe(outside)
    expect(control(map).text()).toBe(messages.gl.catalogueMap.retry)
  })

  it.each<Locale>(['gl', 'es'])('restores a pending area notice and clears it only on apply or reset (%s)', async (locale) => {
    const map = mountMap({ locale, appliedArea: AREA, restoredView: { ...VIEW, pendingArea: true } })
    await opened()
    sessions[0]!.callbacks.ready()
    sessions[0]!.area = AREA
    await nextTick()
    expect(areaState(map)).toBe(messages[locale].catalogueMap.pendingArea)
    await searchButton(map).trigger('click')
    expect(areaState(map)).toBe(messages[locale].catalogueMap.appliedArea)
    sessions[0]!.callbacks.moved()
    await nextTick()
    await resetButton(map).trigger('click')
    await map.setProps({ appliedArea: undefined })
    expect(areaState(map)).toBe(messages[locale].catalogueMap.allRoutes)
  })

  it('does not reuse the restored view after a failure', async () => {
    const map = mountMap({ restoredView: VIEW })
    await opened()
    sessions[0]!.callbacks.failed('resource')
    await nextTick()
    await control(map).trigger('click')
    await nextTick()
    expect(sessions[1]!.request.view).toBeUndefined()
  })
})

describe('RouteCatalogueMap collapsible toggle', () => {
  it.each<Locale>(['gl', 'es'])('toggles the map body while keeping reset accessible and no space-y/max-w-2xl (%s)', async (locale) => {
    const text = messages[locale].catalogueMap
    const map = mountMap({ locale, appliedArea: AREA })
    await openedReady()
    const toggle = map.get<HTMLButtonElement>('button[data-map-toggle]')
    const body = map.get(`#${toggle.attributes('aria-controls')}`)
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(toggle.text()).toBe(text.hideMap)
    expect(body.isVisible()).toBe(true)
    expect(map.find('button[data-area-search]').exists()).toBe(true)
    expect(map.html()).not.toContain('space-y-')
    expect(map.html()).not.toContain('max-w-2xl')

    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.text()).toBe(text.showMap)
    expect(body.isVisible()).toBe(false)
    expect(map.find('button[data-area-search]').exists()).toBe(false)
    expect(resetButton(map).isVisible()).toBe(true)
    expect(sessions).toHaveLength(1)

    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(body.isVisible()).toBe(true)
    expect(map.find('button[data-area-search]').exists()).toBe(true)
    expect(sessions).toHaveLength(1)
  })
})
