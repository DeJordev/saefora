import { expect, test, type Page } from '@playwright/test'

import { scenarioTag } from '../support/scenario'

const ready = { tag: scenarioTag('ready') }

// One page per public experience and the editorial pages, in each locale.
const locales = {
  gl: {
    skipLink: 'Saltar ao contido',
    paths: ['/', '/rutas/', '/localizacions/', '/observacions/', '/metodoloxia/'],
  },
  es: {
    skipLink: 'Saltar al contenido',
    paths: ['/es/', '/es/rutas/', '/es/localizaciones/', '/es/observaciones/', '/es/metodologia/'],
  },
} as const

async function computed(page: Page, selector: string, property: string) {
  return page.locator(selector).first().evaluate((element, name) => getComputedStyle(element).getPropertyValue(name), property)
}

for (const [locale, { skipLink, paths }] of Object.entries(locales)) {
  test(`${locale}: every page starts with a visible skip link to its main content`, ready, async ({ page }) => {
    for (const path of paths) {
      await page.goto(path)
      await page.keyboard.press('Tab')

      const link = page.getByRole('link', { name: skipLink })
      await expect(link, path).toBeFocused()
      await expect(link, path).toBeInViewport()
      expect(await link.evaluate(element => getComputedStyle(element).outlineStyle), path).not.toBe('none')

      await page.keyboard.press('Enter')
      await expect(page, path).toHaveURL(/#main-content$/)
      await expect(page.locator('main:target'), path).toHaveCount(1)
    }
  })

  test(`${locale}: pages read in the self-hosted fonts at 18 px in light and dark schemes`, ready, async ({ page }) => {
    const backgrounds = new Set<string>()
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme })
      await page.goto(paths[4])
      await page.evaluate(() => document.fonts.ready)

      const loaded = await page.evaluate(() => [...document.fonts].filter(face => face.status === 'loaded').map(face => face.family.replaceAll('"', '')))
      expect(loaded).toEqual(expect.arrayContaining(['Atkinson Hyperlegible Next', 'Source Serif 4']))
      expect(Number.parseFloat(await computed(page, 'body', 'font-size'))).toBeGreaterThanOrEqual(18)
      expect(await computed(page, 'body', 'font-family')).toMatch(/^"Atkinson Hyperlegible Next"/)
      expect(await computed(page, 'h1', 'font-family')).toMatch(/^"Source Serif 4"/)
      backgrounds.add(await computed(page, 'html', 'background-color'))
    }
    expect(backgrounds.size).toBe(2)
  })
}
