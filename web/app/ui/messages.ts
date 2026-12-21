import { withGalicianFallback } from '../i18n/locales.ts'

/** Localized labels for reusable base UI controls (`app/ui/`). */
export const uiMessages = withGalicianFallback({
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
    table: {
      searchLabel: 'Buscar na táboa',
      searchPlaceholder: 'Filtrar filas…',
      clearSearch: 'Limpar busca',
      noMatches: 'Ningunha fila coincide coa busca.',
      showing: 'Mostrando {start}–{end} de {total}',
      showingEmpty: 'Mostrando 0 de 0',
      rowsPerPage: 'Filas por páxina',
      previousPage: 'Páxina anterior',
      nextPage: 'Páxina seguinte',
      pageStatus: 'Páxina {page} de {totalPages}',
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
    table: {
      searchLabel: 'Buscar en la tabla',
      searchPlaceholder: 'Filtrar filas…',
      clearSearch: 'Limpiar búsqueda',
      noMatches: 'Ninguna fila coincide con la búsqueda.',
      showing: 'Mostrando {start}–{end} de {total}',
      showingEmpty: 'Mostrando 0 de 0',
      rowsPerPage: 'Filas por página',
      previousPage: 'Página anterior',
      nextPage: 'Página siguiente',
      pageStatus: 'Página {page} de {totalPages}',
    },
  },
} satisfies Record<'gl' | 'es', unknown>)
