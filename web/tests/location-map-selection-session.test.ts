import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Coordinate } from '../generated/types.gen'
import {
  LOCATION_MAP_READY_TIMEOUT_MS,
  LOCATION_MAP_SELECTION_DELAY_MS,
  openLocationMap,
  type LocationMapLibraryPort,
  type LocationMapPort,
  type LocationMarkerPort,
} from '../app/locationexperience/location-map'

// Minimal deterministic stand-ins: the import settles when a test says so,
// maps record jumps and replay listeners, markers record where they are shown.
class FakeMarker implements LocationMarkerPort {
  position: [number, number] | undefined
  shown = false
  removals = 0
  constructor(readonly element: HTMLElement) {}
  setLngLat(position: [number, number]) {
    this.position = position
    return this
  }
  addTo() {
    this.shown = true
    return this
  }
  remove() {
    this.removals += 1
    this.shown = false
  }
}

class FakeMap implements LocationMapPort {
  readonly listeners = new Map<string, Set<(event?: unknown) => void>>()
  readonly jumps: unknown[] = []
  removals = 0
  constructor(readonly center: [number, number]) {}
  on(type: string, listener: (event?: unknown) => void) {
    this.listeners.set(type, (this.listeners.get(type) ?? new Set()).add(listener))
  }
  off(type: string, listener: (event?: unknown) => void) {
    this.listeners.get(type)?.delete(listener)
  }
  emit(type: string, event?: unknown) {
    for (const listener of [...(this.listeners.get(type) ?? [])]) {
      listener(event)
    }
  }
  subscribedTypes() {
    return [...this.listeners].filter(([, set]) => set.size > 0).map(([type]) => type).sort()
  }
  jumpTo(view: unknown) {
    this.jumps.push(view)
  }
  getSource() {
    return undefined
  }
  remove() {
    this.removals += 1
  }
}

const confirmedElement = { role: 'confirmed' } as unknown as HTMLElement
const draftElement = { role: 'draft' } as unknown as HTMLElement
const santiago: Coordinate = { latitude: 42.88, longitude: -8.54 }
const lugo: Coordinate = { latitude: 43.01, longitude: -7.56 }

type Options = { point?: Coordinate, draft?: Coordinate, selecting?: boolean }

function open(options: Options = {}) {
  const maps: FakeMap[] = []
  const markers: FakeMarker[] = []
  let settle: ((library: LocationMapLibraryPort) => void) | undefined
  const library: LocationMapLibraryPort = {
    createMap(mapOptions) {
      const map = new FakeMap(mapOptions.center)
      maps.push(map)
      return map
    },
    createMarker({ element }) {
      const marker = new FakeMarker(element)
      markers.push(marker)
      return marker
    },
  }
  const callbacks = { ready: vi.fn(), failed: vi.fn(), ...(options.selecting === false ? {} : { prepared: vi.fn() }) }
  const session = openLocationMap(
    {
      container: {} as HTMLElement,
      styleUrl: 'https://tiles.example/style.json',
      uiStrings: {},
      markerElement: confirmedElement,
      draftMarkerElement: draftElement,
      point: options.point,
      draft: options.draft,
    },
    callbacks,
    () => new Promise<LocationMapLibraryPort>((resolve) => {
      settle = resolve
    }),
  )
  const shown = (element: HTMLElement) => {
    const marker = markers.find((candidate) => candidate.element === element)
    return marker?.shown ? marker.position : undefined
  }
  return {
    session,
    callbacks,
    maps,
    markers,
    map: () => maps[0]!,
    confirmed: () => shown(confirmedElement),
    draft: () => shown(draftElement),
    async load() {
      settle!(library)
      await Promise.resolve()
      await Promise.resolve()
    },
    async ready() {
      await this.load()
      this.map().emit('style.load')
      this.map().emit('render')
    },
  }
}

function click(lng: unknown, lat: unknown) {
  return { lngLat: { lng, lat } }
}

