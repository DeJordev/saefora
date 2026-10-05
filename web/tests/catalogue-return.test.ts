import { describe, expect, it } from 'vitest'

import { createCatalogueReturn, type CatalogueDeparture } from '../app/routeexperience/catalogue-return'
import type { RouteSummary } from '../generated/types.gen'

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

const CATALOGUE = { position: 3, fullPath: '/rutas/?maxDurationMinutes=240' }
const DETAIL_PATH = '/rutas/route-b/'

function departure(overrides: Partial<CatalogueDeparture> = {}): CatalogueDeparture {
  return {
    catalogue: CATALOGUE,
    detailPath: DETAIL_PATH,
    originRouteId: 'route-b',
    filters: { maxDurationMinutes: 240 },
    routes: [summary('route-a'), summary('route-b')],
    nextCursor: 'cursor-3',
    append: 'idle',
    ...overrides,
  }
}

describe('createCatalogueReturn', () => {
  it('restores the snapshot when the same catalogue history entry returns', () => {
    const store = createCatalogueReturn()
    store.depart(departure())

    expect(store.restore(CATALOGUE)).toEqual({
      filters: { maxDurationMinutes: 240 },
      routes: [summary('route-a'), summary('route-b')],
      nextCursor: 'cursor-3',
      append: 'idle',
      originRouteId: 'route-b',
    })
  })

  it('keeps the origin across repeated returns to the same entry', () => {
    const store = createCatalogueReturn()
    store.depart(departure())

    store.restore(CATALOGUE)

    expect(store.restore(CATALOGUE)).toBeDefined()
  })

  it.each([
    ['another history position', { position: 4, fullPath: CATALOGUE.fullPath }],
    ['other filters', { position: 3, fullPath: '/rutas/?maxDurationMinutes=120' }],
    ['the other locale', { position: 3, fullPath: '/es/rutas/?maxDurationMinutes=240' }],
  ])('restores nothing for %s', (_, entry) => {
    const store = createCatalogueReturn()
    store.depart(departure())

    expect(store.restore(entry)).toBeUndefined()
  })

  it('restores nothing without a departure, as after a reload or in a new tab', () => {
    expect(createCatalogueReturn().restore(CATALOGUE)).toBeUndefined()
  })

  it('retains a single origin: a later departure replaces the earlier one', () => {
    const store = createCatalogueReturn()
    store.depart(departure())
    const later = { position: 5, fullPath: '/es/rutas/' }

    store.depart(departure({ catalogue: later, detailPath: '/es/rutas/route-a/', originRouteId: 'route-a' }))

    expect(store.restore(CATALOGUE)).toBeUndefined()
    expect(store.restore(later)?.originRouteId).toBe('route-a')
  })

  it('forgets the origin when invalidated', () => {
    const store = createCatalogueReturn()
    store.depart(departure())

    store.invalidate()

    expect(store.restore(CATALOGUE)).toBeUndefined()
    expect(store.returnPath({ position: 4, path: DETAIL_PATH })).toBeUndefined()
  })

  it('returns only the detail visit opened right after the origin entry to it', () => {
    const store = createCatalogueReturn()
    store.depart(departure())

    expect(store.returnPath({ position: 4, path: DETAIL_PATH })).toBe(CATALOGUE.fullPath)
    expect(store.returnPath({ position: 5, path: DETAIL_PATH })).toBeUndefined()
    expect(store.returnPath({ position: 7, path: DETAIL_PATH })).toBeUndefined()
    expect(store.returnPath({ position: 4, path: '/rutas/route-c/' })).toBeUndefined()
  })

  it('normalizes an interrupted continuation to an idle, retryable one with the same cursor', () => {
    const store = createCatalogueReturn()
    store.depart(departure({ append: 'loading' }))

    expect(store.restore(CATALOGUE)).toMatchObject({ append: 'idle', nextCursor: 'cursor-3' })
  })

  it.each(['error', 'end'] as const)('keeps a settled %s continuation', (append) => {
    const store = createCatalogueReturn()
    store.depart(departure({ append, nextCursor: append === 'end' ? undefined : 'cursor-3' }))

    expect(store.restore(CATALOGUE)?.append).toBe(append)
  })

  it('copies the loaded routes so later list changes cannot alter the snapshot', () => {
    const store = createCatalogueReturn()
    const routes = [summary('route-a'), summary('route-b')]
    store.depart(departure({ routes }))

    routes.push(summary('route-c'))

    expect(store.restore(CATALOGUE)?.routes.map((route) => route.id)).toEqual(['route-a', 'route-b'])
  })

  it('records no origin for a departure without loaded routes', () => {
    const store = createCatalogueReturn()

    store.depart(departure({ routes: [] }))

    expect(store.restore(CATALOGUE)).toBeUndefined()
  })

  it('keeps an activated map view and the selected route as plain values', () => {
    const store = createCatalogueReturn()
    const center: [number, number] = [-8.4, 42.7]
    store.depart(departure({ mapView: { center, zoom: 11, pendingArea: true }, selectedRouteId: 'route-a' }))

    center[0] = 0

    expect(store.restore(CATALOGUE)).toMatchObject({ mapView: { center: [-8.4, 42.7], zoom: 11, pendingArea: true }, selectedRouteId: 'route-a' })
  })

  it('keeps no map view or selection when the map was not activated or nothing was selected', () => {
    const store = createCatalogueReturn()
    store.depart(departure())

    const snapshot = store.restore(CATALOGUE)
    expect(snapshot?.mapView).toBeUndefined()
    expect(snapshot?.selectedRouteId).toBeUndefined()
  })

  it.each([
    ['a nonfinite centre', { center: [Number.NaN, 42.7] as [number, number], zoom: 11 }],
    ['an infinite zoom', { center: [-8.4, 42.7] as [number, number], zoom: Infinity }],
  ])('drops a map view with %s', (_, mapView) => {
    const store = createCatalogueReturn()
    store.depart(departure({ mapView }))

    expect(store.restore(CATALOGUE)?.mapView).toBeUndefined()
  })

  it('drops a selection that is not a loaded route', () => {
    const store = createCatalogueReturn()
    store.depart(departure({ selectedRouteId: 'route-z' }))

    expect(store.restore(CATALOGUE)?.selectedRouteId).toBeUndefined()
  })
})
