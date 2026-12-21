import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Locator, type Page } from '@playwright/test'

import { evaluateAxeViolations } from '../support/accessibility'
import { scenarioTag } from '../support/scenario'

const ready = { tag: scenarioTag('ready') }

// Written out, not imported from the app: these are the published addresses.
const locales = {
  gl: {
    name: 'Galego',
    home: '/', routes: '/rutas/', locations: '/localizacions/',
    others: ['/observacions/', '/metodoloxia/', '/fontes-e-licenzas/', '/privacidade-e-condicions/', '/estado-do-servizo/'],
  },
  es: {
    name: 'Español',
    home: '/es/', routes: '/es/rutas/', locations: '/es/localizaciones/',
    others: ['/es/observaciones/', '/es/metodologia/', '/es/fuentes-y-licencias/', '/es/privacidad-y-condiciones/', '/es/estado-del-servicio/'],
  },
  en: {
    name: 'English',
    home: '/en/', routes: '/en/routes/', locations: '/en/locations/',
    others: ['/en/observations/', '/en/methodology/', '/en/sources-and-licenses/', '/en/privacy-and-terms/', '/en/service-status/'],
  },
  fr: {
    name: 'Français',
    home: '/fr/', routes: '/fr/itineraires/', locations: '/fr/lieux/',
    others: ['/fr/observations/', '/fr/methodologie/', '/fr/sources-et-licences/', '/fr/confidentialite-et-conditions/', '/fr/etat-du-service/'],
  },
  de: {
    name: 'Deutsch',
    home: '/de/', routes: '/de/routen/', locations: '/de/orte/',
    others: ['/de/beobachtungen/', '/de/methodik/', '/de/quellen-und-lizenzen/', '/de/datenschutz-und-bedingungen/', '/de/dienststatus/'],
  },
} as const

type Locale = keyof typeof locales

const codes = Object.keys(locales) as Locale[]

// 320 px, and a 1280 px window at 200 % zoom, which leaves 640 CSS px.
const narrowViewports = [{ width: 320, height: 800 }, { width: 640, height: 400 }]

async function activateByKeyboard(page: Page, target: Locator) {
  await target.focus()
  await expect(target).toBeFocused()
  expect(await target.evaluate(element => getComputedStyle(element).outlineStyle)).not.toBe('none')
  await page.keyboard.press('Enter')
}

async function chooseLanguage(page: Page, locale: Locale) {
  const banner = page.getByRole('banner')
  await activateByKeyboard(page, banner.locator('.language-switch > summary'))
  await activateByKeyboard(page, banner.getByRole('link', { name: locales[locale].name, exact: true }))
}

async function expectFits(page: Page, label: string) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  expect(overflow, label).toBeLessThanOrEqual(0)
}

for (const locale of codes) {
  const { home, routes, locations, others } = locales[locale]

  test(`${locale}: every section declares its language, fits narrow and zoomed viewports and passes Axe`, ready, async ({ page }, testInfo) => {
    test.slow()
    for (const colorScheme of ['light', 'dark'] as const) {
      // The scheme is set before loading: switching it on a loaded page lets
      // Axe sample colours halfway through their transition.
      await page.emulateMedia({ colorScheme })
      for (const path of [home, routes, locations, ...others]) {
        await page.goto(path)
        await expect(page.locator('html'), path).toHaveAttribute('lang', locale)
        await expect(page.getByRole('main').getByRole('heading', { level: 1 }), path).toBeVisible()
        for (const viewport of narrowViewports) {
          await page.setViewportSize(viewport)
          await expectFits(page, `${path} at ${viewport.width} px`)
          const { violations } = await new AxeBuilder({ page }).analyze()
          expect(await evaluateAxeViolations(testInfo, violations), `${path} ${colorScheme} at ${viewport.width} px`).toEqual([])
        }
      }
    }
  })

  test(`${locale}: changing language by keyboard keeps the query and fragment of routes and locations`, ready, async ({ page }) => {
    const state = '?maxDurationMinutes=240&probe=1#probe'
    for (const section of ['routes', 'locations'] as const) {
      for (const target of codes.filter(code => code !== locale)) {
        await page.goto(`${locales[locale][section]}${state}`)
        await expect(page.getByRole('banner').locator('button[data-theme-preference]')).toBeVisible()
        await chooseLanguage(page, target)
        await expect(page).toHaveURL(new URL(`${locales[target][section]}${state}`, page.url()).href)
        await expect(page.locator('html')).toHaveAttribute('lang', target)
      }
    }
  })

  test.describe(`${locale} without JavaScript at 320 px`, () => {
    test.use({ javaScriptEnabled: false, viewport: { width: 320, height: 800 } })

    test(`${locale}: opens the language menu and reaches every other home page`, ready, async ({ page }) => {
      for (const target of codes.filter(code => code !== locale)) {
        await page.goto(home)
        await chooseLanguage(page, target)
        await expect(page).toHaveURL(new URL(locales[target].home, page.url()).href)
        await expect(page.locator('html')).toHaveAttribute('lang', target)
        await expectFits(page, locales[target].home)
      }
    })
  })
}
