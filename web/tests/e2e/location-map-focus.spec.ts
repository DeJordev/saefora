/**
 * M10, keyboard focus on the loaded map: the MapLibre container clips
 * anything drawn outside it, so the canvas's own focus outline is invisible.
 * The map must instead show a ring around the whole map while its canvas has
 * keyboard-visible focus, inside the viewport and with non-text contrast,
 * and not after pointer focus.
 *
 * The ring is observed as pixels: the band just outside the map container is
 * captured before and after focus and must change only for keyboard focus.
 * Its geometry and colour come from the container's computed outline.
 */
import { expect, type Locator, type Page } from '@playwright/test'

import { test } from '../support/location-fixtures'
import { stableBox, type Box } from '../support/location-map-input'

// The band around the map that the ring occupies: the site's 0.1875rem offset plus its 0.1875rem width.
const BAND = 6
// WCAG 1.4.11 non-text contrast against the adjacent page colour.
const MINIMUM_CONTRAST = 3

const mapHeading = (page: Page) => page.locator('[data-location-map] h2')
const mapStatus = (page: Page) => page.locator('[data-location-map]').getByRole('status')
const mapContainer = (page: Page) => page.locator('[data-map-canvas]')
const mapCanvas = (page: Page) => page.locator('[data-map-canvas] canvas')

/** Waits for the map loaded on opening and returns its container box. */
async function loadedMap(page: Page): Promise<Box> {
  await expect(mapStatus(page)).toHaveText('Mapa cargado.')
  await mapContainer(page).scrollIntoViewIfNeeded()
  return stableBox(page, mapContainer(page))
}

/**
 * The four strips of the band just outside `box`, clamped to the viewport.
 * A strip thinner than one CSS pixel holds no whole pixel row to compare and
 * cannot be captured, so it is left out.
 */
async function band(page: Page, box: Box): Promise<Buffer[]> {
  const viewport = page.viewportSize()
  if (viewport === null) throw new Error('the test needs a fixed viewport')
  const clamp = (x: number, y: number, width: number, height: number) => {
    const left = Math.max(0, x)
    const top = Math.max(0, y)
    return { x: left, y: top, width: Math.min(viewport.width, x + width) - left, height: Math.min(viewport.height, y + height) - top }
  }
  const strips = [
    clamp(box.x - BAND, box.y - BAND, box.width + 2 * BAND, BAND),
    clamp(box.x - BAND, box.y + box.height, box.width + 2 * BAND, BAND),
    clamp(box.x - BAND, box.y, BAND, box.height),
    clamp(box.x + box.width, box.y, BAND, box.height),
  ].filter((strip) => strip.width >= 1 && strip.height >= 1)
  return Promise.all(strips.map((clip) => page.screenshot({ clip, animations: 'disabled', caret: 'hide' })))
}

const sameBand = (a: readonly Buffer[], b: readonly Buffer[]) => a.length === b.length && a.every((strip, index) => strip.equals(b[index]!))

/** The ring's extent from the container's computed outline, and its contrast with the page behind the map. */
async function ring(container: Locator) {
  return container.evaluate((element) => {
    const channels = (colour: string) => (colour.match(/[\d.]+/g) ?? []).map(Number)
    const luminance = (colour: string) => {
      const [r = 0, g = 0, b = 0] = channels(colour).map((value) => value / 255)
        .map((value) => (value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4))
      return 0.2126 * r + 0.7152 * g + 0.0722 * b
    }
    let background = 'rgb(255, 255, 255)'
    for (let ancestor = element.parentElement; ancestor !== null; ancestor = ancestor.parentElement) {
      const colour = getComputedStyle(ancestor).backgroundColor
      if ((channels(colour)[3] ?? 1) > 0) {
        background = colour
        break
      }
    }
    const style = getComputedStyle(element)
    const [lighter, darker] = [luminance(style.outlineColor), luminance(background)].sort((a, b) => b - a) as [number, number]
    return {
      style: style.outlineStyle,
      reach: Number.parseFloat(style.outlineWidth) + Number.parseFloat(style.outlineOffset),
      contrast: (lighter + 0.05) / (darker + 0.05),
    }
  })
}

async function expectVisibleKeyboardRing(page: Page): Promise<void> {
  const box = await loadedMap(page)
  const unfocused = await band(page, box)
  // Focus moves may scroll the page; every band is read at this offset.
  const top = await page.evaluate(() => window.scrollY)
  const bandAtTop = async () => {
    await page.evaluate((offset) => window.scrollTo(0, offset), top)
    return band(page, box)
  }

  // Tab moves from the block heading, focusable only by script, into the map canvas.
  await mapHeading(page).focus()
  await page.keyboard.press('Tab')
  await expect(mapCanvas(page)).toBeFocused()
  expect(sameBand(await bandAtTop(), unfocused), 'keyboard focus on the map draws nothing around it').toBe(false)
  const drawn = await ring(mapContainer(page))
  expect(drawn.style).not.toBe('none')
  expect(drawn.contrast).toBeGreaterThanOrEqual(MINIMUM_CONTRAST)
  const viewport = page.viewportSize()!
  expect(box.x - drawn.reach, 'ring starts inside the viewport').toBeGreaterThanOrEqual(0)
  expect(box.x + box.width + drawn.reach, 'ring ends inside the viewport').toBeLessThanOrEqual(viewport.width)

  // Leaving the map removes the ring.
  await page.keyboard.press('Shift+Tab')
  await expect(mapCanvas(page)).not.toBeFocused()
  expect(sameBand(await bandAtTop(), unfocused), 'the ring stays after focus leaves the map').toBe(true)

  // Pointer focus, by a drag that only moves the view, shows no ring.
  const canvas = await stableBox(page, mapCanvas(page))
  await page.mouse.move(canvas.x + canvas.width / 2, canvas.y + canvas.height / 2)
  await page.mouse.down()
  await page.mouse.move(canvas.x + canvas.width / 2 + 40, canvas.y + canvas.height / 2 + 20, { steps: 5 })
  await page.mouse.up()
  await expect(mapCanvas(page)).toBeFocused()
  expect(sameBand(await bandAtTop(), unfocused), 'pointer focus draws a ring').toBe(true)
}

test.describe('desktop', () => {
  test.use({ viewport: { width: 1280, height: 800 }, hasTouch: false })

  test('M10 gl: keyboard focus on the loaded map shows a visible ring around it that pointer focus does not', async ({ page, location }) => {
    location.expectNoApiRequests()
    await page.goto('/localizacions/')
    await expectVisibleKeyboardRing(page)
    location.expectClean()
  })
})

test.describe('375 px', () => {
  test.use({ viewport: { width: 375, height: 812 }, hasTouch: true })

  test('M10 es: keyboard focus on the loaded map shows a visible ring around it that pointer focus does not', async ({ page, location }) => {
    location.expectNoApiRequests()
    await page.goto('/es/localizaciones/')
    await expectVisibleKeyboardRing(page)
    location.expectClean()
  })
})
