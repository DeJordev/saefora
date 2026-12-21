/**
 * The interface locales and which of them have pages.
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
