import { MercatorCoordinate } from 'maplibre-gl'
import { describe, expect, it } from 'vitest'

import {
  degreesPerPixel,
  pinchFrames,
  pointAt,
  sameBox,
  screenOf,
  viewFromAnchors,
  withinPixels,
  worldPixel,
} from './support/location-map-input'

// Independent anchors: Web Mercator over a 512-pixel world at zoom 0.
const WORLD = 512
// The Mercator ordinate of latitude 45°: 256·(1 − asinh(1)/π).
const Y_AT_45 = 184.17921890058494
// The latitude whose ordinate is the top edge of the square world.
const MAX_LATITUDE = 85.0511287798066
const CANVAS = { width: 375, height: 600 }
const GALICIA = { center: { latitude: 42.8, longitude: -8 }, zoom: 6.5 }
const CONFIRMED = { center: { latitude: 43.0121, longitude: -7.5558 }, zoom: 12 }

describe('worldPixel', () => {
  it('places the equator and the meridians on the square world at zoom 0', () => {
    expect(worldPixel({ latitude: 0, longitude: 0 }, 0)).toEqual({ x: 256, y: 256 })
    expect(worldPixel({ latitude: 0, longitude: -180 }, 0).x).toBe(0)
    expect(worldPixel({ latitude: 0, longitude: 180 }, 0).x).toBe(WORLD)
  })

  it('grows downwards towards the south and reaches the edges at the Mercator limit', () => {
    expect(worldPixel({ latitude: 45, longitude: 0 }, 0).y).toBeCloseTo(Y_AT_45, 9)
    expect(worldPixel({ latitude: MAX_LATITUDE, longitude: 0 }, 0).y).toBeCloseTo(0, 6)
    expect(worldPixel({ latitude: -MAX_LATITUDE, longitude: 0 }, 0).y).toBeCloseTo(WORLD, 6)
  })

  it('doubles with each zoom level, fractional levels included', () => {
    expect(worldPixel({ latitude: 0, longitude: 180 }, 1).x).toBe(2 * WORLD)
    expect(worldPixel({ latitude: 0, longitude: 180 }, 6.5).x).toBeCloseTo(WORLD * 2 ** 6.5, 9)
  })

  it('agrees with the renderer’s own Mercator coordinate over Galicia', () => {
    const renderer = MercatorCoordinate.fromLngLat([-7.5558, 43.0121])

    const world = worldPixel({ latitude: 43.0121, longitude: -7.5558 }, 0)

    expect(world.x).toBeCloseTo(renderer.x * WORLD, 9)
    expect(world.y).toBeCloseTo(renderer.y * WORLD, 9)
  })
})

describe('screenOf and pointAt', () => {
  it('draws the view centre at the centre of the canvas', () => {
    expect(screenOf(CONFIRMED, CANVAS, CONFIRMED.center)).toEqual({ x: 187.5, y: 300 })
    const centre = pointAt(CONFIRMED, CANVAS, { x: 187.5, y: 300 })

    expect(centre.latitude).toBeCloseTo(CONFIRMED.center.latitude, 12)
    expect(centre.longitude).toBeCloseTo(CONFIRMED.center.longitude, 12)
  })

  it('keeps east to the right and north upwards, without swapping axes', () => {
    const east = screenOf(CONFIRMED, CANVAS, { latitude: 43.0121, longitude: -7.5 })
    const north = screenOf(CONFIRMED, CANVAS, { latitude: 43.05, longitude: -7.5558 })

    expect(east.x).toBeGreaterThan(187.5)
    expect(east.y).toBeCloseTo(300, 9)
    expect(north.y).toBeLessThan(300)
    expect(north.x).toBeCloseTo(187.5, 9)
  })

  it('moves one pixel east by one pixel of longitude and no latitude', () => {
    const moved = pointAt(CONFIRMED, CANVAS, { x: 188.5, y: 300 })

    expect(moved.longitude - CONFIRMED.center.longitude).toBeCloseTo(0.000171661376953125, 12)
    expect(moved.latitude).toBeCloseTo(CONFIRMED.center.latitude, 12)
  })

  it('returns a south-west point for a pixel below and left of the centre', () => {
    const moved = pointAt(GALICIA, CANVAS, { x: 87.5, y: 400 })

    expect(moved.longitude).toBeLessThan(-8)
    expect(moved.latitude).toBeLessThan(42.8)
  })

  it('inverts each other across the canvas', () => {
    for (const screen of [{ x: 0, y: 0 }, { x: 375, y: 600 }, { x: 12.25, y: 431.5 }]) {
      const back = screenOf(GALICIA, CANVAS, pointAt(GALICIA, CANVAS, screen))

      expect(back.x).toBeCloseTo(screen.x, 9)
      expect(back.y).toBeCloseTo(screen.y, 9)
    }
  })
})

