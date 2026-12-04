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
  },
} satisfies Record<Locale, unknown>
