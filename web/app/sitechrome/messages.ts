import type { Locale } from '../i18n/messages'
import { withGalicianFallback } from '../i18n/locales.ts'

/** Site chrome texts, with Galician as the canonical source. */
export const siteChromeMessages = withGalicianFallback({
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
} satisfies Record<'gl' | 'es', unknown>)

/** Each locale's own name, written in that locale, as the language switch shows it. */
export const languageNames: Record<Locale, string> = {
  gl: 'Galego',
  es: 'Español',
  en: 'English',
  fr: 'Français',
  de: 'Deutsch',
}
