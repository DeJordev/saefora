/**
 * Locale presentation of published route facts shared by the catalogue cards
 * and the route detail: exact editorial duration, distance, ascent and the
 * reviewed-Spanish-or-Galician choice of editorial text.
 */
import type { LocalizedText } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'

/**
 * Number locales per interface locale. Browsers without Galician ICU data
 * would otherwise fall back to English separators; Spanish shares Galician
 * numeric conventions.
 */
export const numberLocales: Record<Locale, string[]> = { gl: ['gl', 'es'], es: ['es'] }

/** Editorial text to render with the language it is actually written in. */
export type DisplayText = { text: string; lang?: 'gl' }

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
 * Galician text marked as Galician. There is no automatic translation.
 */
export function displayText(text: LocalizedText, locale: Locale): DisplayText {
  if (locale === 'gl') {
    return { text: text.gl }
  }
  return text.es === undefined ? { text: text.gl, lang: 'gl' } : { text: text.es }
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
    calendarDay(day) {
      // Numeric parts avoid Spanish month names under the Galician ICU
      // fallback; UTC keeps the source calendar day.
      const calendar = new Intl.DateTimeFormat(numberLocales[locale], {
        timeZone: 'UTC', day: 'numeric', month: 'numeric', year: 'numeric',
      })
      const [year, month, date] = day.split('-').map(Number)
      return calendar.format(Date.UTC(year!, month! - 1, date!))
    },
  }
}
