/**
 * Test-owned input and observation for the real location map canvas.
 *
 * The geometry is standard Web Mercator over MapLibre's 512-pixel world in
 * CSS pixels, with the view centre at the canvas centre and no rotation or
 * pitch, as the location map keeps it. It lets a browser test compute where a
 * known coordinate is drawn, which coordinate a click at a pixel prepares and
 * how far canvas pixel rounding can move it, without reading the map instance.
 *
 * Browser helpers only drive and observe the page: boxes are read until two
 * consecutive frames agree, and two-finger touch is genuine Chromium input
 * through a DevTools session that the calling test opens and closes.
 */
import type { BrowserContext, Locator, Page } from '@playwright/test'

import type { Coordinate } from '../../generated/types.gen'

/** A position in CSS pixels; screen positions are relative to the canvas. */
export type ScreenPoint = { x: number, y: number }

/** The canvas size in CSS pixels. */
export type CanvasSize = { width: number, height: number }

/** An unrotated map view: its centre coordinate and zoom. */
export type MapView = { center: Coordinate, zoom: number }

/** A known coordinate observed at a canvas position. */
export type MapAnchor = { point: Coordinate, screen: ScreenPoint }

/** A rectangle as Playwright reports bounding boxes. */
export type Box = { x: number, y: number, width: number, height: number }

/** One touch point of a gesture frame, in page CSS pixels. */
export type TouchPoint = ScreenPoint & { id: number }

const TILE_SIZE = 512
const RADIANS = Math.PI / 180

const worldSize = (zoom: number) => TILE_SIZE * 2 ** zoom

/** Where a coordinate lies on the whole Mercator world at a zoom; y grows southwards. */
export function worldPixel({ latitude, longitude }: Coordinate, zoom: number): ScreenPoint {
  const size = worldSize(zoom)
  const mercator = Math.log(Math.tan(Math.PI / 4 + (latitude * RADIANS) / 2))
  return { x: ((longitude + 180) / 360) * size, y: (0.5 - mercator / (2 * Math.PI)) * size }
}

function coordinateAt({ x, y }: ScreenPoint, zoom: number): Coordinate {
  const size = worldSize(zoom)
  const mercator = (0.5 - y / size) * 2 * Math.PI
  return { latitude: (2 * Math.atan(Math.exp(mercator)) - Math.PI / 2) / RADIANS, longitude: (x / size) * 360 - 180 }
}

/** Where the view draws a coordinate on a canvas. */
export function screenOf(view: MapView, canvas: CanvasSize, point: Coordinate): ScreenPoint {
  const centre = worldPixel(view.center, view.zoom)
  const world = worldPixel(point, view.zoom)
  return { x: canvas.width / 2 + world.x - centre.x, y: canvas.height / 2 + world.y - centre.y }
}

/** The unrounded coordinate the view draws at a canvas position. */
export function pointAt(view: MapView, canvas: CanvasSize, screen: ScreenPoint): Coordinate {
  const centre = worldPixel(view.center, view.zoom)
  return coordinateAt({ x: centre.x + screen.x - canvas.width / 2, y: centre.y + screen.y - canvas.height / 2 }, view.zoom)
}

/**
 * Degrees spanned by one CSS pixel near a latitude at a zoom: the tolerance a
 * one-pixel rounding of the click position allows on each axis.
 */
export function degreesPerPixel(latitude: number, zoom: number): Coordinate {
  const longitude = 360 / worldSize(zoom)
  return { latitude: longitude * Math.cos(latitude * RADIANS), longitude }
}

/**
 * The unrotated view that draws both anchors where they were observed. Throws
 * unless the anchors are distinct both on the ground and on the canvas.
 */
export function viewFromAnchors(canvas: CanvasSize, a: MapAnchor, b: MapAnchor): MapView {
  const worldA = worldPixel(a.point, 0)
  const worldB = worldPixel(b.point, 0)
  const ground = Math.hypot(worldB.x - worldA.x, worldB.y - worldA.y)
  const screen = Math.hypot(b.screen.x - a.screen.x, b.screen.y - a.screen.y)
  if (ground === 0 || screen === 0) {
    throw new Error('view anchors must be distinct on the ground and on the canvas')
  }
  const zoom = Math.log2(screen / ground)
  const scale = 2 ** zoom
  const centre = {
    x: worldA.x * scale + canvas.width / 2 - a.screen.x,
    y: worldA.y * scale + canvas.height / 2 - a.screen.y,
  }
  return { center: coordinateAt(centre, zoom), zoom }
}