// A map event raised by a visitor's gesture, which MapLibre tags with the DOM event.
function gesture(lng: unknown, lat: unknown) {
  return { ...click(lng, lat), originalEvent: new Event('pointer') }
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('openLocationMap selection authority', () => {
  it('subscribes to no click without a preparation callback', async () => {
    const harness = open({ selecting: false })
    await harness.ready()
    expect(harness.map().subscribedTypes()).toEqual(['error', 'render', 'style.load', 'webglcontextlost'])
  })

  it('subscribes to clicks and zoom starts only to recognise a preparation', async () => {
    const harness = open()
    await harness.ready()
    expect(harness.map().subscribedTypes()).toEqual(['click', 'dblclick', 'error', 'render', 'style.load', 'webglcontextlost', 'zoomstart'])
  })

  it('prepares the clicked coordinate once the double-click interval passes', async () => {
    const harness = open({ point: santiago })
    await harness.ready()
    harness.map().emit('click', click(-7.56, 43.01))
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS - 1)
    expect(harness.callbacks.prepared).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(harness.callbacks.prepared).toHaveBeenCalledExactlyOnceWith(lugo)
  })

  it('neither moves the camera nor marks anything when it prepares', async () => {
    const harness = open({ point: santiago })
    await harness.ready()
    harness.map().emit('click', click(-7.56, 43.01))
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    expect(harness.map().jumps).toEqual([])
    expect(harness.draft()).toBeUndefined()
    expect(harness.confirmed()).toEqual([-8.54, 42.88])
  })

  it('prepares separate clicks spaced beyond the interval each time', async () => {
    const harness = open()
    await harness.ready()
    harness.map().emit('click', click(-8.54, 42.88))
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    harness.map().emit('click', click(-7.56, 43.01))
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    expect(harness.callbacks.prepared.mock.calls).toEqual([[santiago], [lugo]])
  })

  it.each([
    ['styled', async (harness: ReturnType<typeof open>) => {
      await harness.load()
      harness.map().emit('style.load')
    }],
    ['created', async (harness: ReturnType<typeof open>) => harness.load()],
  ] as const)('ignores clicks on a %s map that is not ready yet', async (_, reach) => {
    const harness = open()
    await reach(harness)
    harness.map().emit('click', click(-7.56, 43.01))
    harness.map().emit('render')
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    expect(harness.callbacks.prepared).not.toHaveBeenCalled()
  })
})

describe('openLocationMap selection gestures', () => {
  it.each([
    ['two clicks', ['click', 'click']],
    ['two clicks and a double click', ['click', 'click', 'dblclick']],
    ['a triple click', ['click', 'click', 'dblclick', 'click']],
    ['a lone double click', ['dblclick']],
    // MapLibre prevents the second tap's synthetic click when starting tap zoom.
    ['a double tap starting zoom without a second click', ['click', 'zoomstart']],
    ['a click then a double click', ['click', 'dblclick']],
  ] as const)('prepares nothing for %s within the interval', async (_, sequence) => {
    const harness = open()
    await harness.ready()
    for (const type of sequence) {
      harness.map().emit(type, gesture(-7.56, 43.01))
      vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS - 1)
    }
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    expect(harness.callbacks.prepared).not.toHaveBeenCalled()
    expect(vi.getTimerCount()).toBe(0)
  })

  // A confirmed point moves the view with `jumpTo`, whose zoomstart carries no DOM event.
  it('prepares a click right after a zoom the page started rather than the visitor', async () => {
    const harness = open()
    await harness.ready()
    harness.map().emit('zoomstart', {})
    harness.map().emit('click', click(-7.56, 43.01))
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    expect(harness.callbacks.prepared.mock.calls).toEqual([[lugo]])
  })

  it('prepares again once the interval after a double click has passed', async () => {
    const harness = open()
    await harness.ready()
    harness.map().emit('click', click(-8.54, 42.88))
    harness.map().emit('click', click(-8.54, 42.88))
    harness.map().emit('dblclick', click(-8.54, 42.88))
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    harness.map().emit('click', click(-7.56, 43.01))
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    expect(harness.callbacks.prepared.mock.calls).toEqual([[lugo]])
  })
})

describe('openLocationMap selection coordinates', () => {
  it.each([
    ['no event', undefined],
    ['no position', {}],
    ['a null position', { lngLat: null }],
    ['text axes', click('-7.56', '43.01')],
    ['a non-finite longitude', click(Number.POSITIVE_INFINITY, 43.01)],
    ['a missing latitude', click(-7.56, Number.NaN)],
    ['a latitude beyond the pole', click(-7.56, 90.0001)],
    ['a latitude below the pole', click(-7.56, -91)],
  ] as const)('ignores %s, leaving the pending interval untouched', async (_, event) => {
    const harness = open()
    await harness.ready()
    harness.map().emit('click', event)
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    expect(harness.callbacks.prepared).not.toHaveBeenCalled()
  })

  it.each([
    ['both range ends', click(180, 90), { latitude: 90, longitude: 180 }],
    ['the other range ends', click(-180, -90), { latitude: -90, longitude: -180 }],
    ['an eastern world copy', click(351.5, 42.5), { latitude: 42.5, longitude: -8.5 }],
    ['a western world copy', click(-190, 42.5), { latitude: 42.5, longitude: 170 }],
    ['several world copies', click(711.5, 42.5), { latitude: 42.5, longitude: -8.5 }],
    ['a large finite eastern copy', click(1e20, 42.5), { latitude: 42.5, longitude: -80 }],
    ['the largest finite eastern copy', click(Number.MAX_VALUE, 42.5), { latitude: 42.5, longitude: 128 }],
    ['the largest finite western copy', click(-Number.MAX_VALUE, 42.5), { latitude: 42.5, longitude: -128 }],
    ['a sub-precision value', click(1e-20, -1e-20), { latitude: 0, longitude: 0 }],
  ] as const)('admits %s as an equivalent WGS 84 coordinate', async (_, event, expected) => {
    const harness = open()
    await harness.ready()
    harness.map().emit('click', event)
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    expect(harness.callbacks.prepared).toHaveBeenCalledExactlyOnceWith(expected)
  })

  it('keeps at most fifteen decimals without swapping axes or snapping', async () => {
    const harness = open()
    await harness.ready()
    harness.map().emit('click', click(-8.123456789012345678, 42.987654321098765432))
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    const [prepared] = harness.callbacks.prepared.mock.calls[0]! as [Coordinate]
    expect(prepared.latitude).toBeCloseTo(42.987654321098765, 14)
    expect(prepared.longitude).toBeCloseTo(-8.123456789012346, 14)
    for (const value of [prepared.latitude, prepared.longitude]) {
      expect(String(value)).toMatch(/^-?\d{1,3}(\.\d{1,15})?$/)
    }
  })
})

