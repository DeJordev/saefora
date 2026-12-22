// The generated catalogue listing: complete without JavaScript in every
// language, and never a substitute for the live catalogue.
import { SECTION_PATHS } from '../../scripts/sitemap.mjs'
import { generatedRoutes, staticRoute } from './route-detail-evaluation-fixtures.mjs'
import { expectText, WAIT_MS } from './route-detail-page.mjs'

const listedLinks = (page) => page.locator('[data-static-listing] tbody a')

export function catalogueListingScenarios(base) {
  return [
    ['every catalogue links its generated routes without JavaScript', [], async (page) => {
      const context = await page.context().browser().newContext({ javaScriptEnabled: false, viewport: { width: 320, height: 800 } })
      try {
        const plain = await context.newPage()
        for (const catalogue of Object.values(SECTION_PATHS.routes)) {
          await plain.goto(`${base}${catalogue}`)
          const paths = await listedLinks(plain).evaluateAll((links) => links.map((link) => link.getAttribute('href')))
          const expected = generatedRoutes.map(({ id }) => `${catalogue}${id}/`).sort()
          if (paths.sort().join() !== expected.join()) throw new Error(`${catalogue} links ${paths.join()}`)
          const row = plain.locator('[data-static-listing] tbody tr', { hasText: staticRoute.name.gl })
          await expectText(row, '40 min')
          await expectText(row, '312 m')
          const overflow = await plain.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
          if (overflow > 0) throw new Error(`${catalogue} overflows by ${overflow}px`)
        }
        await plain.goto(`${base}/rutas/`)
        await listedLinks(plain).filter({ hasText: staticRoute.name.gl }).click()
        await expectText(plain.locator('h1'), staticRoute.name.gl)
      } finally {
        await context.close()
      }
      await page.goto(`${base}/rutas/`)
      await page.locator('[data-route-link]').first().waitFor({ timeout: WAIT_MS })
      if (await listedLinks(page).count() !== 0) throw new Error('the generated listing outlived the live catalogue')
    }],
    ['a failed live catalogue shows its error instead of the generated listing', ['503 /api/v1/routes'], async (page) => {
      await page.route('**/api/v1/routes?*', (route) => route.fulfill({ status: 503, contentType: 'application/json', body: '{}' }))
      await page.goto(`${base}/es/rutas/`)
      await expectText(page.locator('main [role="status"]').first(), 'No pudimos cargar las rutas. Inténtalo de nuevo.')
      if (await listedLinks(page).count() !== 0) throw new Error('the generated listing stands in for the failed catalogue')
    }],
  ]
}
