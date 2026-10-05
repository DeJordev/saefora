import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

import RouteCatalogue from '../app/routeexperience/RouteCatalogue.vue'
import type { CatalogueMapCallbacks, CatalogueMapRequest, CatalogueMarker, MapView } from '../app/routeexperience/catalogue-map'
import { catalogueReturn } from '../app/routeexperience/catalogue-return'
import { messages, type Locale } from '../app/i18n/messages'
import type { Bbox, QueryInput, QueryOutput } from '../app/routeexperience/navigation-query'
import { listRoutes } from '../generated'
import type { RouteList, RouteSummary } from '../generated/types.gen'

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

vi.mock('../generated', () => ({
  listRoutes: vi.fn(),
}))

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

const mockedListRoutes = vi.mocked(listRoutes)

type ListResult = Awaited<ReturnType<typeof listRoutes>>

const STYLE_URL = 'https://tiles.example/style.json'
const AREA: Bbox = [-8.6, 42.4, -8.0, 42.9]
const OTHER_AREA: Bbox = [-9.1, 42.0, -8.7, 42.3]

function deferredRequests() {
  const settlements: Array<(result: ListResult) => void> = []
  mockedListRoutes.mockImplementation(() => new Promise<ListResult>((resolve) => {
    settlements.push(resolve)
  }) as ReturnType<typeof listRoutes>)
  return settlements
}

function summary(id: string): RouteSummary {
  return {
    id,
    name: { gl: `Ruta ${id}` },
    shortDescription: { gl: 'Descrición' },
    distanceMeters: 1000,
    ascentMeters: 10,
    intendedDurationMinutes: 90,
    bbox: [-8.2, 42.6, -8.1, 42.7],
  }
}

function page(ids: string[], nextCursor?: string): ListResult {
  const data: RouteList = { items: ids.map(summary), nextCursor }
  return { data, error: undefined } as ListResult
}

// A catalogue history entry; with a position, followed routes record a return origin.
function fakeLocation(initial: QueryInput, position?: number) {
  const replacements: QueryOutput[] = []
  const opened: string[] = []
  let current: QueryInput = initial
  return {
    replacements,
    opened,
    location: {
      query: () => current,
      replace: (query: QueryOutput) => {
        replacements.push(query)
        current = query
      },
      entry: () => (position === undefined ? undefined : { position, fullPath: `/rutas/?${new URLSearchParams(current as Record<string, string>)}` }),
      open: (path: string) => {
        opened.push(path)
      },
    },
  }
}

let wrapper: VueWrapper | undefined
const scrolled: Element[] = []
// The text each scrolled element had when it was scrolled into view.
const scrolledText: string[] = []

beforeEach(() => {
  mockedListRoutes.mockReset()
  catalogueReturn.invalidate()
  sessions.length = 0
  scrolled.length = 0
  scrolledText.length = 0
  Element.prototype.scrollIntoView = function (this: Element) {
    scrolled.push(this)
    scrolledText.push(this.textContent ?? '')
  }
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})

type MountOptions = { locale?: Locale, query?: QueryInput, styleUrl?: string, position?: number }

async function mountCatalogue(options: MountOptions = {}) {
  const fake = fakeLocation(options.query ?? {}, options.position)
  wrapper = mount(RouteCatalogue, {
    props: { locale: options.locale ?? 'gl', location: fake.location, styleUrl: options.styleUrl ?? STYLE_URL },
    attachTo: document.body,
  })
  await nextTick()
  return { catalogue: wrapper, ...fake }
}

async function activateMap(catalogue: VueWrapper) {
  await catalogue.get('button[data-map-control]').trigger('click')
  await nextTick()
  const session = sessions.at(-1)!
  session.callbacks.ready()
  await nextTick()
  return session
}

function query(call: number) {
  return mockedListRoutes.mock.calls[call]![0]!.query
}

function cards(catalogue: VueWrapper) {
  return catalogue.findAll('ul > li')
}