describe('openLocationMap selection revocation', () => {
  it.each([
    ['disposal', (harness: ReturnType<typeof open>) => harness.session.dispose()],
    ['a lost context', (harness: ReturnType<typeof open>) => harness.map().emit('webglcontextlost')],
    ['a resource failure', (harness: ReturnType<typeof open>) => harness.map().emit('error', { sourceId: 'base' })],
  ] as const)('drops a pending preparation on %s and clears its timer', async (_, revoke) => {
    const harness = open()
    await harness.ready()
    const map = harness.map()
    const [clickListener] = map.listeners.get('click')!
    const [zoomListener] = map.listeners.get('zoomstart')!
    map.emit('click', click(-7.56, 43.01))
    revoke(harness)
    clickListener!(click(-7.56, 43.01))
    zoomListener!()
    expect(vi.getTimerCount()).toBe(0)
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    expect(harness.callbacks.prepared).not.toHaveBeenCalled()
    expect(map.subscribedTypes()).toEqual([])
  })

  it('leaves no timer once a preparation is reported', async () => {
    const harness = open()
    await harness.ready()
    harness.map().emit('click', click(-7.56, 43.01))
    vi.advanceTimersByTime(LOCATION_MAP_SELECTION_DELAY_MS)
    expect(vi.getTimerCount()).toBe(0)
  })
})

describe('openLocationMap draft marker', () => {
  it('marks the latest draft set while the library imports, centring on the confirmed point', async () => {
    const harness = open({ point: santiago, draft: santiago })
    harness.session.updateDraft(undefined)
    harness.session.updateDraft(lugo)
    await harness.load()
    expect(harness.map().center).toEqual([-8.54, 42.88])
    expect(harness.confirmed()).toEqual([-8.54, 42.88])
    expect(harness.draft()).toEqual([-7.56, 43.01])
  })

  it('starts over Galicia with only the draft when no point is confirmed', async () => {
    const harness = open({ draft: lugo })
    await harness.load()
    expect(harness.map().center).toEqual([-8.0, 42.8])
    expect(harness.confirmed()).toBeUndefined()
    expect(harness.draft()).toEqual([-7.56, 43.01])
  })

  it('follows draft changes without moving the camera', async () => {
    const harness = open({ point: santiago })
    await harness.ready()
    harness.session.updateDraft(lugo)
    expect(harness.draft()).toEqual([-7.56, 43.01])
    harness.session.updateDraft({ latitude: 42.88, longitude: -8.54 })
    expect(harness.draft()).toBeUndefined()
    harness.session.updateDraft({ latitude: 43.3, longitude: -8.4 })
    harness.session.updateDraft(undefined)
    expect(harness.draft()).toBeUndefined()
    expect(harness.confirmed()).toEqual([-8.54, 42.88])
    expect(harness.map().jumps).toEqual([])
  })

  it('collapses both markers when the confirmed point reaches the draft', async () => {
    const harness = open({ point: santiago, draft: lugo })
    await harness.ready()
    harness.session.update(lugo)
    expect(harness.confirmed()).toEqual([-7.56, 43.01])
    expect(harness.draft()).toBeUndefined()
    expect(harness.map().jumps).toHaveLength(1)
  })

  it('keeps the draft when the confirmed point is withdrawn', async () => {
    const harness = open({ point: santiago, draft: lugo })
    await harness.ready()
    harness.session.update(undefined)
    expect(harness.confirmed()).toBeUndefined()
    expect(harness.draft()).toEqual([-7.56, 43.01])
  })

  it('removes both markers once on disposal and ignores later drafts', async () => {
    const harness = open({ point: santiago, draft: lugo })
    await harness.ready()
    harness.session.dispose()
    harness.session.updateDraft({ latitude: 43.3, longitude: -8.4 })
    expect(harness.markers.map((marker) => [marker.shown, marker.removals])).toEqual([[false, 1], [false, 1]])
    expect(vi.getTimerCount()).toBe(0)
  })

  it('creates no marker after the session fails before the import settles', async () => {
    const harness = open({ point: santiago, draft: lugo })
    vi.advanceTimersByTime(LOCATION_MAP_READY_TIMEOUT_MS)
    harness.session.updateDraft(santiago)
    await harness.load()
    expect(harness.maps).toEqual([])
    expect(harness.markers).toEqual([])
  })
})
