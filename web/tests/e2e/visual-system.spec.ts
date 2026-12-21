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
  en: {
    skipLink: 'Skip to content',
    paths: ['/en/', '/en/routes/', '/en/locations/', '/en/observations/', '/en/methodology/'],
  },
  fr: {
    skipLink: 'Aller au contenu',
    paths: ['/fr/', '/fr/itineraires/', '/fr/lieux/', '/fr/observations/', '/fr/methodologie/'],
  },
  de: {
    skipLink: 'Zum Inhalt springen',
    paths: ['/de/', '/de/routen/', '/de/orte/', '/de/beobachtungen/', '/de/methodik/'],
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

  test(`${locale}: pages read in the self-hosted fonts at 16 px in light and dark schemes`, ready, async ({ page }) => {
    const backgrounds = new Set<string>()
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme })
      await page.goto(paths[4])
      await page.evaluate(() => document.fonts.ready)

      const loaded = await page.evaluate(() => [...document.fonts].filter(face => face.status === 'loaded').map(face => face.family.replaceAll('"', '')))
      expect(loaded).toEqual(expect.arrayContaining(['Inter', 'Plus Jakarta Sans']))
      expect(Number.parseFloat(await computed(page, 'body', 'font-size'))).toBeGreaterThanOrEqual(16)
      expect(await computed(page, 'body', 'font-family')).toMatch(/^"?Inter"?(?:,|$)/)
      expect(await computed(page, 'h1', 'font-family')).toMatch(/^"Plus Jakarta Sans"/)
      backgrounds.add(await computed(page, 'html', 'background-color'))
    }
    expect(backgrounds.size).toBe(2)
  })
}

// Dashboard frame (Phase 3): a wide page, a footer anchored to short pages,
// card prose that fills its card and motion that yields to reduced motion.
test('pages widen to a 90 rem dashboard frame and stay single-column-safe', ready, async ({ page }) => {
  await page.setViewportSize({ width: 1800, height: 900 })
  await page.goto('/')
  expect((await page.locator('main').boundingBox())?.width).toBe(1440)

  await page.setViewportSize({ width: 320, height: 900 })
  await page.goto('/metodoloxia/')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320)
})

test('the footer stays anchored to the bottom of a short page', ready, async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 3000 })
  await page.goto('/')
  const footer = await page.locator('footer').last().boundingBox()

  expect(footer).not.toBeNull()
  expect(Math.round((footer?.y ?? 0) + (footer?.height ?? 0))).toBe(3000)
  expect(await page.evaluate(() => document.documentElement.scrollHeight)).toBe(3000)
})

test('card prose uses the whole card while editorial prose keeps its reading measure', ready, async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 })
  await page.goto('/metodoloxia/')
  const card = page.locator('main > section').first()
  const cardProse = card.locator(':scope > p').first()
  const introduction = page.locator('main > div p').first()

  const cardContent = await card.evaluate((element) => {
    const style = getComputedStyle(element)
    return element.clientWidth - Number.parseFloat(style.paddingLeft) - Number.parseFloat(style.paddingRight)
  })
  expect((await cardProse.boundingBox())?.width).toBeCloseTo(cardContent, 0)
  expect((await introduction.boundingBox())?.width ?? 0).toBeLessThan(cardContent)
})

test('card hover motion is removed when reduced motion is preferred', ready, async ({ page }) => {
  const card = page.locator('.home-entries li > *').first()
  const duration = async () => Number.parseFloat(await card.evaluate(element => getComputedStyle(element).transitionDuration))

  await page.goto('/')
  expect(await duration()).toBeGreaterThan(0.1)

  await page.emulateMedia({ reducedMotion: 'reduce' })
  expect(await duration()).toBeLessThan(0.001)
})
