/** Supported public locales for the initial bilingual shell. */
export type Locale = 'gl' | 'es'

/**
 * Canonical Galician and semantically equivalent Spanish strings for service
 * availability feedback. Components must not define visitor-facing strings.
 */
export const messages = {
  gl: {
    service: {
      available: 'O servizo está dispoñible.',
      loading: 'Comprobando a dispoñibilidade do servizo.',
      unavailable: 'O servizo non está dispoñible neste momento.',
    },
  },
  es: {
    service: {
      available: 'El servicio está disponible.',
      loading: 'Comprobando la disponibilidad del servicio.',
      unavailable: 'El servicio no está disponible en este momento.',
    },
  },
} as const
