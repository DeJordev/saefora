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
      filteredEmpty: 'Non hai rutas que se axusten á duración máxima escollida.',
      error: 'Non foi posible cargar as rutas. Téntao de novo.',
      retry: 'Reintentar',
      loaded: 'Rutas cargadas.',
      moreRemaining: 'Hai máis rutas no catálogo que non se amosan aquí.',
      loadMore: 'Cargar máis',
      loadingMore: 'Cargando máis rutas.',
      moreError: 'Non foi posible cargar máis rutas. Téntao de novo.',
      noMore: 'Non hai máis rutas.',
      duration: {
        label: 'Duración máxima',
        any: 'Calquera duración',
        limits: { 120: 'Ata 2 h', 240: 'Ata 4 h', 360: 'Ata 6 h', 480: 'Ata 8 h' },
      },
    },
    detail: {
      title: 'Ruta de sendeirismo',
      loading: 'Cargando a ruta.',
      loaded: 'Ruta cargada.',
      unavailable: 'Esta ruta non está dispoñible.',
      error: 'Non foi posible cargar a ruta. Téntao de novo.',
      retry: 'Reintentar',
      catalogueLink: 'Volver ao catálogo de rutas',
      accessReviewed: 'Última revisión do acceso',
      accessNote: 'É a data da última revisión rexistrada do acceso; non garante que hoxe se poida acceder nin que a ruta sexa segura.',
      attribution: 'Autoría e fonte',
    },
    calendar: {
      /** Sunday first, matching Date#getUTCDay. */
      weekdays: ['domingo', 'luns', 'martes', 'mércores', 'xoves', 'venres', 'sábado'],
    },
    routeFacts: {
      duration: 'Duración prevista',
      distance: 'Distancia',
      ascent: 'Desnivel positivo',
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
      filteredEmpty: 'No hay rutas que se ajusten a la duración máxima elegida.',
      error: 'No ha sido posible cargar las rutas. Inténtalo de nuevo.',
      retry: 'Reintentar',
      loaded: 'Rutas cargadas.',
      moreRemaining: 'Hay más rutas en el catálogo que no se muestran aquí.',
      loadMore: 'Cargar más',
      loadingMore: 'Cargando más rutas.',
      moreError: 'No ha sido posible cargar más rutas. Inténtalo de nuevo.',
      noMore: 'No hay más rutas.',
      duration: {
        label: 'Duración máxima',
        any: 'Cualquier duración',
        limits: { 120: 'Hasta 2 h', 240: 'Hasta 4 h', 360: 'Hasta 6 h', 480: 'Hasta 8 h' },
      },
    },
    detail: {
      title: 'Ruta de senderismo',
      loading: 'Cargando la ruta.',
      loaded: 'Ruta cargada.',
      unavailable: 'Esta ruta no está disponible.',
      error: 'No ha sido posible cargar la ruta. Inténtalo de nuevo.',
      retry: 'Reintentar',
      catalogueLink: 'Volver al catálogo de rutas',
      accessReviewed: 'Última revisión del acceso',
      accessNote: 'Es la fecha de la última revisión registrada del acceso; no garantiza que hoy se pueda acceder ni que la ruta sea segura.',
      attribution: 'Autoría y fuente',
    },
    calendar: {
      weekdays: ['domingo', 'lunes', 'martes', 'miércoles', 'jueves', 'viernes', 'sábado'],
    },
    routeFacts: {
      duration: 'Duración prevista',
      distance: 'Distancia',
      ascent: 'Desnivel positivo',
      units: {
        hours: 'h',
        minutes: 'min',
        kilometres: 'km',
        metres: 'm',
      },
    },
  },
} as const
