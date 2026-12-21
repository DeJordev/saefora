// Exact markup of the site chrome every generic page carries: the banner with
// the brand, the experience navigation and the language switch, and the
// footer with the service navigation, attribution and brand. The static
// verifier strips exactly this markup before its leak checks, so these two
// navigations are the only ones a generic page may contain.

const paths = {
  home: { gl: '/', es: '/es/' },
  routes: { gl: '/rutas/', es: '/es/rutas/' },
  locations: { gl: '/localizacions/', es: '/es/localizaciones/' },
  observations: { gl: '/observacions/', es: '/es/observaciones/' },
  methodology: { gl: '/metodoloxia/', es: '/es/metodologia/' },
  sources: { gl: '/fontes-e-licenzas/', es: '/es/fuentes-y-licencias/' },
  privacy: { gl: '/privacidade-e-condicions/', es: '/es/privacidad-y-condiciones/' },
  status: { gl: '/estado-do-servizo/', es: '/es/estado-del-servicio/' },
}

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
}

const languageNames = { gl: 'Galego', es: 'Español' }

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

function languageSwitch(locale, alternatePath) {
  const entry = (language) => (language === locale
    ? `<li><strong lang="${language}" aria-current="true">${languageNames[language]}</strong></li>`
    : `<li><a href="${alternatePath}" hreflang="${language}" lang="${language}">${languageNames[language]}</a></li>`)
  const summary = `<summary>${languageIcon}<span class="visually-hidden">${text[locale].language}: </span><span>${locale.toUpperCase()}</span>${chevron}</summary>`
  // The comments are Vue's server-rendering markers around the listed languages.
  return `<details class="language-switch">${summary}<ul><!--[-->${entry('gl')}${entry('es')}<!--]--></ul></details>`
}

const brandMark = '<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false" class="site-brand-mark"><path d="m3 18 5.5-9.5L13 15l3.5-5L21 18H3Z"></path></svg>'

/**
 * Returns the exact header and footer of a generic page. `current` names the
 * section marked as the current page, if any; `alternatePath` is the
 * equivalent page in the other locale.
 */
export function siteChrome({ locale, current, alternatePath }) {
  const t = text[locale]
  const header = '<header class="site-header">'
    + `<a class="site-brand" href="${paths.home[locale]}">${escape(brandMark)}<span>Sae Fora</span></a>`
    + `<nav aria-label="${t.sections}"><ul>`
    + ['routes', 'locations', 'observations'].map((section) => navigationLink(section, locale, current)).join('')
    + '</ul></nav>'
    + '<div class="site-header-controls">'
    + escape(languageSwitch(locale, alternatePath))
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

/** Exact chrome of a section entry, whose equivalent page is the same section in the other locale. */
export function sectionChrome(section, locale, { current = section } = {}) {
  const other = locale === 'gl' ? 'es' : 'gl'
  return siteChrome({ locale, current, alternatePath: paths[section][other] })
}