/** Whether two positions differ by at most `tolerance` pixels on each axis. */
export function withinPixels(a: ScreenPoint, b: ScreenPoint, tolerance: number): boolean {
  return Math.abs(a.x - b.x) <= tolerance && Math.abs(a.y - b.y) <= tolerance
}

/** Whether two bounding boxes are the same rectangle; a missing box never is. */
export function sameBox(a: Box | null, b: Box | null): boolean {
  return a !== null && b !== null && a.x === b.x && a.y === b.y && a.width === b.width && a.height === b.height
}

/** A horizontal two-finger gesture: spread from/to in pixels, with an optional pan of its midpoint. */
export type PinchGesture = { center: ScreenPoint, from: number, to: number, steps: number, shift?: ScreenPoint }

/**
 * The touch frames of a gesture: the starting frame then one per step, each
 * with finger 0 left and finger 1 right of the moving midpoint.
 */
export function pinchFrames({ center, from, to, steps, shift = { x: 0, y: 0 } }: PinchGesture): TouchPoint[][] {
  if (!Number.isInteger(steps) || steps < 1) {
    throw new Error('a gesture needs at least one movement step')
  }
  if (from <= 0 || to <= 0) {
    throw new Error('a gesture needs a positive finger spread')
  }
  return Array.from({ length: steps + 1 }, (_, step) => {
    const progress = step / steps
    const half = (from + (to - from) * progress) / 2
    const x = center.x + shift.x * progress
    const y = center.y + shift.y * progress
    return [{ id: 0, x: x - half, y }, { id: 1, x: x + half, y }]
  })
}

/** Resolves after the page has rendered two more animation frames. */
async function nextFrames(page: Page): Promise<void> {
  await page.evaluate(() => new Promise<void>((resolve) => {
    requestAnimationFrame(() => requestAnimationFrame(() => resolve()))
  }))
}

/**
 * The bounding box of `locator` once two reads two frames apart agree. Throws
 * when it does not settle within `timeout` milliseconds; it never sleeps.
 */
export async function stableBox(page: Page, locator: Locator, timeout = 5_000): Promise<Box> {
  const deadline = Date.now() + timeout
  let previous = await locator.boundingBox()
  while (Date.now() < deadline) {
    await nextFrames(page)
    const current = await locator.boundingBox()
    if (sameBox(previous, current)) {
      return current!
    }
    previous = current
  }
  throw new Error(`map element did not settle within ${timeout} ms`)
}

/** The centre of `element`'s stable box, relative to `canvas`'s stable box. */
export async function centreOn(page: Page, canvas: Locator, element: Locator): Promise<ScreenPoint> {
  const frame = await stableBox(page, canvas)
  const box = await stableBox(page, element)
  return { x: box.x + box.width / 2 - frame.x, y: box.y + box.height / 2 - frame.y }
}

/** Genuine Chromium touch input owned by one test. */
export type TouchScreen = {
  /** Presses both fingers of the first frame, moves through the rest and lifts them. */
  gesture(frames: TouchPoint[][]): Promise<void>
  /** Detaches the DevTools session; idempotent. */
  close(): Promise<void>
}

/**
 * Opens a DevTools session on `page` to dispatch multi-touch input, which
 * Playwright's touchscreen cannot (it taps with one finger). Chromium only;
 * the page's context should emulate touch. The caller closes it.
 */
export async function openTouchScreen(context: BrowserContext, page: Page): Promise<TouchScreen> {
  const session = await context.newCDPSession(page)
  let open = true
  return {
    async gesture(frames) {
      const [first, ...moves] = frames
      if (first === undefined) {
        throw new Error('a gesture needs a starting frame')
      }
      await session.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: first })
      for (const frame of moves) {
        await session.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: frame })
      }
      await session.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    },
    async close() {
      if (open) {
        open = false
        await session.detach()
      }
    },
  }
}
