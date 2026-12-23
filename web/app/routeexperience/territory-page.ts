/** Words, document head and breadcrumbs of one territory page. */
import type { Locale } from '../i18n/messages'
import { byLocale } from '../i18n/locales'
import { siteChromeMessages } from '../sitechrome/messages'
import { siteHead, type Breadcrumb } from '../sitechrome/site-head'
import { cataloguePath } from './navigation-query'
import { routeFactFormat, type DisplayText } from './route-facts'
import { territoryPath, territorySlug, type TerritoryView } from './territory'
import { territoryMessages } from './territory-messages'

type Shown = Omit<TerritoryView<unknown>, 'routes' | 'places'>

const fill = (template: string, values: Record<string, string>) =>
  template.replace(/\{(\w+)\}/g, (placeholder, key: string) => values[key] ?? placeholder)

export function territoryTitle(locale: Locale, { province, concello }: Pick<Shown, 'province' | 'concello'>): string {
  const text = territoryMessages[locale]
  if (concello !== undefined) {
    return fill(text.concelloTitle, { name: concello })
  }
  return province === undefined ? text.indexTitle : fill(text.provinceTitle, { name: province })
}

/** The number of routes and their distance and duration ranges. */
export function territoryFacts(locale: Locale, { count, distance, duration }: Shown) {
  const format = routeFactFormat(locale)
  const span = ([min, max]: [number, number], value: (measure: number) => string) =>
    (value(min) === value(max) ? value(min) : fill(territoryMessages[locale].range, { min: value(min), max: value(max) }))
  return { routes: String(count), distance: span(distance, format.distance), duration: span(duration, format.duration) }
}

/** The catalogue, the territory index and the places down to the shown one, which ends the trail. */
export function territoryBreadcrumbs(locale: Locale, { province, concello }: Shown): (Breadcrumb & Pick<DisplayText, 'lang'>)[] {
  const places = [province, concello].filter((name) => name !== undefined)
  return [
    { name: siteChromeMessages[locale].sections.routes, path: cataloguePath(locale) },
    { name: territoryMessages[locale].index, path: territoryPath(locale, []) },
    ...places.map((name, index) => ({
      name,
      lang: 'gl' as const,
      path: territoryPath(locale, places.slice(0, index + 1).map(territorySlug)),
    })),
  ]
}

export function territoryHead(locale: Locale, view: Shown) {
  const text = territoryMessages[locale]
  const facts = territoryFacts(locale, view)
  return siteHead({
    locale,
    title: territoryTitle(locale, view),
    description: fill(text.description, {
      routes: view.count === 1 ? text.one : fill(text.many, { count: facts.routes }),
      place: view.concello ?? view.province ?? text.everywhere,
      distance: facts.distance,
      duration: facts.duration,
    }),
    paths: byLocale((target) => territoryPath(target, view.segments)),
    breadcrumbs: territoryBreadcrumbs(locale, view),
  })
}

