// Exact markup of the site chrome every generic page carries: the banner with
// the brand, the experience navigation and the language switch, and the
// footer with the service navigation, attribution and brand. The static
// verifier strips exactly this markup before its leak checks, so these two
// navigations are the only ones a generic page may contain.

import { SECTION_PATHS as paths } from './sitemap.mjs'

/** Every locale with static pages, in the order the language switch lists them. */
export const LOCALES = Object.keys(paths.home)

const text = {
  gl: {
    language: 'Idioma',
    sections: 'Seccións',
    routes: 'Rutas',
    locations: 'Localizacións',
    observations: 'Observacións',
    service: 'Sobre o servizo',
    methodology: 'Metodoloxía',
    sources: 'Fontes e licenzas',
    privacy: 'Privacidade e condicións',
    status: 'Estado do servizo',
    attribution: 'Predición: MeteoSIX (MeteoGalicia) · Observacións: MeteoGalicia · Cartografía: IGN',
  },
  es: {
    language: 'Idioma',
    sections: 'Secciones',
    routes: 'Rutas',
    locations: 'Localizaciones',
    observations: 'Observaciones',
    service: 'Sobre el servicio',
    methodology: 'Metodología',
    sources: 'Fuentes y licencias',
    privacy: 'Privacidad y condiciones',
    status: 'Estado del servicio',
    attribution: 'Predicción: MeteoSIX (MeteoGalicia) · Observaciones: MeteoGalicia · Cartografía: IGN',
  },
  en: {
    language: 'Language',
    sections: 'Sections',
    routes: 'Routes',
    locations: 'Locations',
    observations: 'Observations',
    service: 'About the service',
    methodology: 'Methodology',
    sources: 'Sources and licences',
    privacy: 'Privacy and terms',
    status: 'Service status',
    attribution: 'Forecast: MeteoSIX (MeteoGalicia) · Observations: MeteoGalicia · Cartography: IGN',
  },
  fr: {
    language: 'Langue',
    sections: 'Rubriques',
    routes: 'Itinéraires',
    locations: 'Lieux',
    observations: 'Observations',
    service: 'À propos du service',
    methodology: 'Méthodologie',
    sources: 'Sources et licences',
    privacy: 'Confidentialité et conditions',
    status: 'État du service',
    attribution: 'Prévision : MeteoSIX (MeteoGalicia) · Observations : MeteoGalicia · Cartographie : IGN',
  },
  de: {
    language: 'Sprache',
    sections: 'Bereiche',
    routes: 'Routen',
    locations: 'Orte',
    observations: 'Beobachtungen',
    service: 'Über den Dienst',
    methodology: 'Methodik',
    sources: 'Quellen und Lizenzen',
    privacy: 'Datenschutz und Bedingungen',
    status: 'Dienststatus',
    attribution: 'Vorhersage: MeteoSIX (MeteoGalicia) · Beobachtungen: MeteoGalicia · Kartenmaterial: IGN',
  },
}

const languageNames = { gl: 'Galego', es: 'Español', en: 'English', fr: 'Français', de: 'Deutsch' }

/** Section entry path of one locale. */
export function sectionPath(section, locale) {
  return paths[section][locale]
}

function escape(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

function navigationLink(section, locale, current) {
  const marker = current === section ? ' aria-current="page"' : ''
  return `<li><a href="${escape(paths[section][locale])}"${marker}>${escape(text[locale][section])}</a></li>`
}

const languageIcon = '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M12 2a10 10 0 1 0 0 20 10 10 0 1 0 0-20M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20M2 12h20"></path></svg>'

const chevron = '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false" class="language-switch-chevron"><path d="m6 9 6 6 6-6"></path></svg>'

function languageSwitch(locale, alternatePaths) {
  const entry = (language) => (language === locale
    ? `<li><strong lang="${language}" aria-current="true">${languageNames[language]}</strong></li>`
    : `<li><a href="${alternatePaths[language]}" hreflang="${language}" lang="${language}">${languageNames[language]}</a></li>`)
  const summary = `<summary>${languageIcon}<span class="visually-hidden">${text[locale].language}: </span><span>${locale.toUpperCase()}</span>${chevron}</summary>`
  // The comments are Vue's server-rendering markers around the listed languages.
  return `<details class="language-switch">${summary}<ul><!--[-->${LOCALES.map(entry).join('')}<!--]--></ul></details>`
}

const brandMark = '<svg viewBox="0 0 24 24" width="24" height="24" fill="none" aria-hidden="true" focusable="false" class="site-brand-mark"><circle cx="17" cy="6.8" r="2.2" class="site-brand-mark-sun"></circle><path d="M2.5 15.8 9.2 6.2 13.5 13 16.3 11.2 21.5 15.8Z" fill="currentColor"></path><line x1="2.5" y1="19.2" x2="21.5" y2="19.2" stroke-width="2.2" stroke-linecap="round" class="site-brand-mark-horizon"></line></svg>'

/**
 * Returns the exact header and footer of a generic page. `current` names the
 * section marked as the current page, if any; `alternatePaths` holds the
 * equivalent page in each locale.
 */
export function siteChrome({ locale, current, alternatePaths }) {
  const t = text[locale]
  const header = '<header class="site-header">'
    + `<a class="site-brand" href="${paths.home[locale]}">${escape(brandMark)}<span>Sae Fora</span></a>`
    + `<nav aria-label="${t.sections}"><ul>`
    + ['routes', 'locations', 'observations'].map((section) => navigationLink(section, locale, current)).join('')
    + '</ul></nav>'
    + '<div class="site-header-controls">'
    + escape(languageSwitch(locale, alternatePaths))
    + '<span class="site-header-theme-placeholder" aria-hidden="true"></span>'
    + '</div>'
    + '</header>'
  const footer = '<footer class="site-footer">'
    + `<nav aria-label="${t.service}"><ul>`
    + ['methodology', 'sources', 'privacy', 'status'].map((section) => navigationLink(section, locale, current)).join('')
    + '</ul></nav>'
    + '<div class="site-footer-meta">'
    + `<p class="site-attribution"><a href="${paths.sources[locale]}">${escape(t.attribution)}</a></p>`
    + '<p class="site-footer-brand">Sae Fora</p>'
    + '</div>'
    + '</footer>'
  return [new RegExp(header), new RegExp(footer)]
}

/** Exact chrome of a section entry, whose equivalents are the same section in each locale. */
export function sectionChrome(section, locale, { current = section } = {}) {
  return siteChrome({ locale, current, alternatePaths: paths[section] })
}
