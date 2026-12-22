/**
 * Locale presentation of published route facts shared by the catalogue cards
 * and the route detail: exact editorial duration, distance, ascent and the
 * reviewed-Spanish-or-Galician choice of editorial text.
 */
import type { LocalizedText, RouteDetail, RouteSummary, SourceName } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { formatCalendarDay, numberLocales } from '../i18n/numeric-format'

export { numberLocales }

/**
 * Route text to render with the language it is actually written in: absent
 * when it is the interface's own, empty when it is undetermined.
 */
export type DisplayText = { text: string; lang?: Locale | '' }

/** Formatters for one interface locale. */
export type RouteFactFormat = {
  /** Exact editorial duration; it is never rounded to evaluator hours. */
  duration(minutes: number): string
  distance(meters: number): string
  ascent(meters: number): string
  /** Numeric calendar day of a YYYY-MM-DD source date, without time-zone shift. */
  calendarDay(day: string): string
}

/**
 * Chooses the reviewed Spanish text in the Spanish interface, otherwise the
 * Galician text marked as Galician. A source name keeps its own language.
 * There is no automatic translation.
 */
export function displayText(text: LocalizedText | SourceName, locale: Locale): DisplayText {
  if ('lang' in text) {
    return text.lang === locale ? { text: text.text } : { text: text.text, lang: text.lang === 'und' ? '' : text.lang }
  }
  if (locale === 'es' && text.es !== undefined) {
    return { text: text.es }
  }
  return locale === 'gl' ? { text: text.gl } : { text: text.gl, lang: 'gl' }
}

/** A route's name, with the readable form that only a synced route has. */
export type NamedRoute = { name: LocalizedText | SourceName, displayName?: string }

/** Names a route: the readable form of a source name, in that name's language, or its editorial text. */
export function displayRouteName(route: NamedRoute, locale: Locale): DisplayText {
  const name = displayText(route.name, locale)
  return route.displayName === undefined ? name : { ...name, text: route.displayName }
}

/** Tells which Camiño a stage belongs to, or undefined when the route is not a stage. */
export function stageText(route: RouteSummary | RouteDetail, locale: Locale): string | undefined {
  if (route.origin !== 'synced' || route.camino === undefined) {
    return undefined
  }
  const text = messages[locale].stage
  return text.of.replace('{camino}', text.caminos[route.camino])
}

/** Builds the fact formatters for one interface locale. */
export function routeFactFormat(locale: Locale): RouteFactFormat {
  const units = messages[locale].routeFacts.units
  const distance = new Intl.NumberFormat(numberLocales[locale], { maximumFractionDigits: 1 })
  const ascent = new Intl.NumberFormat(numberLocales[locale], { maximumFractionDigits: 0 })
  return {
    duration(minutes) {
      const wholeHours = Math.floor(minutes / 60)
      const remainder = minutes % 60
      if (wholeHours === 0) {
        return `${remainder} ${units.minutes}`
      }
      return remainder === 0
        ? `${wholeHours} ${units.hours}`
        : `${wholeHours} ${units.hours} ${remainder} ${units.minutes}`
    },
    distance: (meters) => `${distance.format(meters / 1000)} ${units.kilometres}`,
    ascent: (meters) => `${ascent.format(meters)} ${units.metres}`,
    calendarDay: (day) => formatCalendarDay(day, locale),
  }
}
