import type { Locale } from '../i18n/messages'

/** Localized labels for reusable base UI controls (`app/ui/`). */
export const uiMessages = {
  gl: {
    theme: {
      current: {
        system: 'Tema: segundo o sistema',
        light: 'Tema: claro',
        dark: 'Tema: escuro',
      },
      next: {
        system: 'Cambiar a tema claro',
        light: 'Cambiar a tema escuro',
        dark: 'Seguir a preferencia do sistema',
      },
    },
    sheet: {
      close: 'Pechar',
    },
    timeline: {
      title: 'Liña temporal de xanelas',
      range: 'Liña temporal de xanelas ({start}–{end})',
      perWindow: '{duration} por xanela',
      summaryOne: 'Liña temporal dunha xanela candidata entre {start} e {end}',
      summaryOther: 'Liña temporal de {count} xanelas candidatas entre {start} e {end}',
    },
  },
  es: {
    theme: {
      current: {
        system: 'Tema: según el sistema',
        light: 'Tema: claro',
        dark: 'Tema: oscuro',
      },
      next: {
        system: 'Cambiar a tema claro',
        light: 'Cambiar a tema oscuro',
        dark: 'Seguir la preferencia del sistema',
      },
    },
    sheet: {
      close: 'Cerrar',
    },
    timeline: {
      title: 'Línea temporal de ventanas',
      range: 'Línea temporal de ventanas ({start}–{end})',
      perWindow: '{duration} por ventana',
      summaryOne: 'Línea temporal de una ventana candidata entre {start} y {end}',
      summaryOther: 'Línea temporal de {count} ventanas candidatas entre {start} y {end}',
    },
  },
} satisfies Record<Locale, unknown>
