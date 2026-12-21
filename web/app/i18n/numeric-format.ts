/**
 * Locale choices for numbers and numeric calendar days, independent of any
 * experience: callers own their units and wording.
 */
import type { Locale } from './messages'

/**
 * Number locales per interface locale. Browsers without Galician ICU data
 * would otherwise fall back to English separators; Spanish shares Galician
 * numeric conventions.
 */
export const numberLocales: Record<Locale, string[]> = {
  gl: ['gl', 'es'],
  es: ['es'],
  en: ['en-GB'],
  fr: ['fr'],
  de: ['de'],
}

/**
 * Formats a YYYY-MM-DD calendar day numerically in the interface locale. It
 * never shifts the day by the host or Europe/Madrid time zone.
 */
export function formatCalendarDay(day: string, locale: Locale): string {
  // Numeric parts avoid Spanish month names under the Galician ICU fallback.
  const calendar = new Intl.DateTimeFormat(numberLocales[locale], {
    timeZone: 'UTC', day: 'numeric', month: 'numeric', year: 'numeric',
  })
  const [year, month, date] = day.split('-').map(Number)
  return calendar.format(Date.UTC(year!, month! - 1, date!))
}
