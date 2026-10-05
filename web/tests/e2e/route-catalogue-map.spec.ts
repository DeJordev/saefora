import type { Page } from '@playwright/test'

import {
  cardLinks,
  catalogueLocales,
  continuation,
  emptyPage,
  firstPage,
  firstPageRetry,
  listQuery,
  listStatus,
  secondPage,
  serverError,
  shortOnlyPage,
  toxaOnlyPage,
} from '../support/catalogue-fixtures'
import {
  expect,
  linkedArea,
  mapBlock,
  mapControl,
  mapStatus,
  mapTextFor,
  marker,
  markers,
  tabTo,
  test,
} from '../support/catalogue-map-fixtures'
import { scenarioTag } from '../support/scenario'

const ready = { tag: scenarioTag('ready') }
const viewports = [
  { name: 'desktop', size: { width: 1280, height: 800 } },
  { name: '320 px', size: { width: 320, height: 800 } },
]

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
  expect(overflow, 'horizontal page overflow').toBeLessThanOrEqual(0)
}

function card(page: Page, index: number) {
  return page.getByRole('main').getByRole('listitem').nth(index)
}

for (const viewport of viewports) {
  test.describe(viewport.name, () => {
    test.use({ viewport: viewport.size })

    for (const entry of catalogueLocales) {
      const text = mapTextFor(entry)

      test(`ready: ${entry.catalogue} activates the map by keyboard and selects a marker without leaving the list`, ready, async ({ page, catalogue, catalogueMap }, testInfo) => {
        catalogue.answerList({ query: listQuery(), body: firstPage })

        await page.goto(entry.catalogue)
        await expect(cardLinks(page)).toHaveText(entry.names)
        await expect(mapBlock(page, text)).toContainText(text.notice)
        await expect(page.locator('.maplibregl-map')).toHaveCount(0)
        catalogueMap.expectNoCartography()

        await tabTo(page, mapControl(page, text))
        await page.keyboard.press('Enter')

        await expect(mapStatus(page, text)).toHaveText(text.ready)
        await expect(mapControl(page, text)).toBeFocused()
        await expect(mapBlock(page, text).getByText(text.allRoutes)).toBeVisible()
        await expect(markers(page, text)).toHaveCount(entry.names.length)
        await expect(mapBlock(page, text).getByText(text.approximate)).toBeVisible()
        await expect(mapBlock(page, text).getByText(text.moreRemaining)).toBeVisible()
        await expect(mapBlock(page, text)).toContainText(text.credit)
        const catalogueURL = page.url()

        const selected = marker(page, text, entry.names[1])
        await tabTo(page, selected)
        await page.keyboard.press('Enter')

        await expect(card(page, 1)).toContainText(text.selected)
        await expect(card(page, 1)).toHaveAttribute('data-selected', 'true')
        await expect(card(page, 0)).not.toHaveAttribute('data-selected')
        await expect(selected).toHaveAttribute('aria-pressed', 'true')
        await expect(selected).toBeFocused()
        expect(page.url()).toBe(catalogueURL)

        // Zooming only marks the view as pending; it requests nothing.
        await tabTo(page, mapBlock(page, text).getByRole('button', { name: text.zoomIn }))
        await page.keyboard.press('Enter')
        await expect(mapBlock(page, text).getByText(text.pendingArea)).toBeVisible()
        await expect(cardLinks(page)).toHaveText(entry.names)

        // Keyboard focus leaves the map for the list: no focus trap.
        await tabTo(page, cardLinks(page).first())
        expect(await catalogue.blockingAxeViolations(testInfo)).toEqual([])
        await expectNoHorizontalOverflow(page)
        catalogue.expectClean({ abortedRequests: catalogueMap.cancelledCartography })
        await catalogueMap.expectPrivateAndAnswered()
      })

      test(`ready: ${entry.catalogue} adds markers for appended pages and keeps further pages explicit`, ready, async ({ page, catalogue, catalogueMap }) => {
        catalogue.answerList(
          { query: listQuery(), body: firstPage },
          { query: listQuery({ cursor: firstPage.nextCursor }), body: secondPage },
          { query: listQuery({ cursor: secondPage.nextCursor }), body: emptyPage },
        )

        await page.goto(entry.catalogue)
        await tabTo(page, mapControl(page, text))
        await page.keyboard.press('Enter')
        await expect(mapStatus(page, text)).toHaveText(text.ready)
        await expect(markers(page, text)).toHaveCount(2)

        await continuation(page, entry).focus()
        await page.keyboard.press('Enter')
        await expect(cardLinks(page)).toHaveText([...entry.names, 'Ruta Terceira'])
        await expect(markers(page, text)).toHaveCount(3)
        await expect(mapBlock(page, text).getByText(text.moreRemaining)).toBeVisible()

        await continuation(page, entry).focus()
        await page.keyboard.press('Enter')
        await expect(listStatus(page)).toHaveText(entry.noMore)
        await expect(markers(page, text)).toHaveCount(3)
        await expect(mapBlock(page, text).getByText(text.moreRemaining)).toHaveCount(0)
        await expectNoHorizontalOverflow(page)
        catalogue.expectClean({ abortedRequests: catalogueMap.cancelledCartography })
        await catalogueMap.expectPrivateAndAnswered()
      })

      test(`ready: ${entry.catalogue} searches the visible area only on request, keeps it for duration and resets it`, ready, async ({ page, catalogue, catalogueMap }) => {
        catalogue.answerList(
          { query: listQuery(), body: firstPage },
          { query: listQuery({ maxDurationMinutes: 120 }), body: shortOnlyPage },
        )
        catalogueMap.answerArea(
          { query: listQuery(), area: 'new', body: toxaOnlyPage },
          { query: listQuery({ maxDurationMinutes: 120 }), area: 'applied', body: emptyPage },
        )

        await page.goto(entry.catalogue)
        await tabTo(page, mapControl(page, text))
        await page.keyboard.press('Enter')
        await expect(mapStatus(page, text)).toHaveText(text.ready)
        const zoomIn = mapBlock(page, text).getByRole('button', { name: text.zoomIn })
        await tabTo(page, zoomIn)
        await page.keyboard.press('Enter')
        await expect(mapBlock(page, text).getByText(text.pendingArea)).toBeVisible()
        await expect(cardLinks(page)).toHaveText(entry.names)

        const search = mapBlock(page, text).getByRole('button', { name: text.search })
        await search.focus()
        await page.keyboard.press('Enter')

        await expect(mapBlock(page, text).getByText(text.appliedArea)).toBeVisible()
        await expect(cardLinks(page)).toHaveText([entry.names[0]])
        await expect(markers(page, text)).toHaveCount(1)
        await expect(search).toBeFocused()
        expect(new URL(page.url()).searchParams.get('bbox')).toBe(catalogueMap.areas[0])

        // A later pan or zoom stays pending: a duration uses the applied area.
        await zoomIn.focus()
        await page.keyboard.press('Enter')
        await expect(mapBlock(page, text).getByText(text.pendingArea)).toBeVisible()
        const select = page.getByLabel(entry.durationLabel)
        await select.focus()
        await page.keyboard.press(entry.durationKey)
        await expect(listStatus(page)).toHaveText(text.areaDurationEmpty)
        await expect(select).toBeFocused()

        const reset = mapBlock(page, text).getByRole('button', { name: text.reset })
        await reset.focus()
        await page.keyboard.press('Enter')

        await expect(cardLinks(page)).toHaveText(['Ruta Terceira'])
        await expect(mapBlock(page, text).getByText(text.allRoutes)).toBeVisible()
        await expect(reset).toBeFocused()
        await expect(select).toHaveValue('120')
        expect(new URL(page.url()).searchParams.has('bbox')).toBe(false)
        await expectNoHorizontalOverflow(page)
        catalogue.expectClean({ abortedRequests: catalogueMap.cancelledCartography })
        await catalogueMap.expectPrivateAndAnswered()
      })

      test(`ready: ${entry.catalogue} retries a failed area search with the applied filters`, ready, async ({ page, catalogue, catalogueMap }) => {
        catalogue.answerList({ query: listQuery(), body: firstPage })
        catalogueMap.answerArea(
          { query: listQuery(), area: 'new', status: 500, body: serverError },
          { query: listQuery(), area: 'applied', body: toxaOnlyPage },
        )

        await page.goto(entry.catalogue)
        await tabTo(page, mapControl(page, text))
        await page.keyboard.press('Enter')
        await expect(mapStatus(page, text)).toHaveText(text.ready)
        await mapBlock(page, text).getByRole('button', { name: text.search }).focus()
        await page.keyboard.press('Enter')

        await expect(listStatus(page)).toHaveText(entry.error)
        await firstPageRetry(page, entry).focus()
        await page.keyboard.press('Enter')

        await expect(cardLinks(page)).toHaveText([entry.names[0]])
        await expect(mapBlock(page, text).getByText(text.appliedArea)).toBeVisible()
        catalogue.expectClean({
          responses: [{ status: 500, url: catalogueMap.requests[0]! }],
          abortedRequests: catalogueMap.cancelledCartography,
        })
        await catalogueMap.expectPrivateAndAnswered()
      })

      test(`ready: ${entry.catalogue} removes a linked area without activating the map`, ready, async ({ page, catalogue, catalogueMap }) => {
        catalogueMap.answerArea({ query: listQuery(), area: linkedArea, body: toxaOnlyPage })
        catalogue.answerList({ query: listQuery(), body: firstPage })

        await page.goto(`${entry.catalogue}?bbox=${linkedArea}`)
        await expect(cardLinks(page)).toHaveText([entry.names[0]])
        await expect(mapBlock(page, text).getByText(text.appliedArea)).toBeVisible()

        const reset = mapBlock(page, text).getByRole('button', { name: text.reset })
        await tabTo(page, reset)
        await page.keyboard.press('Enter')

        await expect(cardLinks(page)).toHaveText(entry.names)
        await expect(mapBlock(page, text).getByText(text.appliedArea)).toHaveCount(0)
        await expect(reset).toBeFocused()
        await expect(page.locator('.maplibregl-map')).toHaveCount(0)
        catalogueMap.expectNoCartography()
        await expectNoHorizontalOverflow(page)
        catalogue.expectClean()
        await catalogueMap.expectPrivateAndAnswered()
      })

      test(`ready: ${entry.catalogue} keeps the HTML catalogue usable when the map fails and retries it`, ready, async ({ page, catalogue, catalogueMap }, testInfo) => {
        catalogueMap.failStyle(true)
        catalogueMap.answerArea(
          { query: listQuery(), area: linkedArea, body: toxaOnlyPage },
          { query: listQuery({ maxDurationMinutes: 120 }), area: 'applied', body: emptyPage },
        )
        catalogue.answerList(
          { query: listQuery({ maxDurationMinutes: 120 }), body: secondPage },
          { query: listQuery({ maxDurationMinutes: 120, cursor: secondPage.nextCursor }), body: emptyPage },
        )

        await page.goto(`${entry.catalogue}?bbox=${linkedArea}`)
        await expect(cardLinks(page)).toHaveText([entry.names[0]])
        await tabTo(page, mapControl(page, text))
        await page.keyboard.press('Enter')

        await expect(mapStatus(page, text)).toHaveText(text.failed)
        await expect(mapControl(page, text)).toHaveText(text.retry)
        await expect(mapControl(page, text)).toBeFocused()
        await expect(page.locator('.maplibregl-map')).toHaveCount(0)
        expect(await catalogue.blockingAxeViolations(testInfo)).toEqual([])

        // Duration, area reset, links and paging stay usable by keyboard.
        const select = page.getByLabel(entry.durationLabel)
        await select.focus()
        await page.keyboard.press(entry.durationKey)
        await expect(listStatus(page)).toHaveText(text.areaDurationEmpty)
        const reset = mapBlock(page, text).getByRole('button', { name: text.reset })
        await reset.focus()
        await page.keyboard.press('Enter')
        await expect(cardLinks(page)).toHaveText(['Ruta Terceira'])
        await expect(reset).toBeFocused()
        await expect(cardLinks(page).first()).toHaveAttribute('href', `${entry.catalogue}ruta-terceira/`)
        await continuation(page, entry).focus()
        await page.keyboard.press('Enter')
        await expect(listStatus(page)).toHaveText(entry.noMore)

        catalogueMap.failStyle(false)
        await mapControl(page, text).focus()
        await page.keyboard.press('Enter')
        await expect(mapStatus(page, text)).toHaveText(text.ready)
        await expect(mapControl(page, text)).toBeFocused()
        await expect(markers(page, text)).toHaveCount(1)
        await expectNoHorizontalOverflow(page)
        catalogue.expectClean({
          responses: [{ status: 500, url: catalogueMap.styleURL }],
          abortedRequests: catalogueMap.cancelledCartography,
        })
        await catalogueMap.expectPrivateAndAnswered()
      })
    }
  })
}
