/** Supported public locales for the initial bilingual shell. */
export type Locale = 'gl' | 'es'

/**
 * Canonical Galician and semantically equivalent Spanish strings for the
 * bilingual shell. Components must not define visitor-facing strings.
 */
export const messages = {
  gl: {
    brand: 'Sae Fora',
    presentation: 'Información meteorolóxica para planificar actividades ao aire libre con máis seguridade.',
    service: {
      available: 'O servizo está dispoñible.',
      loading: 'Comprobando a dispoñibilidade do servizo.',
      unavailable: 'O servizo non está dispoñible neste momento.',
    },
  },
  es: {
    brand: 'Sae Fora',
    presentation: 'Información meteorológica para planificar actividades al aire libre con mayor seguridad.',
    service: {
      available: 'El servicio está disponible.',
      loading: 'Comprobando la disponibilidad del servicio.',
      unavailable: 'El servicio no está disponible en este momento.',
    },
  },
} as const
