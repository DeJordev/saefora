import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { messages } from '../app/i18n/messages'
import RouteCatalogue from '../app/routeexperience/RouteCatalogue.vue'
import RouteDetail from '../app/routeexperience/RouteDetail.vue'
import { catalogueReturn } from '../app/routeexperience/catalogue-return'
import type { QueryInput, QueryOutput } from '../app/routeexperience/navigation-query'
import { listRoutes } from '../generated'
import type { RouteList, RouteSummary } from '../generated/types.gen'

vi.mock('../generated', () => ({
  listRoutes: vi.fn(),
  getRouteEvaluation: vi.fn(() => new Promise(() => {})),
}))

const mockedListRoutes = vi.mocked(listRoutes)

type ListResult = Awaited<ReturnType<typeof listRoutes>>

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
    origin: 'manual',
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

function fakeLocation(initial: QueryInput, position: number | null = 2) {
  const opened: string[] = []
  let current: QueryInput = initial
  const fullPath = () => {
    const search = new URLSearchParams(current as Record<string, string>).toString()
    return search === '' ? '/rutas/' : `/rutas/?${search}`
  }
  return {
    opened,
    location: {
      query: () => current,
      replace: (query: QueryOutput) => {
        current = query
      },
      entry: () => (position === null ? undefined : { position, fullPath: fullPath() }),
      open: (path: string) => {
        opened.push(path)
      },
    },
  }
}

type Fake = ReturnType<typeof fakeLocation>

let wrapper: VueWrapper | undefined

function mountCatalogue(fake: Fake) {
  wrapper = mount(RouteCatalogue, { props: { locale: 'gl', location: fake.location }, attachTo: document.body })
  return wrapper
}

const routeLink = (catalogue: VueWrapper, id: string) => catalogue.get(`a[data-route-link="${id}"]`)
const continuation = (catalogue: VueWrapper) => catalogue.find('button[data-catalogue-continue]')
const query = (call: number) => mockedListRoutes.mock.calls[call]![0]!.query

function click(catalogue: VueWrapper, id: string, init: MouseEventInit = {}) {
  const event = new MouseEvent('click', { bubbles: true, cancelable: true, button: 0, ...init })
  routeLink(catalogue, id).element.dispatchEvent(event)
  return event
}

async function explored(fake: Fake) {
  const settlements = deferredRequests()
  const catalogue = mountCatalogue(fake)
  settlements[0]!(page(['route-a', 'route-b'], 'cursor-2'))
  await flushPromises()
  settlements[1]!(page(['route-c'], 'cursor-3'))
  await flushPromises()
  settlements[2]!({ data: undefined, error: {} } as ListResult)
  await flushPromises()
  return { catalogue, settlements }
}

function leave(catalogue: VueWrapper) {
  catalogue.unmount()
  wrapper = undefined
}

