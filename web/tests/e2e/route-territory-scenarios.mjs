// The generated territory pages: a navigable hierarchy from the index to each
// route, complete without JavaScript at the narrowest supported width.
import { territoryRoutes } from './route-detail-evaluation-fixtures.mjs'
import { expectText, WAIT_MS } from './route-detail-page.mjs'

async function assertFits(page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  if (overflow > 0) throw new Error(`${new URL(page.url()).pathname} overflows by ${overflow}px`)
}

export function territoryScenarios(base) {
  return [
    ['the territory pages lead to every route without JavaScript and switch language', [], async (page) => {
      const context = await page.context().browser().newContext({ javaScriptEnabled: false, viewport: { width: 320, height: 800 } })
      try {
        const plain = await context.newPage()
        // Home and catalogue lead to the index; a route leads back into it.
        const index = 'Sendeirismo por provincias e concellos'
        await plain.goto(`${base}/`)
        await plain.getByRole('link', { name: index, exact: true }).click()
        await plain.waitForURL(`${base}/sendeirismo/`, { timeout: WAIT_MS })
        await plain.goto(`${base}/rutas/`)
        await plain.getByRole('link', { name: index, exact: true }).click()
        await plain.waitForURL(`${base}/sendeirismo/`, { timeout: WAIT_MS })
        const [first, ...others] = territoryRoutes
        await plain.goto(`${base}/rutas/${first.id}/`)
        await assertFits(plain)
        for (const { id } of others) {
          await plain.locator(`a[href="/rutas/${id}/"]`).waitFor({ timeout: WAIT_MS })
        }
        await plain.getByRole('link', { name: 'Sendeirismo en Chantada (concello)', exact: true }).waitFor({ timeout: WAIT_MS })
        await plain.getByRole('navigation').getByRole('link', { name: 'Lugo', exact: true }).click()
        await plain.waitForURL(`${base}/sendeirismo/lugo/`, { timeout: WAIT_MS })
        await plain.goto(`${base}/sendeirismo/`)
        await assertFits(plain)
        await plain.getByRole('link', { name: 'Lugo', exact: true }).click()
        await expectText(plain.locator('h1'), 'Sendeirismo na provincia de Lugo')
        await assertFits(plain)
        await plain.getByRole('link', { name: 'Chantada', exact: true }).click()
        await expectText(plain.locator('h1'), 'Sendeirismo en Chantada (concello)')
        await assertFits(plain)
        const links = await plain.locator('[data-static-listing] tbody a').evaluateAll((found) => found.map((link) => link.getAttribute('href')))
        const expected = territoryRoutes.map(({ id }) => `/rutas/${id}/`)
        if (links.sort().join() !== expected.sort().join()) throw new Error(`the concello links ${links.join()}`)
        const missing = await plain.goto(`${base}/sendeirismo/pontevedra/`)
        if (missing.status() !== 404) throw new Error(`an unlisted province answers ${missing.status()}`)
      } finally {
        await context.close()
      }
      await page.goto(`${base}/de/wandern/lugo/chantada/`)
      await expectText(page.locator('h1'), 'Wandern in Chantada (Gemeinde)')
      await page.locator('.language-switch summary').click()
      await page.locator('.language-switch a[hreflang="en"]').click()
      await page.waitForURL(`${base}/en/hiking/lugo/chantada/`, { timeout: WAIT_MS })
      await expectText(page.locator('h1'), 'Hiking in Chantada (municipality)')
    }],
  ]
}
