// Page locators and assertions shared by the generated route detail browser
// scenarios. They wait at most WAIT_MS and fail with the observed state.

export const WAIT_MS = 10_000

export const summary = (page) => page.locator('section[aria-labelledby="route-evaluation-title"]')
export const forecastContext = (page) => page.locator('section[aria-labelledby="route-forecast-context-title"]')

export async function expectText(locator, text) {
  await locator.filter({ hasText: text }).first().waitFor({ timeout: WAIT_MS })
}

export async function expectExact(locator, expected) {
  const actual = (await locator.innerText()).trim()
  if (actual !== expected) throw new Error(`expected ${JSON.stringify(expected)}, found ${JSON.stringify(actual)}`)
}

// The bound covers the site chrome's stops (skip link, brand, three
// sections and the language switch) and, on the catalogue, the map loaded on
// opening: its area and zoom controls, canvas, one marker per loaded route
// and credit links come before the route cards.
const TAB_LIMIT = 60

export async function focusByTab(page, locator) {
  for (let presses = 0; presses < TAB_LIMIT; presses += 1) {
    await page.keyboard.press('Tab')
    if (await locator.evaluate((element) => element === document.activeElement)) {
      return
    }
  }
  throw new Error('control is not reachable by keyboard')
}

export async function assertFocused(locator) {
  if (!(await locator.evaluate((element) => element === document.activeElement))) {
    throw new Error(`focus is not on ${await locator.evaluate((element) => element.outerHTML)}`)
  }
}
