import type { Locale } from '../i18n/messages'
import { observationPaths } from '../observationhistory/messages'
import { methodologyPaths } from '../trustandmethodology/messages'
import { privacyPaths } from '../trustandmethodology/privacy-messages'
import { sourcePaths } from '../trustandmethodology/source-messages'
import { serviceStatusPaths } from '../trustandmethodology/status-messages'

/** A public section the site chrome links to. */
export type Section = 'home' | 'routes' | 'locations' | 'observations' | 'methodology' | 'sources' | 'privacy' | 'status'

/**
 * How the visited page relates to its section, as its aria-current token: the
 * section entry itself, or a page within it such as a route detail, which the
 * section link denotes without being that page.
 */
export type SectionPosition = 'page' | 'location'

/** What the site chrome needs to know about the visited path. */
export type SitePage = {
  locale: Locale
  /** The section the path belongs to; unrecognized paths belong to none. */
  section?: Section
  position: SectionPosition
  /** The equivalent page in the other locale, without query or fragment. */
  alternatePath: string
  /** Whether the page keeps its state in the address, so a language change may carry it after hydration. */
  carriesAddressState: boolean
}

/** Section entry paths in both public locales. */
export const sectionPaths: Record<Section, Record<Locale, string>> = {
  home: { gl: '/', es: '/es/' },
  routes: { gl: '/rutas/', es: '/es/rutas/' },
  locations: { gl: '/localizacions/', es: '/es/localizaciones/' },
  observations: observationPaths,
  methodology: methodologyPaths,
  sources: sourcePaths,
  privacy: privacyPaths,
  status: serviceStatusPaths,
}

const addressStateSections: ReadonlySet<Section> = new Set(['routes', 'locations'])

const otherLocale = (locale: Locale): Locale => (locale === 'gl' ? 'es' : 'gl')

const sectionEntries = new Map<string, { locale: Locale, section: Section }>(
  (Object.entries(sectionPaths) as [Section, Record<Locale, string>][]).flatMap(([section, paths]) =>
    (['gl', 'es'] as const).map((locale) => [paths[locale], { locale, section }] as const)),
)

/**
 * Recognizes section entries and route detail paths by whole segments, with
 * or without a trailing slash. Any other path keeps its locale, belongs to no
 * section and offers the other locale's home as its equivalent.
 */
export function sitePageOf(path: string): SitePage {
  const normalized = path.endsWith('/') ? path : `${path}/`
  const entry = sectionEntries.get(normalized)
  if (entry) {
    return {
      locale: entry.locale,
      section: entry.section,
      position: 'page',
      alternatePath: sectionPaths[entry.section][otherLocale(entry.locale)],
      carriesAddressState: addressStateSections.has(entry.section),
    }
  }

  const segments = normalized.split('/').slice(1, -1)
  const locale: Locale = segments[0] === 'es' ? 'es' : 'gl'
  const [section, routeId, ...rest] = locale === 'es' ? segments.slice(1) : segments
  if (section === 'rutas' && routeId && rest.length === 0) {
    return {
      locale,
      section: 'routes',
      position: 'location',
      alternatePath: `${sectionPaths.routes[otherLocale(locale)]}${routeId}/`,
      carriesAddressState: false,
    }
  }

  return { locale, position: 'page', alternatePath: sectionPaths.home[otherLocale(locale)], carriesAddressState: false }
}
