import { describe, expect, it } from 'vitest'

import { siteHead } from '../app/sitechrome/site-head'

const paths = {
  gl: '/fontes-e-licenzas/',
  es: '/es/fuentes-y-licencias/',
  en: '/en/sources-and-licenses/',
  fr: '/fr/sources-et-licences/',
  de: '/de/quellen-und-lizenzen/',
}

describe('site head conventions', () => {
  it('declares language, branded title, canonical and the per-locale and x-default alternates', () => {
    const head = siteHead({ locale: 'es', title: 'Fuentes y licencias', description: 'Fuentes de datos.', paths })

    expect(head.title).toBe('Fuentes y licencias · Sae Fora')
    expect(head.htmlAttrs).toEqual({ lang: 'es' })
    expect(head.link).toEqual([
      { rel: 'canonical', href: 'https://saefora.com/es/fuentes-y-licencias/' },
      { rel: 'alternate', hreflang: 'gl', href: 'https://saefora.com/fontes-e-licenzas/' },
      { rel: 'alternate', hreflang: 'es', href: 'https://saefora.com/es/fuentes-y-licencias/' },
      { rel: 'alternate', hreflang: 'en', href: 'https://saefora.com/en/sources-and-licenses/' },
      { rel: 'alternate', hreflang: 'fr', href: 'https://saefora.com/fr/sources-et-licences/' },
      { rel: 'alternate', hreflang: 'de', href: 'https://saefora.com/de/quellen-und-lizenzen/' },
      { rel: 'alternate', hreflang: 'x-default', href: 'https://saefora.com/fontes-e-licenzas/' },
    ])
  })

  it('describes the page and repeats it as basic Open Graph with the share image', () => {
    const head = siteHead({ locale: 'gl', title: 'Fontes e licenzas', description: 'Fontes de datos.', paths })

    expect(head.meta).toEqual([
      { name: 'description', content: 'Fontes de datos.' },
      { property: 'og:type', content: 'website' },
      { property: 'og:site_name', content: 'Sae Fora' },
      { property: 'og:title', content: 'Fontes e licenzas · Sae Fora' },
      { property: 'og:description', content: 'Fontes de datos.' },
      { property: 'og:url', content: 'https://saefora.com/fontes-e-licenzas/' },
      { property: 'og:locale', content: 'gl_ES' },
      { property: 'og:locale:alternate', content: 'es_ES' },
      { property: 'og:locale:alternate', content: 'en_GB' },
      { property: 'og:locale:alternate', content: 'fr_FR' },
      { property: 'og:locale:alternate', content: 'de_DE' },
      { property: 'og:image', content: 'https://saefora.com/share-image.png' },
      { property: 'og:image:width', content: '1200' },
      { property: 'og:image:height', content: '630' },
      { property: 'og:image:alt', content: 'Isotipo de Sae Fora: un monte baixo o sol e a liña do horizonte.' },
      { name: 'twitter:card', content: 'summary_large_image' },
    ])
  })

  it('adds WebSite structured data only when asked for by the home page', () => {
    const page = siteHead({ locale: 'gl', title: 'Fontes e licenzas', description: 'Fontes de datos.', paths })
    const home = siteHead({ locale: 'gl', title: 'Inicio', description: 'Portada.', paths: { gl: '/', es: '/es/', en: '/en/', fr: '/fr/', de: '/de/' }, website: true })

    expect(page.script).toEqual([])
    expect(home.script).toHaveLength(1)
    expect(home.script[0]?.type).toBe('application/ld+json')
    expect(JSON.parse(home.script[0]?.innerHTML ?? '')).toEqual({
      '@context': 'https://schema.org',
      '@type': 'WebSite',
      'name': 'Sae Fora',
      'url': 'https://saefora.com/',
      'inLanguage': 'gl',
    })
  })

  it('describes the breadcrumbs of a page in order, without letting a name close the script', () => {
    const head = siteHead({
      locale: 'gl', title: 'Fontes', description: 'Fontes de datos.', paths,
      breadcrumbs: [{ name: 'Rutas', path: '/rutas/' }, { name: '</script><b>Río', path: '/rutas/x/' }],
    })

    expect(head.script).toHaveLength(1)
    expect(head.script[0]?.innerHTML).not.toContain('<')
    expect(JSON.parse(head.script[0]?.innerHTML ?? '')).toEqual({
      '@context': 'https://schema.org',
      '@type': 'BreadcrumbList',
      'itemListElement': [
        { '@type': 'ListItem', 'position': 1, 'name': 'Rutas', 'item': 'https://saefora.com/rutas/' },
        { '@type': 'ListItem', 'position': 2, 'name': '</script><b>Río', 'item': 'https://saefora.com/rutas/x/' },
      ],
    })
  })
})
