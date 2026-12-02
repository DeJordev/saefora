import { messages, type Locale } from '../i18n/messages'

/** Public origin every canonical and alternate address points to. */
export const siteOrigin = 'https://saefora.com'

const openGraphLocales: Record<Locale, string> = { gl: 'gl_ES', es: 'es_ES' }

/** The translated head facts of one prerendered page. */
export type SiteHeadInput = {
  locale: Locale
  /** The page's own title, to which the brand is appended. */
  title: string
  description: string
  /** The page's path in each locale; Galician is also the x-default. */
  paths: Record<Locale, string>
  /** Adds the WebSite structured data, which only the home page declares. */
  website?: boolean
}

/**
 * Builds the head conventions shared by every prerendered page: language,
 * title, description, canonical, gl/es/x-default alternates and basic Open
 * Graph without an image.
 */
export function siteHead({ locale, title, description, paths, website = false }: SiteHeadInput) {
  const brand = messages[locale].brand
  const fullTitle = `${title} · ${brand}`
  const url = `${siteOrigin}${paths[locale]}`
  const other: Locale = locale === 'gl' ? 'es' : 'gl'
  return {
    title: fullTitle,
    htmlAttrs: { lang: locale },
    link: [
      { rel: 'canonical' as const, href: url },
      { rel: 'alternate' as const, hreflang: 'gl', href: `${siteOrigin}${paths.gl}` },
      { rel: 'alternate' as const, hreflang: 'es', href: `${siteOrigin}${paths.es}` },
      { rel: 'alternate' as const, hreflang: 'x-default', href: `${siteOrigin}${paths.gl}` },
    ],
    meta: [
      { name: 'description', content: description },
      { property: 'og:type', content: 'website' },
      { property: 'og:site_name', content: brand },
      { property: 'og:title', content: fullTitle },
      { property: 'og:description', content: description },
      { property: 'og:url', content: url },
      { property: 'og:locale', content: openGraphLocales[locale] },
      { property: 'og:locale:alternate', content: openGraphLocales[other] },
    ],
    script: website
      ? [{
          type: 'application/ld+json' as const,
          innerHTML: JSON.stringify({
            '@context': 'https://schema.org',
            '@type': 'WebSite',
            'name': brand,
            'url': url,
            'inLanguage': locale,
          }),
        }]
      : [],
  }
}
