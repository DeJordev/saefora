import { byLocale, locales, type Locale } from '../i18n/locales'
import { locationPaths } from '../locationexperience/messages'
import { observationPaths } from '../observationhistory/messages'
import { cataloguePath } from '../routeexperience/navigation-query'
import { TERRITORY_PATHS } from '../routeexperience/territory'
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
  /** The equivalent page in each locale, without query or fragment. */
  alternatePaths: Record<Locale, string>
  /** Whether the page keeps its state in the address, so a language change may carry it after hydration. */
  carriesAddressState: boolean
}

/** Section entry paths in every locale. */
export const sectionPaths: Record<Section, Record<Locale, string>> = {
  home: { gl: '/', es: '/es/', en: '/en/', fr: '/fr/', de: '/de/' },
  routes: byLocale(cataloguePath),
  locations: locationPaths,
  observations: observationPaths,
  methodology: methodologyPaths,
  sources: sourcePaths,
  privacy: privacyPaths,
  status: serviceStatusPaths,
}

const addressStateSections: ReadonlySet<Section> = new Set(['routes', 'locations'])

const sectionEntries = new Map<string, { locale: Locale, section: Section }>(
  (Object.entries(sectionPaths) as [Section, Record<Locale, string>][]).flatMap(([section, paths]) =>
    locales.map((locale) => [paths[locale], { locale, section }] as const)),
)

/**
 * Recognizes section entries, route detail and territory paths by whole segments, with
 * or without a trailing slash. Any other path keeps its locale, belongs to no
 * section and offers each locale's home as its equivalent.
 */
export function sitePageOf(path: string): SitePage {
  const normalized = path.endsWith('/') ? path : `${path}/`
  const entry = sectionEntries.get(normalized)
  if (entry) {
    return {
      locale: entry.locale,
      section: entry.section,
      position: 'page',
      alternatePaths: sectionPaths[entry.section],
      carriesAddressState: addressStateSections.has(entry.section),
    }
  }

  const prefix = normalized.split('/')[1]
  const locale = locales.find((candidate) => candidate !== 'gl' && candidate === prefix) ?? 'gl'
  const catalogue = cataloguePath(locale)
  const routeId = normalized.startsWith(catalogue) ? normalized.slice(catalogue.length, -1) : ''
  if (routeId && !routeId.includes('/')) {
    return {
      locale,
      section: 'routes',
      position: 'location',
      alternatePaths: byLocale((target) => `${cataloguePath(target)}${routeId}/`),
      carriesAddressState: false,
    }
  }

  const territories = TERRITORY_PATHS[locale]
  if (normalized.startsWith(territories)) {
    const rest = normalized.slice(territories.length)
    return {
      locale,
      section: 'routes',
      position: 'location',
      alternatePaths: byLocale((target) => `${TERRITORY_PATHS[target]}${rest}`),
      carriesAddressState: false,
    }
  }

  return { locale, position: 'page', alternatePaths: sectionPaths.home, carriesAddressState: false }
}
