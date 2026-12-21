import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Locator, type Page } from '@playwright/test'

import { scenarioTag } from '../support/scenario'

const ready = { tag: scenarioTag('ready') }
const sections = [
  {
    gl: { path: '/metodoloxia/', heading: 'Metodoloxía' },
    es: { path: '/es/metodologia/', heading: 'Metodología' },
    content: 'hiking-v1',
  },
  {
    gl: { path: '/fontes-e-licenzas/', heading: 'Fontes e licenzas' },
    es: { path: '/es/fuentes-y-licencias/', heading: 'Fuentes y licencias' },
    content: 'CartoCiudad',
  },
  {
    gl: { path: '/privacidade-e-condicions/', heading: 'Privacidade e condicións' },
    es: { path: '/es/privacidad-y-condiciones/', heading: 'Privacidad y condiciones' },
    content: '500 m',
  },
  {
    gl: { path: '/estado-do-servizo/', heading: 'Estado do servizo' },
    es: { path: '/es/estado-del-servicio/', heading: 'Estado del servicio' },
    content: 'WRF 1 km',
  },
] as const

const locales = {
  gl: {
    catalogue: '/rutas/', location: '/localizacions/', language: 'Galego',
    pending: 'Pendente de comprobar.', ready: 'A API está dispoñible.',
  },
  es: {
    catalogue: '/es/rutas/', location: '/es/localizaciones/', language: 'Español',
    pending: 'Pendiente de comprobar.', ready: 'La API está disponible.',
  },
}

async function followByKeyboard(page: Page, link: Locator) {
  await expect(link).toBeVisible()
  for (let tabs = 0; tabs < 20; tabs++) {
    if (await link.evaluate(element => element.matches(':focus'))) break
    await page.keyboard.press('Tab')
  }
  await expect(link).toBeFocused()
  expect(await link.evaluate(element => getComputedStyle(element).outlineStyle)).not.toBe('none')
  await page.keyboard.press('Enter')
}

async function expectEditorialPage(page: Page, section: typeof sections[number], locale: keyof typeof locales) {
  const alternate = locale === 'gl' ? 'es' : 'gl'
  const { path, heading } = section[locale]
  await expect(page).toHaveURL(new URL(path, page.url()).href)
  await expect(page.locator('html')).toHaveAttribute('lang', locale)
  await expect(page.locator('head link[rel="canonical"]')).toHaveAttribute('href', `https://saefora.com${path}`)
  await expect(page.locator(`head link[rel="alternate"][hreflang="${alternate}"]`)).toHaveAttribute('href', `https://saefora.com${section[alternate].path}`)
  const main = page.getByRole('main')
  await expect(main.getByRole('heading', { level: 1 })).toHaveText(heading)
  await expect(main).toContainText(section.content)
  await expect(page.getByRole('navigation').getByRole('link', { name: heading, exact: true })).toHaveAttribute('aria-current', 'page')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320)
}

test.describe('at 320 px without JavaScript', () => {
  test.use({ javaScriptEnabled: false, viewport: { width: 320, height: 800 } })

  for (const locale of ['gl', 'es'] as const) {
    test(`${locale}: reads and switches language across the four editorial pages by keyboard`, ready, async ({ page }) => {
      const alternate = locale === 'gl' ? 'es' : 'gl'
      const { catalogue, location } = locales[locale]
      for (const section of sections) {
        await test.step(section[locale].heading, async () => {
          for (const entry of [catalogue, location]) {
            await page.goto(entry)
            const link = page.getByRole('navigation').getByRole('link', { name: section[locale].heading, exact: true })
            await followByKeyboard(page, link)
            await expectEditorialPage(page, section, locale)
          }
          await followByKeyboard(page, page.getByRole('banner').locator('.language-switch > summary'))
          const toggle = page.getByRole('banner').getByRole('link', { name: locales[alternate].language, exact: true })
          await expect(toggle).toHaveAttribute('lang', alternate)
          await expect(toggle).toHaveAttribute('hreflang', alternate)
          await followByKeyboard(page, toggle)
          await expectEditorialPage(page, section, alternate)
          if (section === sections[3]) {
            const main = page.getByRole('main')
            await expect(main.getByRole('status')).toHaveText(Array<string>(2).fill(locales[alternate].pending))
            await expect(main.locator('time')).toHaveCount(0)
          }
        })
      }
    })
  }
})

for (const locale of ['gl', 'es'] as const) {
  test(`${locale}: editorial pages and live service status pass automated accessibility checks`, ready, async ({ page }) => {
    const referenceTime = '2026-11-30T00:00:00Z'
    await page.route('**/api/v1/health/ready', route => route.fulfill({ json: { status: 'ready' } }))
    await page.route('**/api/v1/forecast-status', route => route.fulfill({ json: { promotedRun: { referenceTime, stale: false } } }))

    for (const section of sections) {
      await test.step(section[locale].heading, async () => {
        await page.goto(section[locale].path)
        const main = page.getByRole('main')
        await expect(main.getByRole('heading', { level: 1 })).toHaveText(section[locale].heading)
        if (section === sections[3]) {
          const status = main.getByRole('status')
          await expect(status).toHaveCount(2)
          await expect(status.first()).toHaveText(locales[locale].ready)
          await expect(status.last().locator('time')).toHaveAttribute('datetime', referenceTime)
        }
        const { violations } = await new AxeBuilder({ page })
          .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'])
          .analyze()
        expect(violations).toEqual([])
      })
    }
  })
}