beforeEach(() => {
  mockedListRoutes.mockReset()
  catalogueReturn.invalidate()
  ;(document.activeElement as HTMLElement | null)?.blur()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

describe('RouteCatalogue departure', () => {
  it('opens a followed route through the location and keeps its real href', async () => {
    const fake = fakeLocation({ maxDurationMinutes: '240' })
    const { catalogue } = await explored(fake)

    const event = click(catalogue, 'route-b')

    expect(event.defaultPrevented).toBe(true)
    expect(fake.opened).toEqual(['/rutas/route-b/'])
    expect(routeLink(catalogue, 'route-b').attributes('href')).toBe('/rutas/route-b/')
  })

  it.each([
    ['a control-click', { ctrlKey: true }],
    ['a command-click', { metaKey: true }],
    ['a shift-click', { shiftKey: true }],
    ['an alt-click', { altKey: true }],
    ['a middle click', { button: 1 }],
  ])('leaves %s to the browser and records no origin', async (_, init) => {
    const fake = fakeLocation({})
    const { catalogue } = await explored(fake)

    const event = click(catalogue, 'route-a', init)

    expect(event.defaultPrevented).toBe(false)
    expect(fake.opened).toEqual([])
    expect(catalogueReturn.restore({ position: 2, fullPath: '/rutas/' })).toBeUndefined()
  })
})

describe('RouteCatalogue return', () => {
  it('restores loaded routes, filters and retryable cursor without a request', async () => {
    const fake = fakeLocation({ maxDurationMinutes: '240' })
    const { catalogue } = await explored(fake)
    click(catalogue, 'route-b')
    leave(catalogue)
    mockedListRoutes.mockReset()

    const returned = mountCatalogue(fake)
    await flushPromises()

    expect(mockedListRoutes).not.toHaveBeenCalled()
    expect(returned.findAll('a[data-route-link]').map(link => link.text())).toEqual(['Ruta route-a', 'Ruta route-b', 'Ruta route-c'])
    expect((returned.get('select').element as HTMLSelectElement).value).toBe('240')
    expect(continuation(returned).text()).toBe(messages.gl.catalogue.retry)
  })

  it('continues a restored list with the applied filters and saved cursor', async () => {
    const fake = fakeLocation({ maxDurationMinutes: '240' })
    const { catalogue } = await explored(fake)
    click(catalogue, 'route-a')
    leave(catalogue)
    mockedListRoutes.mockReset()
    const settlements = deferredRequests()

    const returned = mountCatalogue(fake)
    await flushPromises()
    await continuation(returned).trigger('click')
    settlements[0]!(page(['route-d']))
    await flushPromises()

    expect(query(0)).toEqual({ limit: 100, bbox: undefined, maxDurationMinutes: 240, cursor: 'cursor-3' })
    expect(returned.findAll('a[data-route-link]')).toHaveLength(4)
  })

  it('returns keyboard focus to the followed link on page 2 when nothing else holds it', async () => {
    const fake = fakeLocation({})
    const settlements = deferredRequests()
    const catalogue = mountCatalogue(fake)
    settlements[0]!(page(Array.from({ length: 12 }, (_, idx) => `route-${idx + 1}`)))
    await flushPromises()
    await catalogue.get('button[aria-label="Páxina seguinte"]').trigger('click')
    click(catalogue, 'route-12')
    leave(catalogue)

    const returned = mountCatalogue(fake)
    await flushPromises()

    expect(document.activeElement).toBe(routeLink(returned, 'route-12').element)
  })

  it('leaves focus alone when the visitor already moved it', async () => {
    const fake = fakeLocation({})
    const { catalogue } = await explored(fake)
    click(catalogue, 'route-b')
    leave(catalogue)
    const elsewhere = document.createElement('button')
    document.body.append(elsewhere)
    elsewhere.focus()

    mountCatalogue(fake)
    await flushPromises()

    expect(document.activeElement).toBe(elsewhere)
    elsewhere.remove()
  })

  it('loads the first page for another history entry', async () => {
    const fake = fakeLocation({})
    const { catalogue } = await explored(fake)
    click(catalogue, 'route-a')
    leave(catalogue)
    mockedListRoutes.mockReset()
    deferredRequests()

    mountCatalogue(fakeLocation({}, 5))
    await flushPromises()

    expect(mockedListRoutes).toHaveBeenCalledTimes(1)
    expect(query(0)!.cursor).toBeUndefined()
  })

  it('records no origin when the router reports no history position', async () => {
    const fake = fakeLocation({}, null)
    const { catalogue } = await explored(fake)

    click(catalogue, 'route-a')

    expect(fake.opened).toEqual(['/rutas/route-a/'])
    expect(catalogueReturn.restore({ position: 2, fullPath: '/rutas/' })).toBeUndefined()
  })

  it('forgets the origin once new filters are applied', async () => {
    const fake = fakeLocation({})
    const { catalogue } = await explored(fake)
    click(catalogue, 'route-a')
    leave(catalogue)
    deferredRequests()
    const returned = mountCatalogue(fake)
    await flushPromises()

    await returned.get('select').setValue('120')

    expect(catalogueReturn.restore({ position: 2, fullPath: '/rutas/' })).toBeUndefined()
  })
})

function fakeReturn(returnPath: string | undefined) {
  const calls: string[] = []
  return {
    calls,
    navigation: {
      returnPath: () => returnPath,
      back: () => {
        calls.push('back')
      },
      open: (path: string) => {
        calls.push(`open ${path}`)
      },
    },
  }
}

const ROUTE_ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'

function mountDetail(locale: 'gl' | 'es', navigation?: ReturnType<typeof fakeReturn>['navigation']) {
  wrapper = mount(RouteDetail, { props: { locale, routeId: ROUTE_ID, navigation }, attachTo: document.body })
  return wrapper
}

const catalogueLink = (detail: VueWrapper) => detail.get('article > a')

function clickLink(detail: VueWrapper, init: MouseEventInit = {}) {
  const event = new MouseEvent('click', { bubbles: true, cancelable: true, button: 0, ...init })
  catalogueLink(detail).element.dispatchEvent(event)
  return event
}

describe('RouteDetail catalogue link', () => {
  it('shares the origin catalogue and goes back to it for a visit opened from it', async () => {
    const fake = fakeReturn('/rutas/?maxDurationMinutes=240')
    const detail = mountDetail('gl', fake.navigation)
    await flushPromises()

    expect(catalogueLink(detail).attributes('href')).toBe('/rutas/?maxDurationMinutes=240')
    expect(clickLink(detail).defaultPrevented).toBe(true)
    expect(fake.calls).toEqual(['back'])
  })

  it.each([
    ['gl', '/rutas/'],
    ['es', '/es/rutas/'],
  ] as const)('opens the initial %s catalogue from a detail entered directly', async (locale, path) => {
    const fake = fakeReturn(undefined)
    const detail = mountDetail(locale, fake.navigation)
    await flushPromises()

    expect(catalogueLink(detail).attributes('href')).toBe(path)
    expect(clickLink(detail).defaultPrevented).toBe(true)
    expect(fake.calls).toEqual([`open ${path}`])
  })

  it('leaves a modified click on the link to the browser', async () => {
    const fake = fakeReturn('/rutas/?maxDurationMinutes=240')
    const detail = mountDetail('gl', fake.navigation)
    await flushPromises()

    expect(clickLink(detail, { metaKey: true }).defaultPrevented).toBe(false)
    expect(fake.calls).toEqual([])
  })

  it('keeps an ordinary link without navigation', async () => {
    const detail = mountDetail('es')
    await flushPromises()

    expect(catalogueLink(detail).attributes('href')).toBe('/es/rutas/')
    expect(clickLink(detail).defaultPrevented).toBe(false)
  })
})