describe('catalogue with its map', () => {
  it.each<Locale>(['gl', 'es'])('places the inactive map before the list without loading it (%s)', async (locale) => {
    const settlements = deferredRequests()
    const { catalogue } = await mountCatalogue({ locale })
    settlements[0]!(page(['a']))
    await flushPromises()
    const section = catalogue.get('[data-catalogue-map]')
    expect(section.text()).toContain(messages[locale].catalogueMap.notice)
    const list = catalogue.get('ul').element
    expect(section.element.compareDocumentPosition(list) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    const select = catalogue.get('select').element
    expect(select.compareDocumentPosition(section.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(sessions).toHaveLength(0)
  })

  it('omits the map without a configured style', async () => {
    deferredRequests()
    const { catalogue } = await mountCatalogue({ styleUrl: '' })
    expect(catalogue.find('[data-catalogue-map]').exists()).toBe(false)
  })

  it('opens the map with the configured style and markers for exactly the loaded cards, adding pages', async () => {
    const settlements = deferredRequests()
    const { catalogue } = await mountCatalogue()
    settlements[0]!(page(['a', 'b'], 'cursor-2'))
    await flushPromises()
    const session = await activateMap(catalogue)
    expect(session.request.styleUrl).toBe(STYLE_URL)
    expect(session.markers.at(-1)!.map((marker) => marker.id)).toEqual(['a', 'b'])
    expect(catalogue.get('[data-catalogue-map]').text()).toContain(messages.gl.catalogueMap.moreRemaining)
    await catalogue.get('button:not([data-map-control]):not([data-area-search]):not([data-area-reset])').trigger('click')
    settlements[1]!(page(['c']))
    await flushPromises()
    expect(session.markers.at(-1)!.map((marker) => marker.id)).toEqual(['a', 'b', 'c'])
    expect(cards(catalogue)).toHaveLength(3)
    expect(session.galicia).toBe(0)
    expect(catalogue.get('[data-catalogue-map]').text()).not.toContain(messages.gl.catalogueMap.moreRemaining)
  })

  it('applies the visible area only on search, with the selected duration and a fresh first page', async () => {
    const settlements = deferredRequests()
    const { catalogue, replacements } = await mountCatalogue({ query: { maxDurationMinutes: '240', keep: 'yes' } })
    settlements[0]!(page(['a'], 'cursor-2'))
    await flushPromises()
    const session = await activateMap(catalogue)
    session.area = AREA
    session.callbacks.moved()
    await nextTick()
    expect(mockedListRoutes).toHaveBeenCalledTimes(1)
    const search = catalogue.get('button[data-area-search]')
    ;(search.element as HTMLButtonElement).focus()
    await search.trigger('click')
    expect(mockedListRoutes).toHaveBeenCalledTimes(2)
    expect(query(1)).toEqual({ limit: 20, bbox: [...AREA], maxDurationMinutes: 240, cursor: undefined })
    expect(replacements.at(-1)).toEqual({ keep: 'yes', bbox: AREA.join(','), maxDurationMinutes: '240' })
    expect(session.markers.at(-1)).toEqual([])
    expect(cards(catalogue)).toHaveLength(0)
    settlements[1]!(page(['d']))
    await flushPromises()
    expect(session.markers.at(-1)!.map((marker) => marker.id)).toEqual(['d'])
    expect(document.activeElement).toBe(search.element)
    expect(session.galicia).toBe(0)
  })

  it('changes duration over the applied area, not the pending view', async () => {
    const settlements = deferredRequests()
    const { catalogue } = await mountCatalogue({ query: { bbox: AREA.join(',') } })
    settlements[0]!(page(['a']))
    await flushPromises()
    const session = await activateMap(catalogue)
    expect(session.request.area).toEqual(AREA)
    session.area = OTHER_AREA
    session.callbacks.moved()
    await catalogue.get('select').setValue('120')
    expect(query(1)).toEqual({ limit: 20, bbox: [...AREA], maxDurationMinutes: 120, cursor: undefined })
  })

  it('resets only the area, keeping duration, before the map is ever shown', async () => {
    const settlements = deferredRequests()
    const { catalogue, replacements } = await mountCatalogue({ query: { bbox: AREA.join(','), maxDurationMinutes: '360' } })
    settlements[0]!(page(['a'], 'cursor-2'))
    await flushPromises()
    const reset = catalogue.get('button[data-area-reset]')
    ;(reset.element as HTMLButtonElement).focus()
    await reset.trigger('click')
    expect(query(1)).toEqual({ limit: 20, bbox: undefined, maxDurationMinutes: 360, cursor: undefined })
    expect(replacements.at(-1)).toEqual({ maxDurationMinutes: '360' })
    expect(document.activeElement).toBe(reset.element)
    expect(sessions).toHaveLength(0)
  })

  it('resets the area from a failed map and keeps the HTML catalogue usable', async () => {
    const settlements = deferredRequests()
    const { catalogue } = await mountCatalogue({ query: { bbox: AREA.join(',') } })
    settlements[0]!(page(['a']))
    await flushPromises()
    const session = await activateMap(catalogue)
    session.callbacks.failed('resource')
    await flushPromises()
    expect(catalogue.find('[data-map-canvas]').exists()).toBe(false)
    expect(catalogue.get('ul a').attributes('href')).toBe('/rutas/a/')
    await catalogue.get('button[data-area-reset]').trigger('click')
    expect(query(1)).toMatchObject({ bbox: undefined })
  })

  it('highlights and scrolls to the selected card without moving focus or requesting', async () => {
    const settlements = deferredRequests()
    const { catalogue } = await mountCatalogue({ locale: 'es' })
    settlements[0]!(page(['a', 'b']))
    await flushPromises()
    const session = await activateMap(catalogue)
    const focused = catalogue.get('button[data-map-control]').element as HTMLButtonElement
    focused.focus()
    session.callbacks.selected('b')
    await nextTick()
    const card = cards(catalogue)[1]!
    expect(card.attributes('data-selected')).toBe('true')
    expect(card.text()).toContain(messages.es.catalogueMap.selected)
    expect(cards(catalogue)[0]!.attributes('data-selected')).toBeUndefined()
    expect(scrolled).toEqual([card.element])
    // The card is scrolled with its selected indication, so it fits as shown.
    expect(scrolledText[0]).toContain(messages.es.catalogueMap.selected)
    expect(document.activeElement).toBe(focused)
    expect(session.selections.at(-1)).toBe('b')
    expect(mockedListRoutes).toHaveBeenCalledTimes(1)
  })

  it('clears selection when the results are replaced, without reselecting on settlement', async () => {
    const settlements = deferredRequests()
    const { catalogue } = await mountCatalogue()
    settlements[0]!(page(['a', 'b']))
    await flushPromises()
    const session = await activateMap(catalogue)
    session.callbacks.selected('a')
    await nextTick()
    await catalogue.get('select').setValue('240')
    expect(session.selections.at(-1)).toBeUndefined()
    settlements[1]!(page(['a']))
    await flushPromises()
    expect(cards(catalogue)[0]!.attributes('data-selected')).toBeUndefined()
    expect(scrolled).toHaveLength(1)
  })

  it('keeps an obsolete area response from changing cards or markers', async () => {
    const settlements = deferredRequests()
    const { catalogue } = await mountCatalogue()
    settlements[0]!(page(['a']))
    await flushPromises()
    const session = await activateMap(catalogue)
    session.area = AREA
    await catalogue.get('button[data-area-search]').trigger('click')
    session.area = OTHER_AREA
    await catalogue.get('button[data-area-search]').trigger('click')
    settlements[2]!(page(['new']))
    await flushPromises()
    settlements[1]!(page(['old']))
    await flushPromises()
    expect(cards(catalogue).map((card) => card.get('a').text())).toEqual(['Ruta new'])
    expect(session.markers.at(-1)!.map((marker) => marker.id)).toEqual(['new'])
    expect(query(2)).toMatchObject({ bbox: [...OTHER_AREA] })
  })

  it('keeps cards and markers when a further page fails', async () => {
    const settlements = deferredRequests()
    const { catalogue } = await mountCatalogue()
    settlements[0]!(page(['a'], 'cursor-2'))
    await flushPromises()
    const session = await activateMap(catalogue)
    session.callbacks.selected('a')
    await nextTick()
    await catalogue.get('button:not([data-map-control]):not([data-area-search]):not([data-area-reset])').trigger('click')
    settlements[1]!({ data: undefined, error: {} } as ListResult)
    await flushPromises()
    expect(cards(catalogue)).toHaveLength(1)
    expect(session.markers.at(-1)!.map((marker) => marker.id)).toEqual(['a'])
    expect(cards(catalogue)[0]!.attributes('data-selected')).toBe('true')
  })
})

describe('catalogue map on a same-tab return', () => {
  const VIEW: MapView = { center: [-8.4, 42.7], zoom: 11 }

  // Explores a list with a ready map, selects b and follows a, leaving the page.
  async function departWithMap(locale: Locale, view: MapView | undefined = VIEW) {
    const settlements = deferredRequests()
    const { catalogue, opened } = await mountCatalogue({ locale, query: { bbox: AREA.join(',') }, position: 4 })
    settlements[0]!(page(['a', 'b'], 'cursor-2'))
    await flushPromises()
    const session = await activateMap(catalogue)
    session.view = view
    session.callbacks.moved()
    session.callbacks.selected('b')
    await nextTick()
    await catalogue.get('ul a').trigger('click')
    expect(opened).toHaveLength(1)
    catalogue.unmount()
    wrapper = undefined
    expect(session.disposals).toBe(1)
    return settlements
  }

  async function returnTo(locale: Locale, query: QueryInput = { bbox: AREA.join(',') }) {
    const fake = fakeLocation(query, 4)
    wrapper = mount(RouteCatalogue, { props: { locale, location: fake.location, styleUrl: STYLE_URL }, attachTo: document.body })
    return wrapper
  }

  it.each<Locale>(['gl', 'es'])('recreates the activated map at its view with the selection and list, focusing the followed link (%s)', async (locale) => {
    await departWithMap(locale)
    const calls = mockedListRoutes.mock.calls.length
    const catalogue = await returnTo(locale)
    expect(catalogue.find('[data-map-canvas]').exists()).toBe(true)
    expect(cards(catalogue)).toHaveLength(2)
    await nextTick()
    const session = sessions.at(-1)!
    expect(sessions).toHaveLength(2)
    expect(session.request).toMatchObject({ view: VIEW, area: AREA })
    expect(catalogue.get('[data-area-state]').text()).toBe(messages[locale].catalogueMap.pendingArea)
    expect(session.markers.at(-1)!.map((marker) => marker.id)).toEqual(['a', 'b'])
    expect(session.selections.at(-1)).toBe('b')
    expect(cards(catalogue)[1]!.attributes('data-selected')).toBe('true')
    expect(document.activeElement).toBe(catalogue.get('ul a').element)
    expect(scrolled).toHaveLength(1)
    expect(mockedListRoutes.mock.calls.length).toBe(calls)
  })

  it('keeps focus on the followed link and the HTML usable when the recreated map fails', async () => {
    await departWithMap('gl')
    const catalogue = await returnTo('gl')
    await nextTick()
    sessions.at(-1)!.callbacks.failed('import')
    await flushPromises()
    expect(document.activeElement).toBe(catalogue.get('ul a').element)
    expect(catalogue.find('[data-map-canvas]').exists()).toBe(false)
    expect(catalogue.get('button[data-map-control]').text()).toBe(messages.gl.catalogueMap.retry)
    expect(cards(catalogue)).toHaveLength(2)
  })

  it('needs explicit activation again when the map was still loading on departure', async () => {
    const settlements = deferredRequests()
    const { catalogue } = await mountCatalogue({ position: 4 })
    settlements[0]!(page(['a']))
    await flushPromises()
    await catalogue.get('button[data-map-control]').trigger('click')
    await nextTick()
    sessions[0]!.view = VIEW
    await catalogue.get('ul a').trigger('click')
    catalogue.unmount()
    expect(sessions[0]!.disposals).toBe(1)
    const returned = await returnTo('gl', {})
    await nextTick()
    expect(sessions).toHaveLength(1)
    expect(returned.find('[data-map-canvas]').exists()).toBe(false)
    expect(cards(returned)).toHaveLength(1)
  })

  it('does not reactivate the map for a new entry such as a reload or shared link', async () => {
    await departWithMap('gl')
    deferredRequests()
    const { catalogue } = await mountCatalogue({ query: { bbox: AREA.join(',') }, position: 5 })
    await nextTick()
    expect(sessions).toHaveLength(1)
    expect(catalogue.find('[data-map-canvas]').exists()).toBe(false)
    expect(mockedListRoutes).toHaveBeenCalled()
  })

  it('keeps the pending view and selection out of the URL', async () => {
    const settlements = deferredRequests()
    const { catalogue, replacements } = await mountCatalogue({ position: 4 })
    settlements[0]!(page(['a']))
    await flushPromises()
    const session = await activateMap(catalogue)
    session.area = AREA
    session.callbacks.moved()
    session.callbacks.selected('a')
    await nextTick()
    expect(replacements).toEqual([])
  })
})
