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
    combobox: {
      toggle: 'Mostrar opcións',
      empty: 'Sen resultados',
    },
    timeline: {
      title: 'Liña temporal de xanelas',
      range: 'Liña temporal de xanelas ({start}–{end})',
      perWindow: '{duration} por xanela',
      summaryOne: 'Liña temporal dunha xanela candidata entre {start} e {end}',
      summaryOther: 'Liña temporal de {count} xanelas candidatas entre {start} e {end}',
    },
    chart: {
      original: 'Orixinal válida',
      interpolated: 'Interpolada',
      other: 'Outro estado',
      seasonalBand: 'Contexto estacional (±15 días)',
      seasonalMedian: 'Mediana de referencia',
      gapNote: 'Os ocos sen medida non se interpolan nin se unen na gráfica.',
      summary: 'Gráfica de {title} ({unit}): {count} valores rexistrados',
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
    combobox: {
      toggle: 'Mostrar opciones',
      empty: 'Sin resultados',
    },
    timeline: {
      title: 'Línea temporal de ventanas',
      range: 'Línea temporal de ventanas ({start}–{end})',
      perWindow: '{duration} por ventana',
      summaryOne: 'Línea temporal de una ventana candidata entre {start} y {end}',
      summaryOther: 'Línea temporal de {count} ventanas candidatas entre {start} y {end}',
    },
    chart: {
      original: 'Original válida',
      interpolated: 'Interpolada',
      other: 'Otro estado',
      seasonalBand: 'Contexto estacional (±15 días)',
      seasonalMedian: 'Mediana de referencia',
      gapNote: 'Los huecos sin medida no se interpolan ni se unen en la gráfica.',
      summary: 'Gráfica de {title} ({unit}): {count} valores registrados',
    },
  },
} satisfies Record<Locale, unknown>
