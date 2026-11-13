import { describe, expect, it } from 'vitest'

import type { Coordinate } from '../generated/types.gen'
import { openLocationMarkerPair, type LocationMarkerPort } from '../app/locationexperience/location-map-markers'

type Host = { name: string }

class FakeMarker implements LocationMarkerPort<Host> {
  position: [number, number] | undefined
  shownOn: Host | undefined
  removals = 0
  constructor(readonly element: HTMLElement) {}
  setLngLat(position: [number, number]) {
    this.position = position
    return this
  }
  addTo(host: Host) {
    this.shownOn = host
    return this
  }
  remove() {
    this.removals += 1
    this.shownOn = undefined
  }
}

const confirmedElement = { role: 'confirmed' } as unknown as HTMLElement
const draftElement = { role: 'draft' } as unknown as HTMLElement
const santiago: Coordinate = { latitude: 42.88, longitude: -8.54 }
const lugo: Coordinate = { latitude: 43.01, longitude: -7.56 }

function pair(options: { draftElement?: HTMLElement } = { draftElement }) {
  const host: Host = { name: 'map' }
  const created: FakeMarker[] = []
  const markers = openLocationMarkerPair(host, { confirmed: confirmedElement, draft: options.draftElement }, (element) => {
    const marker = new FakeMarker(element)
    created.push(marker)
    return marker
  })
  const shown = (element: HTMLElement) => {
    const marker = created.find((candidate) => candidate.element === element)
    return marker?.shownOn === host ? marker.position : undefined
  }
  return {
    markers,
    created,
    confirmed: () => shown(confirmedElement),
    draft: () => shown(draftElement),
  }
}

describe('openLocationMarkerPair roles', () => {
  it('creates nothing while neither point exists', () => {
    const { markers, created } = pair()
    markers.show(undefined, undefined)
    expect(created).toEqual([])
  })

  it('shows only the confirmed point when there is no draft', () => {
    const { markers, confirmed, draft } = pair()
    markers.show(santiago, undefined)
    expect(confirmed()).toEqual([-8.54, 42.88])
    expect(draft()).toBeUndefined()
  })

  it('shows only the draft when no point is confirmed', () => {
    const { markers, confirmed, draft } = pair()
    markers.show(undefined, lugo)
    expect(confirmed()).toBeUndefined()
    expect(draft()).toEqual([-7.56, 43.01])
  })

  it('shows both roles at their own positions when they differ', () => {
    const { markers, confirmed, draft } = pair()
    markers.show(santiago, lugo)
    expect(confirmed()).toEqual([-8.54, 42.88])
    expect(draft()).toEqual([-7.56, 43.01])
  })

  it('shows one confirmed marker when the draft equals the confirmed values', () => {
    const { markers, confirmed, draft } = pair()
    markers.show(santiago, lugo)
    markers.show(santiago, { latitude: 42.88, longitude: -8.54 })
    expect(confirmed()).toEqual([-8.54, 42.88])
    expect(draft()).toBeUndefined()
  })

  it('removes only the draft when the draft disappears', () => {
    const { markers, confirmed, draft } = pair()
    markers.show(santiago, lugo)
    markers.show(santiago, undefined)
    expect(confirmed()).toEqual([-8.54, 42.88])
    expect(draft()).toBeUndefined()
  })

  it('keeps the draft when the confirmed point disappears', () => {
    const { markers, confirmed, draft } = pair()
    markers.show(santiago, lugo)
    markers.show(undefined, lugo)
    expect(confirmed()).toBeUndefined()
    expect(draft()).toEqual([-7.56, 43.01])
  })

  it('reuses one marker per role across hiding and showing', () => {
    const { markers, created, draft } = pair()
    markers.show(santiago, lugo)
    markers.show(santiago, undefined)
    markers.show(santiago, { latitude: 43.3, longitude: -8.4 })
    expect(created).toHaveLength(2)
    expect(draft()).toEqual([-8.4, 43.3])
  })

  it('never shows a draft when no draft element was supplied', () => {
    const { markers, created, confirmed } = pair({ draftElement: undefined })
    markers.show(undefined, lugo)
    markers.show(santiago, lugo)
    expect(created.map((marker) => marker.element)).toEqual([confirmedElement])
    expect(confirmed()).toEqual([-8.54, 42.88])
  })
})

describe('openLocationMarkerPair removal', () => {
  it('removes both roles once and ignores later removals and shows', () => {
    const { markers, created, confirmed, draft } = pair()
    markers.show(santiago, lugo)
    markers.remove()
    markers.remove()
    markers.show(lugo, santiago)
    expect(confirmed()).toBeUndefined()
    expect(draft()).toBeUndefined()
    expect(created).toHaveLength(2)
    expect(created.map((marker) => marker.removals)).toEqual([1, 1])
  })

  it('creates nothing after removal', () => {
    const { markers, created } = pair()
    markers.remove()
    markers.show(santiago, lugo)
    expect(created).toEqual([])
  })
})
