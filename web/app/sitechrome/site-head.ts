import { messages, type Locale } from '../i18n/messages'
import { publishedLocales } from '../i18n/locales'

/** Public origin every canonical and alternate address points to. */
export const siteOrigin = 'https://saefora.com'

const openGraphLocales: Record<Locale, string> = {
  gl: 'gl_ES',
  es: 'es_ES',
  en: 'en_GB',
  fr: 'fr_FR',
  de: 'de_DE',
}

// The one image every page shares, drawn by scripts/generate-share-image.mjs.
const shareImage = { path: '/share-image.png', width: '1200', height: '630' }

/** One step of a page's breadcrumbs: the text shown and the path of its page, when it has one. */
export type Breadcrumb = { name: string, path?: string }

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
  /** Adds BreadcrumbList structured data equal to the breadcrumbs the page shows, itself last. */
  breadcrumbs?: readonly Breadcrumb[]
}

// Names may come from an open source, so none may close its script element.
function structuredData(data: Record<string, unknown>) {
  return {
    type: 'application/ld+json' as const,
    innerHTML: JSON.stringify({ '@context': 'https://schema.org', ...data }).replaceAll('<', '\\u003c'),
  }
}

/**
 * Builds the head conventions shared by every prerendered page: language,
 * title, description, canonical, the alternates of the published locales plus
 * x-default, and basic Open Graph with the site's share image.
 */
export function siteHead({ locale, title, description, paths, website = false, breadcrumbs }: SiteHeadInput) {
  const brand = messages[locale].brand
  const fullTitle = `${title} · ${brand}`
  const url = `${siteOrigin}${paths[locale]}`
  return {
    title: fullTitle,
    htmlAttrs: { lang: locale },
    link: [
      { rel: 'canonical' as const, href: url },
      ...publishedLocales.map((language) => (
        { rel: 'alternate' as const, hreflang: language, href: `${siteOrigin}${paths[language]}` })),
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
      ...publishedLocales.filter((language) => language !== locale).map((language) => (
        { property: 'og:locale:alternate', content: openGraphLocales[language] })),
      { property: 'og:image', content: `${siteOrigin}${shareImage.path}` },
      { property: 'og:image:width', content: shareImage.width },
      { property: 'og:image:height', content: shareImage.height },
      { property: 'og:image:alt', content: messages[locale].shareImageAlt },
      { name: 'twitter:card', content: 'summary_large_image' },
    ],
    script: [
      ...(website ? [structuredData({ '@type': 'WebSite', 'name': brand, 'url': url, 'inLanguage': locale })] : []),
      ...(breadcrumbs
        ? [structuredData({
            '@type': 'BreadcrumbList',
            'itemListElement': breadcrumbs.map(({ name, path }, index) => (
              { '@type': 'ListItem', 'position': index + 1, name, ...(path && { item: `${siteOrigin}${path}` }) })),
          })]
        : []),
    ],
  }
}
