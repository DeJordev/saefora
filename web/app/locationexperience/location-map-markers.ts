/**
 * The two marker roles of the location map: the confirmed consultation point
 * and the pending draft coordinate. A pair decides which roles are visible;
 * it never moves the camera, reads input or listens to the map.
 *
 * The confirmed marker shows while a point is confirmed. The draft marker
 * shows while a draft exists, a draft element was supplied and the draft's
 * values differ from the confirmed point, so equal values show one confirmed
 * marker instead of two coincident meanings. Each role creates its marker at
 * most once, on first need, and reuses it. Removal is final and idempotent.
 */
import type { Coordinate } from '../../generated/types.gen'

/** The part of a MapLibre marker a pair drives, shown on a `Host` map. */
export type LocationMarkerPort<Host> = {
  setLngLat(position: [number, number]): LocationMarkerPort<Host>
  addTo(host: Host): LocationMarkerPort<Host>
  remove(): void
}

/** Noninteractive elements for each role; without a draft element no draft shows. */
export type LocationMarkerElements = {
  confirmed: HTMLElement
  draft?: HTMLElement
}

/** The visible markers of one map. */
export type LocationMarkerPair = {
  /** Shows each role for the given points; ignored after removal. */
  show(confirmed: Coordinate | undefined, draft: Coordinate | undefined): void
  /** Removes both markers from the map. */
  remove(): void
}

/** Opens the marker pair of `host`, creating markers through `create`. */
export function openLocationMarkerPair<Host>(
  host: Host,
  elements: LocationMarkerElements,
  create: (element: HTMLElement) => LocationMarkerPort<Host>,
): LocationMarkerPair {
  let removed = false
  const confirmed = markerRole(host, elements.confirmed, create)
  const draft = elements.draft === undefined ? undefined : markerRole(host, elements.draft, create)

  return {
    show(confirmedPoint, draftPoint) {
      if (removed) {
        return
      }
      confirmed.place(confirmedPoint)
      draft?.place(sameCoordinate(confirmedPoint, draftPoint) ? undefined : draftPoint)
    },
    remove() {
      if (removed) {
        return
      }
      removed = true
      confirmed.place(undefined)
      draft?.place(undefined)
    },
  }
}

/** Whether two optional coordinates carry the same values; two absent ones are the same. */
export function sameCoordinate(a: Coordinate | undefined, b: Coordinate | undefined): boolean {
  return a?.latitude === b?.latitude && a?.longitude === b?.longitude
}

function markerRole<Host>(host: Host, element: HTMLElement, create: (element: HTMLElement) => LocationMarkerPort<Host>) {
  let marker: LocationMarkerPort<Host> | undefined
  let shown = false
  return {
    place(point: Coordinate | undefined) {
      if (point === undefined) {
        if (shown) {
          marker?.remove()
          shown = false
        }
        return
      }
      marker ??= create(element)
      marker.setLngLat([point.longitude, point.latitude]).addTo(host)
      shown = true
    },
  }
}
