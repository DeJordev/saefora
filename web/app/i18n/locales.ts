/**
 * The interface locales, which of them have pages, and the stand-in copy of
 * those that do not have their own translations.
 */

/** Every locale the code accepts. Galician is the canonical one. */
export const locales = ['gl', 'es', 'en', 'fr', 'de'] as const

/** One supported interface locale. */
export type Locale = typeof locales[number]

/**
 * Locales with pages. Only these are offered to visitors and search engines,
 * through the language switch and the head alternates.
 */
export const publishedLocales: readonly Locale[] = ['gl', 'es']

/** Builds one value for every supported locale. */
export function byLocale<T>(value: (locale: Locale) => T): Record<Locale, T> {
  return Object.fromEntries(locales.map((locale) => [locale, value(locale)])) as Record<Locale, T>
}

/**
 * Completes a copy table with the Galician source under `en`, `fr` and `de`,
 * which have no translation yet. A locale must not be published while it
 * reads this stand-in.
 */
export function withGalicianFallback<T extends { gl: unknown, es: unknown }>(table: T): T & Record<'en' | 'fr' | 'de', T['gl']> {
  return { ...table, en: table.gl, fr: table.gl, de: table.gl }
}
