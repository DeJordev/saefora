import type { Locale } from '../i18n/messages'

/** Returns the locale a public path belongs to: Spanish under /es/, otherwise Galician. */
export function localeOfPath(path: string): Locale {
  return path === '/es' || path.startsWith('/es/') ? 'es' : 'gl'
}
