/**
 * A deterministic stand-in for the lazily loaded MapLibre library: maps record
 * what a session asks of them, tests emit their events, and the import
 * settles only when a test says so.
 */
import { vi } from 'vitest'

import type { MapLibraryPort, MapPort, RouteMapOptions } from '../../app/routeexperience/route-map'

/** A map that records what the adapter asks of it and lets tests emit events. */
export class FakeMap implements MapPort {
  readonly listeners = new Map<string, Set<(event?: unknown) => void>>()
  readonly sources: Array<{ id: string; source: unknown }> = []
  readonly layers: Array<Record<string, unknown>> = []
  readonly fits: Array<{ bounds: unknown; options: unknown }> = []
  /** Source types of the loaded style, by source id. */
  styleSources: Record<string, string> = {}
  /** Added sources whose data has not loaded yet. */
  readonly pendingSources = new Set<string>()
  removals = 0

  constructor(readonly options: RouteMapOptions) {}

  on(type: string, listener: (event?: unknown) => void) {
    const set = this.listeners.get(type) ?? new Set()
    set.add(listener)
    this.listeners.set(type, set)
  }

  off(type: string, listener: (event?: unknown) => void) {
    this.listeners.get(type)?.delete(listener)
  }

  emit(type: string, event?: unknown) {
    for (const listener of [...(this.listeners.get(type) ?? [])]) {
      listener(event)
    }
  }

  subscriptionCount() {
    return [...this.listeners.values()].reduce((total, set) => total + set.size, 0)
  }

  addSource(id: string, source: unknown) {
    this.sources.push({ id, source })
  }

  addLayer(layer: Record<string, unknown>) {
    this.layers.push(layer)
  }

  fitBounds(bounds: unknown, options: unknown) {
    this.fits.push({ bounds, options })
  }

  getSource(id: string) {
    const type = this.styleSources[id] ?? (this.sources.some((source) => source.id === id) ? 'geojson' : undefined)
    return type ? { type } : undefined
  }

  isSourceLoaded(id: string) {
    return this.sources.some((source) => source.id === id) && !this.pendingSources.has(id)
  }

  remove() {
    this.removals += 1
  }
}

/** A library whose import a test settles, and the maps it created. */
export type FakeMapLibrary = {
  library: MapLibraryPort
  maps: FakeMap[]
  load: () => Promise<MapLibraryPort>
  resolve(): Promise<void>
  reject(): Promise<void>
}

/** Creates a pending library import; `createThrows` simulates a map that cannot start. */
export function deferredLibrary(options: { createThrows?: boolean } = {}): FakeMapLibrary {
  const maps: FakeMap[] = []
  const library: MapLibraryPort = {
    createMap(mapOptions) {
      if (options.createThrows) {
        throw new Error('WebGL unavailable')
      }
      const map = new FakeMap(mapOptions)
      maps.push(map)
      return map
    },
  }
  let settle: { resolve: (value: MapLibraryPort) => void; reject: (reason: unknown) => void } | undefined
  const load = vi.fn(
    () =>
      new Promise<MapLibraryPort>((resolve, reject) => {
        settle = { resolve, reject }
      }),
  )
  return {
    library,
    maps,
    load,
    async resolve() {
      settle?.resolve(library)
      await flush()
    },
    async reject() {
      settle?.reject(new Error('chunk failed'))
      await flush()
    },
  }
}

/** Lets an import settlement and its continuations run. */
export async function flush() {
  await Promise.resolve()
  await Promise.resolve()
  await Promise.resolve()
}

/** Drives a created map through style load and first render. */
export function render(map: FakeMap) {
  map.emit('style.load')
  map.emit('render')
}
