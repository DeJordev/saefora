import type { Locale } from '../i18n/locales.ts'

/** Site chrome texts, with Galician as the canonical source. */
export const siteChromeMessages = {
  gl: {
    skipToContent: 'Saltar ao contido',
    language: 'Idioma',
    sections: {
      label: 'Seccións',
      routes: 'Rutas',
      locations: 'Localizacións',
      observations: 'Observacións',
    },
    menu: {
      open: 'Abrir o menú de navegación',
      title: 'Navegación',
    },
    service: {
      label: 'Sobre o servizo',
      methodology: 'Metodoloxía',
      sources: 'Fontes e licenzas',
      privacy: 'Privacidade e condicións',
      status: 'Estado do servizo',
    },
    attribution: 'Predición: MeteoSIX (MeteoGalicia) · Observacións: MeteoGalicia · Cartografía: IGN',
  },
  es: {
    skipToContent: 'Saltar al contenido',
    language: 'Idioma',
    sections: {
      label: 'Secciones',
      routes: 'Rutas',
      locations: 'Localizaciones',
      observations: 'Observaciones',
    },
    menu: {
      open: 'Abrir el menú de navegación',
      title: 'Navegación',
    },
    service: {
      label: 'Sobre el servicio',
      methodology: 'Metodología',
      sources: 'Fuentes y licencias',
      privacy: 'Privacidad y condiciones',
      status: 'Estado del servicio',
    },
    attribution: 'Predicción: MeteoSIX (MeteoGalicia) · Observaciones: MeteoGalicia · Cartografía: IGN',
  },
  en: {
    skipToContent: 'Skip to content',
    language: 'Language',
    sections: {
      label: 'Sections',
      routes: 'Routes',
      locations: 'Locations',
      observations: 'Observations',
    },
    menu: {
      open: 'Open the navigation menu',
      title: 'Navigation',
    },
    service: {
      label: 'About the service',
      methodology: 'Methodology',
      sources: 'Sources and licences',
      privacy: 'Privacy and terms',
      status: 'Service status',
    },
    attribution: 'Forecast: MeteoSIX (MeteoGalicia) · Observations: MeteoGalicia · Cartography: IGN',
  },
  fr: {
    skipToContent: 'Aller au contenu',
    language: 'Langue',
    sections: {
      label: 'Rubriques',
      routes: 'Itinéraires',
      locations: 'Lieux',
      observations: 'Observations',
    },
    menu: {
      open: 'Ouvrir le menu de navigation',
      title: 'Navigation',
    },
    service: {
      label: 'À propos du service',
      methodology: 'Méthodologie',
      sources: 'Sources et licences',
      privacy: 'Confidentialité et conditions',
      status: 'État du service',
    },
    attribution: 'Prévision : MeteoSIX (MeteoGalicia) · Observations : MeteoGalicia · Cartographie : IGN',
  },
  de: {
    skipToContent: 'Zum Inhalt springen',
    language: 'Sprache',
    sections: {
      label: 'Bereiche',
      routes: 'Routen',
      locations: 'Orte',
      observations: 'Beobachtungen',
    },
    menu: {
      open: 'Navigationsmenü öffnen',
      title: 'Navigation',
    },
    service: {
      label: 'Über den Dienst',
      methodology: 'Methodik',
      sources: 'Quellen und Lizenzen',
      privacy: 'Datenschutz und Bedingungen',
      status: 'Dienststatus',
    },
    attribution: 'Vorhersage: MeteoSIX (MeteoGalicia) · Beobachtungen: MeteoGalicia · Kartenmaterial: IGN',
  },
} satisfies Record<Locale, unknown>

/** Each locale's own name, written in that locale, as the language switch shows it. */
export const languageNames: Record<Locale, string> = {
  gl: 'Galego',
  es: 'Español',
  en: 'English',
  fr: 'Français',
  de: 'Deutsch',
}
