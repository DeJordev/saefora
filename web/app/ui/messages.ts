import type { Locale } from '../i18n/locales.ts'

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
  en: {
    theme: {
      current: {
        system: 'Theme: follows the system',
        light: 'Theme: light',
        dark: 'Theme: dark',
      },
      next: {
        system: 'Switch to light theme',
        light: 'Switch to dark theme',
        dark: 'Follow the system preference',
      },
    },
    sheet: {
      close: 'Close',
    },
    combobox: {
      toggle: 'Show options',
      empty: 'No results',
    },
    timeline: {
      title: 'Window timeline',
      range: 'Window timeline ({start}–{end})',
      perWindow: '{duration} per window',
      summaryOne: 'Timeline of one candidate window between {start} and {end}',
      summaryOther: 'Timeline of {count} candidate windows between {start} and {end}',
    },
    chart: {
      original: 'Valid original',
      interpolated: 'Interpolated',
      other: 'Other status',
      seasonalBand: 'Seasonal context (±15 days)',
      seasonalMedian: 'Reference median',
      gapNote: 'Gaps without a measurement are neither interpolated nor joined on the chart.',
      summary: 'Chart of {title} ({unit}): {count} recorded values',
    },
    table: {
      searchLabel: 'Search the table',
      searchPlaceholder: 'Filter rows…',
      clearSearch: 'Clear search',
      noMatches: 'No row matches the search.',
      showing: 'Showing {start}–{end} of {total}',
      showingEmpty: 'Showing 0 of 0',
      rowsPerPage: 'Rows per page',
      previousPage: 'Previous page',
      nextPage: 'Next page',
      pageStatus: 'Page {page} of {totalPages}',
    },
  },
  fr: {
    theme: {
      current: {
        system: 'Thème : selon le système',
        light: 'Thème : clair',
        dark: 'Thème : sombre',
      },
      next: {
        system: 'Passer au thème clair',
        light: 'Passer au thème sombre',
        dark: 'Suivre la préférence du système',
      },
    },
    sheet: {
      close: 'Fermer',
    },
    combobox: {
      toggle: 'Afficher les options',
      empty: 'Aucun résultat',
    },
    timeline: {
      title: 'Frise des fenêtres',
      range: 'Frise des fenêtres ({start}–{end})',
      perWindow: '{duration} par fenêtre',
      summaryOne: 'Frise d’une fenêtre candidate entre {start} et {end}',
      summaryOther: 'Frise de {count} fenêtres candidates entre {start} et {end}',
    },
    chart: {
      original: 'Originale valide',
      interpolated: 'Interpolée',
      other: 'Autre état',
      seasonalBand: 'Contexte saisonnier (±15 jours)',
      seasonalMedian: 'Médiane de référence',
      gapNote: 'Les trous sans mesure ne sont ni interpolés ni reliés sur le graphique.',
      summary: 'Graphique de {title} ({unit}) : {count} valeurs enregistrées',
    },
    table: {
      searchLabel: 'Rechercher dans le tableau',
      searchPlaceholder: 'Filtrer les lignes…',
      clearSearch: 'Effacer la recherche',
      noMatches: 'Aucune ligne ne correspond à la recherche.',
      showing: 'Affichage de {start}–{end} sur {total}',
      showingEmpty: 'Affichage de 0 sur 0',
      rowsPerPage: 'Lignes par page',
      previousPage: 'Page précédente',
      nextPage: 'Page suivante',
      pageStatus: 'Page {page} sur {totalPages}',
    },
  },
  de: {
    theme: {
      current: {
        system: 'Design: wie das System',
        light: 'Design: hell',
        dark: 'Design: dunkel',
      },
      next: {
        system: 'Zum hellen Design wechseln',
        light: 'Zum dunklen Design wechseln',
        dark: 'Der Systemeinstellung folgen',
      },
    },
    sheet: {
      close: 'Schließen',
    },
    combobox: {
      toggle: 'Optionen anzeigen',
      empty: 'Keine Ergebnisse',
    },
    timeline: {
      title: 'Zeitleiste der Zeitfenster',
      range: 'Zeitleiste der Zeitfenster ({start}–{end})',
      perWindow: '{duration} je Zeitfenster',
      summaryOne: 'Zeitleiste eines möglichen Zeitfensters zwischen {start} und {end}',
      summaryOther: 'Zeitleiste von {count} möglichen Zeitfenstern zwischen {start} und {end}',
    },
    chart: {
      original: 'Gültiger Originalwert',
      interpolated: 'Interpoliert',
      other: 'Anderer Status',
      seasonalBand: 'Jahreszeitlicher Vergleich (±15 Tage)',
      seasonalMedian: 'Referenzmedian',
      gapNote: 'Lücken ohne Messung werden im Diagramm weder interpoliert noch verbunden.',
      summary: 'Diagramm zu {title} ({unit}): {count} erfasste Werte',
    },
    table: {
      searchLabel: 'In der Tabelle suchen',
      searchPlaceholder: 'Zeilen filtern…',
      clearSearch: 'Suche löschen',
      noMatches: 'Keine Zeile passt zur Suche.',
      showing: '{start}–{end} von {total} angezeigt',
      showingEmpty: '0 von 0 angezeigt',
      rowsPerPage: 'Zeilen pro Seite',
      previousPage: 'Vorherige Seite',
      nextPage: 'Nächste Seite',
      pageStatus: 'Seite {page} von {totalPages}',
    },
  },
} satisfies Record<Locale, unknown>
