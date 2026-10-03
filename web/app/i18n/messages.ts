/** Supported public locales. */
export type Locale = 'gl' | 'es'

/**
 * Canonical Galician and semantically equivalent Spanish interface strings.
 * Components must not define visitor-facing strings.
 */
export const messages = {
  gl: {
    brand: 'Sae Fora',
    presentation: 'Información meteorolóxica para escoller rutas de sendeirismo e entender as condicións previstas.',
    entry: {
      catalogueLink: 'Ir ao catálogo de rutas',
    },
    service: {
      available: 'O servizo está dispoñible.',
      loading: 'Comprobando a dispoñibilidade do servizo.',
      unavailable: 'O servizo non está dispoñible neste momento.',
    },
    catalogue: {
      title: 'Rutas de sendeirismo',
      loading: 'Cargando as rutas.',
      empty: 'Aínda non hai rutas dispoñibles no catálogo.',
      error: 'Non foi posible cargar as rutas. Téntao de novo.',
      retry: 'Reintentar',
      loaded: 'Rutas cargadas.',
      moreRemaining: 'Hai máis rutas no catálogo que non se amosan aquí.',
      facts: {
        duration: 'Duración prevista',
        distance: 'Distancia',
        ascent: 'Desnivel positivo',
      },
      units: {
        hours: 'h',
        minutes: 'min',
        kilometres: 'km',
        metres: 'm',
      },
    },
  },
  es: {
    brand: 'Sae Fora',
    presentation: 'Información meteorológica para elegir rutas de senderismo y entender las condiciones previstas.',
    entry: {
      catalogueLink: 'Ir al catálogo de rutas',
    },
    service: {
      available: 'El servicio está disponible.',
      loading: 'Comprobando la disponibilidad del servicio.',
      unavailable: 'El servicio no está disponible en este momento.',
    },
    catalogue: {
      title: 'Rutas de senderismo',
      loading: 'Cargando las rutas.',
      empty: 'Todavía no hay rutas disponibles en el catálogo.',
      error: 'No ha sido posible cargar las rutas. Inténtalo de nuevo.',
      retry: 'Reintentar',
      loaded: 'Rutas cargadas.',
      moreRemaining: 'Hay más rutas en el catálogo que no se muestran aquí.',
      facts: {
        duration: 'Duración prevista',
        distance: 'Distancia',
        ascent: 'Desnivel positivo',
      },
      units: {
        hours: 'h',
        minutes: 'min',
        kilometres: 'km',
        metres: 'm',
      },
    },
  },
} as const
