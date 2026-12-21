import { describe, expect, it } from 'vitest'

import { locales, publishedLocales } from '../app/i18n/locales'
import { formatCalendarDay } from '../app/i18n/numeric-format'
import { detailPath } from '../app/routeexperience/navigation-query'
import { displayText } from '../app/routeexperience/route-facts'
import { siteHead } from '../app/sitechrome/site-head'
import { sectionPaths, sitePageOf } from '../app/sitechrome/site-pages'

const ROUTE_ID = '2b1c9a52-4f0e-4d8a-9a43-0f6c1a2b3c4d'
const unpublished = ['en', 'fr', 'de'] as const

describe('supported locales', () => {
  it('publishes only Galician and Spanish while the other three have no pages', () => {
    expect(locales).toEqual(['gl', 'es', 'en', 'fr', 'de'])
    expect(publishedLocales).toEqual(['gl', 'es'])
  })

  it('translates every section slug', () => {
    expect(Object.values(sectionPaths).map(({ en, fr, de }) => [en, fr, de])).toEqual([
      ['/en/', '/fr/', '/de/'],
      ['/en/routes/', '/fr/itineraires/', '/de/routen/'],
      ['/en/locations/', '/fr/lieux/', '/de/orte/'],
      ['/en/observations/', '/fr/observations/', '/de/beobachtungen/'],
      ['/en/methodology/', '/fr/methodologie/', '/de/methodik/'],
      ['/en/sources-and-licenses/', '/fr/sources-et-licences/', '/de/quellen-und-lizenzen/'],
      ['/en/privacy-and-terms/', '/fr/confidentialite-et-conditions/', '/de/datenschutz-und-bedingungen/'],
      ['/en/service-status/', '/fr/etat-du-service/', '/de/dienststatus/'],
    ])
  })

  it.each(locales)('recognizes every %s section entry and route detail', (locale) => {
    for (const [section, paths] of Object.entries(sectionPaths)) {
      expect(sitePageOf(paths[locale])).toMatchObject({ locale, section, alternatePaths: paths })
    }
    expect(sitePageOf(detailPath(locale, ROUTE_ID))).toMatchObject({
      locale,
      section: 'routes',
      position: 'location',
      alternatePaths: Object.fromEntries(locales.map((other) => [other, detailPath(other, ROUTE_ID)])),
    })
  })

  it.each(unpublished)('offers the home of each language from an unknown %s path', (locale) => {
    expect(sitePageOf(`/${locale}/nope/`)).toMatchObject({ locale, alternatePaths: sectionPaths.home })
  })

  it.each(unpublished)('shows the Galician editorial text, marked as such, in %s', (locale) => {
    expect(displayText({ gl: 'Fraga', es: 'Bosque' }, locale)).toEqual({ text: 'Fraga', lang: 'gl' })
    expect(displayText({ text: 'Ruta da Fraga', lang: 'gl' }, locale)).toEqual({ text: 'Ruta da Fraga', lang: 'gl' })
    expect(displayText({ text: 'Camino Francés', lang: 'es' }, locale)).toEqual({ text: 'Camino Francés', lang: 'es' })
    expect(displayText({ text: 'PR-G 170', lang: 'und' }, locale)).toEqual({ text: 'PR-G 170', lang: '' })
  })

  it('orders numeric calendar days by the conventions of each new language', () => {
    expect(unpublished.map((locale) => formatCalendarDay('2026-12-21', locale)))
      .toEqual(['21/12/2026', '21/12/2026', '21.12.2026'])
  })

  it('keeps head alternates to the published pages and names each Open Graph locale', () => {
    const ogLocales = unpublished.map((locale) => {
      const head = siteHead({ locale, title: 't', description: 'd', paths: sectionPaths.routes })
      expect(head.link.map((link) => ('hreflang' in link ? link.hreflang : link.rel)))
        .toEqual(['canonical', 'gl', 'es', 'x-default'])
      return head.meta.filter((meta) => meta.property?.startsWith('og:locale')).map((meta) => meta.content)
    })

    expect(ogLocales).toEqual([
      ['en_GB', 'gl_ES', 'es_ES'],
      ['fr_FR', 'gl_ES', 'es_ES'],
      ['de_DE', 'gl_ES', 'es_ES'],
    ])
  })
})