describe('degreesPerPixel', () => {
  it('spans 360/512 degrees per pixel on both axes at the equator at zoom 0', () => {
    expect(degreesPerPixel(0, 0)).toEqual({ latitude: 0.703125, longitude: 0.703125 })
  })

  it('narrows latitude by the cosine of the latitude', () => {
    const tolerance = degreesPerPixel(60, 0)

    expect(tolerance.longitude).toBe(0.703125)
    expect(tolerance.latitude).toBeCloseTo(0.3515625, 12)
  })

  it('bounds the point a one-pixel rounding prepares at a confirmed view', () => {
    const tolerance = degreesPerPixel(CONFIRMED.center.latitude, CONFIRMED.zoom)
    const rounded = pointAt(CONFIRMED, CANVAS, { x: 188.5, y: 301 })

    // 360/(512·2¹²)·cos(43.0121°)
    expect(tolerance.latitude).toBeCloseTo(0.0001255204566645589, 15)
    expect(Math.abs(rounded.longitude - CONFIRMED.center.longitude)).toBeLessThanOrEqual(tolerance.longitude * (1 + 1e-9))
    expect(Math.abs(rounded.latitude - CONFIRMED.center.latitude)).toBeLessThanOrEqual(tolerance.latitude * (1 + 1e-3))
    expect(Math.abs(rounded.latitude - CONFIRMED.center.latitude)).toBeGreaterThan(tolerance.latitude * (1 - 1e-3))
  })
})

describe('viewFromAnchors', () => {
  it('recovers the centre and zoom from two observed geographic anchors', () => {
    for (const view of [GALICIA, CONFIRMED]) {
      const a = { latitude: view.center.latitude + 0.01, longitude: view.center.longitude - 0.02 }
      const b = { latitude: view.center.latitude - 0.015, longitude: view.center.longitude + 0.01 }

      const recovered = viewFromAnchors(CANVAS, { point: a, screen: screenOf(view, CANVAS, a) }, { point: b, screen: screenOf(view, CANVAS, b) })

      expect(recovered.zoom).toBeCloseTo(view.zoom, 9)
      expect(recovered.center.latitude).toBeCloseTo(view.center.latitude, 9)
      expect(recovered.center.longitude).toBeCloseTo(view.center.longitude, 9)
    }
  })

  it('reports a panned view when the anchors moved together', () => {
    const a = { latitude: 43.02, longitude: -7.57 }
    const b = { latitude: 43, longitude: -7.54 }
    const shift = (screen: { x: number, y: number }) => ({ x: screen.x - 100, y: screen.y + 50 })

    const recovered = viewFromAnchors(CANVAS,
      { point: a, screen: shift(screenOf(CONFIRMED, CANVAS, a)) },
      { point: b, screen: shift(screenOf(CONFIRMED, CANVAS, b)) })

    expect(recovered.zoom).toBeCloseTo(12, 9)
    expect(recovered.center.longitude).toBeGreaterThan(CONFIRMED.center.longitude)
    expect(recovered.center.latitude).toBeGreaterThan(CONFIRMED.center.latitude)
  })

  it('refuses anchors that coincide on the screen or on the ground', () => {
    const anchor = { point: CONFIRMED.center, screen: { x: 10, y: 10 } }

    expect(() => viewFromAnchors(CANVAS, anchor, { point: { latitude: 43, longitude: -7.5 }, screen: { x: 10, y: 10 } })).toThrow(/distinct/)
    expect(() => viewFromAnchors(CANVAS, anchor, { point: CONFIRMED.center, screen: { x: 40, y: 10 } })).toThrow(/distinct/)
  })
})

describe('withinPixels and sameBox', () => {
  it('accepts per-axis differences up to the tolerance and nothing beyond', () => {
    expect(withinPixels({ x: 10, y: 10 }, { x: 11, y: 9 }, 1)).toBe(true)
    expect(withinPixels({ x: 10, y: 10 }, { x: 11.01, y: 10 }, 1)).toBe(false)
    expect(withinPixels({ x: 10, y: 10 }, { x: 10, y: 8.9 }, 1)).toBe(false)
  })

  it('compares every edge of two boxes', () => {
    const box = { x: 1, y: 2, width: 30, height: 40 }

    expect(sameBox(box, { ...box })).toBe(true)
    expect(sameBox(box, { ...box, width: 30.5 })).toBe(false)
    expect(sameBox(box, { ...box, y: 2.5 })).toBe(false)
    expect(sameBox(box, null)).toBe(false)
  })
})

describe('pinchFrames', () => {
  it('moves two fingers symmetrically about a centre from one spread to another', () => {
    const frames = pinchFrames({ center: { x: 180, y: 300 }, from: 40, to: 120, steps: 4 })

    expect(frames).toHaveLength(5)
    expect(frames[0]).toEqual([{ id: 0, x: 160, y: 300 }, { id: 1, x: 200, y: 300 }])
    expect(frames[4]).toEqual([{ id: 0, x: 120, y: 300 }, { id: 1, x: 240, y: 300 }])
    for (const [left, right] of frames) {
      expect(left!.id).toBe(0)
      expect(right!.id).toBe(1)
      expect((left!.x + right!.x) / 2).toBe(180)
    }
  })

  it('pans the midpoint by the requested shift while keeping the spread', () => {
    const frames = pinchFrames({ center: { x: 180, y: 300 }, from: 60, to: 60, steps: 2, shift: { x: -40, y: 20 } })

    expect(frames[1]).toEqual([{ id: 0, x: 130, y: 310 }, { id: 1, x: 190, y: 310 }])
    expect(frames[2]).toEqual([{ id: 0, x: 110, y: 320 }, { id: 1, x: 170, y: 320 }])
  })

  it('refuses a gesture without movement steps or with fingers touching', () => {
    expect(() => pinchFrames({ center: { x: 0, y: 0 }, from: 40, to: 80, steps: 0 })).toThrow(/movement step/)
    expect(() => pinchFrames({ center: { x: 0, y: 0 }, from: 0, to: 80, steps: 2 })).toThrow(/spread/)
  })
})
