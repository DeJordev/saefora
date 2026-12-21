import {
  cardLinks,
  catalogueLocales,
  continuation,
  emptyPage,
  expect,
  firstPage,
  firstPageRetry,
  listQuery,
  listStatus,
  listURL,
  secondPage,
  serverError,
  shortOnlyPage,
  test,
  toxaOnlyPage,
  listPath,
} from '../support/catalogue-fixtures'
import { tabTo } from '../support/catalogue-map-fixtures'
import { scenarioTag } from '../support/scenario'

const ready = { tag: scenarioTag('ready') }
const continued = listQuery({ cursor: firstPage.nextCursor })

for (const entry of catalogueLocales) {
  const other = catalogueLocales.find((candidate) => candidate !== entry)!

  test(`ready: ${entry.path} opens its accessible localized catalogue`, ready, async ({ page, catalogue }, testInfo) => {
    catalogue.answerList({ query: listQuery(), body: { items: firstPage.items } })

    await page.goto(entry.path)
    await page.getByRole('main').getByRole('link', { name: entry.homeLink }).click()

    await expect(page).toHaveURL(new URL(entry.catalogue, page.url()).toString())
    await expect(page.locator('html')).toHaveAttribute('lang', entry.language)
    await expect(page.locator('header')).toHaveCount(1)
    await expect(page.locator('main')).toHaveCount(1)
    await expect(page.locator('footer')).toHaveCount(1)
    await expect(page.getByRole('heading', { level: 1, name: entry.title })).toBeVisible()
    const links = cardLinks(page)
    await expect(links).toHaveText(entry.names)
    await expect(links.first()).toHaveAttribute('href', `${entry.catalogue}ruta-toxa/`)
    if (entry.fallbackNameLanguage === null) {
      await expect(links.nth(1)).not.toHaveAttribute('lang')
    } else {
      await expect(links.nth(1)).toHaveAttribute('lang', entry.fallbackNameLanguage)
    }
    await expect(page.locator('main tbody tr').first().locator('td:nth-child(n+2):nth-child(-n+4)')).toHaveText(entry.facts)
    await expect(listStatus(page)).toHaveText(entry.loaded)
    await expect(continuation(page, entry)).toHaveCount(0)
    await expect(firstPageRetry(page, entry)).toHaveCount(0)
    // Duration is the only filter control: no difficulty or weather ranking.
    await expect(page.getByRole('combobox')).toHaveCount(1)
    await expect(page.getByLabel(entry.durationLabel).locator('option')).toHaveText(entry.durationOptions)

    // The skip link comes first, then the banner (brand, section navigation
    // and language switch) and the duration control; the map block, loaded
    // on opening, sits between that control and the cards. The service navigation
    // follows the cards in the footer.
    const [sectionsLabel, sectionLinks, otherLanguage] = entry.language === 'gl'
      ? ['Seccións', [['Localizacións', '/localizacions/'], ['Observacións', '/observacions/']], ['Español', '/es/rutas/']]
      : ['Secciones', [['Localizaciones', '/es/localizaciones/'], ['Observaciones', '/es/observaciones/']], ['Galego', '/rutas/']]
    const sections = page.getByRole('navigation', { name: sectionsLabel })
    const routesLink = sections.getByRole('link', { name: 'Rutas', exact: true })
    await page.keyboard.press('Tab')
    await expect(page.getByRole('link', { name: entry.language === 'gl' ? 'Saltar ao contido' : 'Saltar al contenido' })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('banner').getByRole('link', { name: 'Sae Fora', exact: true })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(routesLink).toBeFocused()
    await expect(routesLink).toHaveAttribute('aria-current', 'page')
    for (const [name, path] of sectionLinks) {
      await page.keyboard.press('Tab')
      const link = sections.getByRole('link', { name, exact: true })
      await expect(link).toBeFocused()
      await expect(link).toHaveAttribute('href', path)
    }
    await page.keyboard.press('Tab')
    const languageMenu = page.getByRole('banner').locator('.language-switch > summary')
    await expect(languageMenu).toBeFocused()
    await page.keyboard.press('Enter')
    await page.keyboard.press('Tab')
    const languageLink = page.getByRole('banner').getByRole('link', { name: otherLanguage[0], exact: true })
    await expect(languageLink).toBeFocused()
    await expect(languageLink).toHaveAttribute('href', otherLanguage[1])
    await page.keyboard.press('Escape')
    await expect(languageLink).toBeHidden()
    await expect(languageMenu).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('banner').locator('button[data-theme-preference]')).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByLabel(entry.durationLabel)).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: 'Ocultar mapa' })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: entry.searchArea })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: entry.resetArea })).toBeFocused()
    // The loaded map's own stops (canvas, zoom, markers) precede its HTML credit.
    await tabTo(page, page.getByRole('link', { name: entry.mapLinks[0] }))
    await page.keyboard.press('Tab')
    await expect(page.getByRole('link', { name: entry.mapLinks[1] })).toBeFocused()
    await page.keyboard.press('Tab')
    await tabTo(page, links.first())
    await expect(links.first()).toBeFocused()

    expect(await catalogue.blockingAxeViolations(testInfo)).toEqual([])
    catalogue.expectClean()
  })

  test(`ready: ${entry.catalogue} announces loading, then an empty catalogue`, ready, async ({ page, catalogue }, testInfo) => {
    const hold = catalogue.hold()
    catalogue.answerList({ query: listQuery(), body: emptyPage, hold })

    await page.goto(entry.catalogue)

    await expect(listStatus(page)).toHaveText(entry.loading)
    await expect(page.getByRole('main').getByRole('table')).toHaveCount(0)
    hold.release()

    await expect(listStatus(page)).toHaveText(entry.empty)
    await expect(page.getByRole('main').getByRole('table')).toHaveCount(0)
    await expect(continuation(page, entry)).toHaveCount(0)
    await expect(firstPageRetry(page, entry)).toHaveCount(0)
    expect(await catalogue.blockingAxeViolations(testInfo)).toEqual([])
    catalogue.expectClean()
  })

  test(`ready: ${entry.catalogue} recovers from a failed first page by keyboard retry`, ready, async ({ page, catalogue }, testInfo) => {
    catalogue.answerList(
      { query: listQuery(), status: 500, body: serverError },
      { query: listQuery(), body: { items: firstPage.items } },
    )

    await page.goto(entry.catalogue)

    await expect(listStatus(page)).toHaveText(entry.error)
    await expect(page.getByRole('main')).not.toContainText('error')
    await expect(page.getByRole('main').getByRole('table')).toHaveCount(0)
    expect(await catalogue.blockingAxeViolations(testInfo)).toEqual([])

    await firstPageRetry(page, entry).focus()
    await page.keyboard.press('Enter')

    await expect(cardLinks(page)).toHaveText(entry.names)
    await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
    catalogue.expectClean({ responses: [{ status: 500, url: listURL(page, listQuery()) }] })
  })

  test(`ready: ${entry.catalogue} applies keyboard duration choices on the server`, ready, async ({ page, catalogue }, testInfo) => {
    catalogue.answerList(
      { query: listQuery(), body: { items: firstPage.items } },
      { query: listQuery({ maxDurationMinutes: 120 }), body: emptyPage },
      { query: listQuery({ maxDurationMinutes: 240 }), body: toxaOnlyPage },
      { query: listQuery(), body: { items: firstPage.items } },
    )

    await page.goto(entry.catalogue)
    const links = cardLinks(page)
    await expect(links).toHaveText(entry.names)
    const select = page.getByLabel(entry.durationLabel)
    await select.focus()

    await page.keyboard.press(entry.durationKey)

    await expect(listStatus(page)).toHaveText(entry.filteredEmpty)
    await expect(page.getByRole('main').getByRole('table')).toHaveCount(0)
    await expect(continuation(page, entry)).toHaveCount(0)
    await expect(select).toBeFocused()
    expect(await catalogue.blockingAxeViolations(testInfo)).toEqual([])

    await page.keyboard.press(entry.durationKey)

    await expect(links).toHaveText([entry.names[0]])
    await expect(listStatus(page)).toHaveText(entry.loaded)
    await expect(select).toBeFocused()

    // Chromium joins keys typed within one second into a single type-ahead
    // search and Home or arrows open the picker on macOS, so no deterministic
    // key returns to the first option; the keyboard changes are proven above.
    await select.selectOption('')

    await expect(links).toHaveText(entry.names)
    await expect(select).toHaveValue('')
    await expect(select).toBeFocused()
    catalogue.expectClean()
  })

  test(`ready: ${entry.catalogue} keeps the applied duration when retrying a failed first page`, ready, async ({ page, catalogue }) => {
    const filtered = listQuery({ maxDurationMinutes: 120 })
    catalogue.answerList(
      { query: listQuery(), body: { items: firstPage.items } },
      { query: filtered, status: 500, body: serverError },
      { query: filtered, body: shortOnlyPage },
    )

    await page.goto(entry.catalogue)
    await expect(cardLinks(page)).toHaveText(entry.names)
    const select = page.getByLabel(entry.durationLabel)
    await select.focus()
    await page.keyboard.press(entry.durationKey)

    await expect(listStatus(page)).toHaveText(entry.error)
    await expect(select).toHaveValue('120')
    await firstPageRetry(page, entry).focus()
    await page.keyboard.press('Enter')

    await expect(cardLinks(page)).toHaveText(['Ruta Terceira'])
    await expect(select).toHaveValue('120')
    catalogue.expectClean({ responses: [{ status: 500, url: listURL(page, filtered) }] })
  })

  test(`ready: ${entry.catalogue} appends pages by keyboard and retries a failed page`, ready, async ({ page, catalogue }, testInfo) => {
    const failureHold = catalogue.hold()
    catalogue.answerList(
      { query: listQuery(), body: firstPage },
      { query: continued, status: 500, body: serverError, hold: failureHold },
      { query: continued, body: secondPage },
      { query: listQuery({ cursor: secondPage.nextCursor }), status: 500, body: serverError },
      { query: listQuery({ cursor: secondPage.nextCursor }), body: emptyPage },
    )

    await page.goto(entry.catalogue)
    const links = cardLinks(page)
    await expect(links).toHaveText(entry.names)
    const button = continuation(page, entry)
    await button.focus()

    await page.keyboard.press('Enter')
    await expect(listStatus(page)).toHaveText(entry.loadingMore)
    // A second activation while the page loads sends no further request.
    await page.keyboard.press('Enter')
    await expect(links).toHaveText(entry.names)
    await expect(button).toBeFocused()
    failureHold.release()

    await expect(listStatus(page)).toHaveText(entry.moreError)
    await expect(button).toHaveText(entry.retry)
    await expect(button).toBeFocused()
    await expect(links).toHaveText(entry.names)
    expect(await catalogue.blockingAxeViolations(testInfo)).toEqual([])

    await page.keyboard.press('Enter')

    await expect(links).toHaveText([...entry.names, 'Ruta Terceira'])
    await expect(links.nth(2)).toBeFocused()
    await expect(button).toHaveText(entry.retry)

    await button.focus()
    await page.keyboard.press('Enter')

    await expect(listStatus(page)).toHaveText(entry.noMore)
    await expect(listStatus(page)).toBeFocused()
    await expect(button).toHaveCount(0)
    await expect(links).toHaveCount(3)
    expect(await catalogue.blockingAxeViolations(testInfo)).toEqual([])
    catalogue.expectClean({ responses: [{ status: 500, url: listURL(page, continued) },
      { status: 500, url: listURL(page, listQuery({ cursor: secondPage.nextCursor })) }] })
  })

  test(`ready: ${entry.catalogue} restarts from the first page when duration changes after appending`, ready, async ({ page, catalogue }) => {
    catalogue.answerList(
      { query: listQuery(), body: firstPage },
      { query: continued, body: { items: secondPage.items } },
      { query: listQuery({ maxDurationMinutes: 120 }), body: secondPage },
      { query: listQuery({ maxDurationMinutes: 120, cursor: secondPage.nextCursor }), body: emptyPage },
    )

    await page.goto(entry.catalogue)
    await expect(cardLinks(page)).toHaveText([...entry.names, 'Ruta Terceira'])

    const select = page.getByLabel(entry.durationLabel)
    await select.focus()
    await page.keyboard.press(entry.durationKey)

    await expect(cardLinks(page)).toHaveText(['Ruta Terceira'])
    await expect(listStatus(page)).toHaveText(entry.loaded)
    await expect(select).toBeFocused()


    await expect(continuation(page, entry)).toHaveCount(0)
    await expect(cardLinks(page)).toHaveText(['Ruta Terceira'])
    catalogue.expectClean()
  })

  test(`ready: ${entry.catalogue} keeps focus where the visitor moved it during an append`, ready, async ({ page, catalogue }) => {
    const hold = catalogue.hold()
    catalogue.answerList(
      { query: listQuery(), body: firstPage },
      { query: continued, body: { items: secondPage.items }, hold },
    )

    await page.goto(entry.catalogue)
    const links = cardLinks(page)
    await continuation(page, entry).focus()
    await page.keyboard.press('Enter')
    await expect(listStatus(page)).toHaveText(entry.loadingMore)

    await page.keyboard.press('Shift+Tab')
    await expect(links.nth(1)).toBeFocused()
    hold.release()

    await expect(links).toHaveText([...entry.names, 'Ruta Terceira'])
    await expect(links.nth(1)).toBeFocused()
    catalogue.expectClean()
  })

  test(`ready: ${entry.catalogue} ignores an obsolete first page after a duration change`, ready, async ({ page, catalogue }) => {
    const obsolete = catalogue.hold()
    catalogue.answerList(
      { query: listQuery(), body: firstPage, hold: obsolete },
      { query: listQuery({ maxDurationMinutes: 120 }), body: shortOnlyPage },
    )

    // The static loading message precedes hydration. Cancel a real in-flight request.
    await Promise.all([
      page.waitForRequest(request => new URL(request.url()).pathname === listPath),
      page.goto(entry.catalogue),
    ])
    await expect(listStatus(page)).toHaveText(entry.loading)
    const select = page.getByLabel(entry.durationLabel)
    await select.focus()
    await page.keyboard.press(entry.durationKey)
    await expect(select).toHaveValue('120')
    await expect(cardLinks(page)).toHaveText(['Ruta Terceira'])

    obsolete.release()
    await catalogue.drain()

    await expect(cardLinks(page)).toHaveText(['Ruta Terceira'])
    await expect(listStatus(page)).toHaveText(entry.loaded)
    await expect(continuation(page, entry)).toHaveCount(0)
    await expect(select).toBeFocused()
    catalogue.expectClean({ abortedRequests: [listURL(page, listQuery())] })
  })

  test(`ready: ${entry.catalogue} ignores an obsolete append after a duration change`, ready, async ({ page, catalogue }) => {
    const obsolete = catalogue.hold()
    catalogue.answerList(
      { query: listQuery(), body: firstPage },
      { query: continued, body: secondPage, hold: obsolete },
      { query: listQuery({ maxDurationMinutes: 120 }), body: shortOnlyPage },
    )

    await page.goto(entry.catalogue)
    await continuation(page, entry).focus()
    await page.keyboard.press('Enter')
    await expect(listStatus(page)).toHaveText(entry.loadingMore)
    const select = page.getByLabel(entry.durationLabel)
    await select.focus()
    await page.keyboard.press(entry.durationKey)
    // The obsolete page would have appended this same route to both cards.
    await expect(cardLinks(page)).toHaveText(['Ruta Terceira'])

    obsolete.release()
    await catalogue.drain()

    await expect(cardLinks(page)).toHaveText(['Ruta Terceira'])
    await expect(listStatus(page)).toHaveText(entry.loaded)
    await expect(select).toBeFocused()
    catalogue.expectClean({ abortedRequests: [listURL(page, continued)] })
  })

  test(`ready: ${entry.catalogue} disposes pending work when leaving for the other locale`, ready, async ({ page, catalogue }) => {
    const abandoned = catalogue.hold()
    catalogue.answerList(
      { query: listQuery(), body: firstPage, hold: abandoned },
      { query: listQuery(), body: { items: firstPage.items } },
    )

    // Answers are consumed in request order, so the abandoned request must
    // have left before the other page sends its own; the loading status alone
    // can precede it.
    const abandonedRequest = page.waitForRequest((request) => new URL(request.url()).pathname === listPath)
    await page.goto(entry.catalogue)
    await abandonedRequest
    await expect(listStatus(page)).toHaveText(entry.loading)
    await page.goto(other.catalogue)
    await expect(cardLinks(page)).toHaveText(other.names)

    abandoned.release()
    await catalogue.drain()

    await expect(page.locator('html')).toHaveAttribute('lang', other.language)
    await expect(cardLinks(page)).toHaveText(other.names)
    await expect(listStatus(page)).toHaveText(other.loaded)
    // The abandoned request belonged to the unloaded document, so it reaches
    // neither page nor the failed-request log.
    catalogue.expectClean()
  })
}
