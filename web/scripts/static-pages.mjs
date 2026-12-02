// Declarative inventory of the generic static pages the verifier checks: the
// metadata, exact site chrome, required content and forbidden leaks of each.
import { sectionChrome, sectionPath } from './static-chrome.mjs'

const origin = 'https://saefora.com'

// A prerendered catalogue is a generic loading shell: live route facts,
// detail links and outcome states must never enter unguarded static output.
// The site chrome is stripped first, so its own lists and links are allowed.
const catalogueShellForbidden = [
  '<ul',
  '<dl',
  /<a\b[^>]*\bhref="\/(?:es\/)?rutas\//,
  'Reintentar',
  'Rutas cargadas.',
  'intendedDurationMinutes',
  'distanceMeters',
]

// The home page only presents the service and links to its sections: no
// readiness check, safety promise or route facts.
const homeForbidden = [
  'Comprobando',
  'seguridade',
  'seguridad',
  'intendedDurationMinutes',
]

// The location entry must stay meaningful without JavaScript: consultation
// controls exist only after hydration and never in prerendered output.
const locationEntryForbidden = [
  // Devalue encodes an undefined payload.path as -1. A concrete rendered path
  // makes Nuxt temporarily discard the query/fragment before ClientOnly mounts.
  /"path":(?!-1(?:[,}]))/,
  /<(?:form|input|button|select|textarea)\b/,
]

// Builds a page entry for a section whose canonical and alternate addresses
// are its own entry paths.
function sectionPage(section, locale, { content, forbidden = [] }) {
  const path = sectionPath(section, locale)
  const alternateLanguage = locale === 'gl' ? 'es' : 'gl'
  return {
    path: `${path}index.html`,
    requestPath: path,
    lang: locale,
    canonical: `${origin}${path}`,
    alternateLanguage,
    alternate: `${origin}${sectionPath(section, alternateLanguage)}`,
    chrome: sectionChrome(section, locale),
    content,
    forbidden,
  }
}

const homeContent = {
  gl: [
    'Información meteorolóxica para escoller rutas de sendeirismo e entender as condicións previstas.',
    '<a href="/rutas/">Escoller unha ruta</a>',
    '<a href="/localizacions/">Consultar un punto</a>',
    '<a href="/observacions/">Ver as observacións históricas</a>',
    'As valoracións explican as condicións previstas e non certifican que a actividade sexa segura.',
    '<a href="/metodoloxia/">Como valoramos as condicións</a>',
  ],
  es: [
    'Información meteorológica para elegir rutas de senderismo y entender las condiciones previstas.',
    '<a href="/es/rutas/">Elegir una ruta</a>',
    '<a href="/es/localizaciones/">Consultar un punto</a>',
    '<a href="/es/observaciones/">Ver las observaciones históricas</a>',
    'Las valoraciones explican las condiciones previstas y no certifican que la actividad sea segura.',
    '<a href="/es/metodologia/">Cómo valoramos las condiciones</a>',
  ],
}

const locationContent = {
  gl: [
    '<meta name="referrer" content="same-origin">',
    'Consultar o tempo nunha localización',
    'Valóranse as condicións para o sendeirismo nun único punto de Galicia',
    'Unha categoría favorable non garante o tempo futuro',
    'Que non haxa aviso de neve non significa que non haxa neve.',
    '<section aria-labelledby="methodology-heading">',
    'Como valoramos as condicións',
    'MeteoGalicia (MeteoSIX)',
    '<noscript>A consulta dunha localización necesita JavaScript.',
  ],
  es: [
    '<meta name="referrer" content="same-origin">',
    'Consultar el tiempo en una localización',
    'Se valoran las condiciones para el senderismo en un único punto de Galicia',
    'Una categoría favorable no garantiza el tiempo futuro',
    'Que no haya aviso de nieve no significa que no haya nieve.',
    '<section aria-labelledby="methodology-heading">',
    'Cómo valoramos las condiciones',
    'MeteoGalicia (MeteoSIX)',
    '<noscript>La consulta de una localización necesita JavaScript.',
  ],
}

const editorialTitles = {
  methodology: { gl: 'Metodoloxía', es: 'Metodología' },
  sources: { gl: 'Fontes e licenzas', es: 'Fuentes y licencias' },
  privacy: { gl: 'Privacidade e condicións', es: 'Privacidad y condiciones' },
  status: { gl: 'Estado do servizo', es: 'Estado del servicio' },
}

/** Every generic page the static verifier checks, in both locales. */
export const pages = ['gl', 'es'].flatMap((locale) => [
  sectionPage('home', locale, { content: ['Sae Fora', ...homeContent[locale]], forbidden: homeForbidden }),
  sectionPage('routes', locale, {
    content: ['Sae Fora', locale === 'gl' ? 'Rutas de sendeirismo' : 'Rutas de senderismo', locale === 'gl' ? 'Cargando as rutas.' : 'Cargando las rutas.'],
    forbidden: catalogueShellForbidden,
  }),
  sectionPage('locations', locale, { content: locationContent[locale], forbidden: locationEntryForbidden }),
  ...Object.entries(editorialTitles).map(([section, titles]) =>
    sectionPage(section, locale, { content: [`<h1>${titles[locale]}</h1>`] })),
])
