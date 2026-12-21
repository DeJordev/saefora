// Declarative inventory of the generic static pages the verifier checks: the
// metadata, exact site chrome, required content and forbidden leaks of each.
import { LOCALES, sectionChrome, sectionPath } from './static-chrome.mjs'

const origin = 'https://saefora.com'

// A prerendered catalogue is a generic loading shell: live route facts,
// detail links and outcome states must never enter unguarded static output.
// The site chrome is stripped first, so its own lists and links are allowed.
const catalogueShellForbidden = [
  '<ul',
  '<dl',
  /<a\b[^>]*\bhref="\/(?:(?:es\/)?rutas|en\/routes|fr\/itineraires|de\/routen)\//,
  'Reintentar',
  'Rutas cargadas.',
  '>Retry<',
  'Routes loaded.',
  '>Réessayer<',
  'Itinéraires chargés.',
  '>Erneut versuchen<',
  'Routen geladen.',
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
  return {
    path: `${path}index.html`,
    requestPath: path,
    lang: locale,
    canonical: `${origin}${path}`,
    alternates: [...LOCALES, 'x-default'].map((language) => ({
      language,
      url: `${origin}${sectionPath(section, language === 'x-default' ? 'gl' : language)}`,
    })),
    chrome: sectionChrome(section, locale),
    content,
    forbidden,
  }
}

const homeContent = {
  gl: [
    'Consulta o tempo previsto para saír camiñar por Galicia e mira que condicións atoparás en cada tramo.',
    '<a href="/rutas/">Escoller unha ruta</a>',
    '<a href="/localizacions/">Consultar un punto</a>',
    '<a href="/observacions/">Ver as observacións históricas</a>',
    'As valoracións axúdanche a ler a predición, pero non garanten o tempo nin que a saída sexa segura.',
    '<a href="/metodoloxia/">Como valoramos as condicións</a>',
  ],
  es: [
    'Consulta el tiempo previsto para salir a caminar por Galicia y mira qué condiciones encontrarás en cada tramo.',
    '<a href="/es/rutas/">Elegir una ruta</a>',
    '<a href="/es/localizaciones/">Consultar un punto</a>',
    '<a href="/es/observaciones/">Ver las observaciones históricas</a>',
    'Las valoraciones te ayudan a leer la predicción, pero no garantizan el tiempo ni que la salida sea segura.',
    '<a href="/es/metodologia/">Cómo valoramos las condiciones</a>',
  ],
  en: [
    'Check the forecast before you go walking in Galicia and see what conditions to expect in each time slot.',
    '<a href="/en/routes/">Choose a route</a>',
    '<a href="/en/locations/">Check a point</a>',
    '<a href="/en/observations/">See past observations</a>',
    'The assessments help you read the forecast, but they do not guarantee the weather or that your outing will be safe.',
    '<a href="/en/methodology/">How we assess conditions</a>',
  ],
  fr: [
    'Consultez la prévision avant d’aller marcher en Galice et voyez quelles conditions vous attendent sur chaque créneau.',
    '<a href="/fr/itineraires/">Choisir un itinéraire</a>',
    '<a href="/fr/lieux/">Consulter un point</a>',
    '<a href="/fr/observations/">Voir les observations passées</a>',
    'Les évaluations vous aident à lire la prévision, mais ne garantissent ni le temps ni la sécurité de votre sortie.',
    '<a href="/fr/methodologie/">Comment nous évaluons les conditions</a>',
  ],
  de: [
    'Sieh dir vor deiner Wanderung in Galicien die Vorhersage an und erfahre, welche Bedingungen dich in jedem Zeitfenster erwarten.',
    '<a href="/de/routen/">Eine Route wählen</a>',
    '<a href="/de/orte/">Einen Punkt abfragen</a>',
    '<a href="/de/beobachtungen/">Frühere Beobachtungen ansehen</a>',
    'Die Bewertungen helfen dir, die Vorhersage zu lesen, garantieren aber weder das Wetter noch eine sichere Tour.',
    '<a href="/de/methodik/">So bewerten wir die Bedingungen</a>',
  ],
}

const locationContent = {
  gl: [
    '<meta name="referrer" content="same-origin">',
    'Consultar o tempo nunha localización',
    'Escolle un punto de Galicia para consultar as condicións para o sendeirismo',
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
    'Elige un punto de Galicia para consultar las condiciones para el senderismo',
    'Una categoría favorable no garantiza el tiempo futuro',
    'Que no haya aviso de nieve no significa que no haya nieve.',
    '<section aria-labelledby="methodology-heading">',
    'Cómo valoramos las condiciones',
    'MeteoGalicia (MeteoSIX)',
    '<noscript>La consulta de una localización necesita JavaScript.',
  ],
  en: [
    '<meta name="referrer" content="same-origin">',
    'Check the weather at a location',
    'Choose a point in Galicia to check the conditions for hiking',
    'A favourable category does not guarantee the weather to come',
    'The absence of a snow notice does not mean there is no snow.',
    '<section aria-labelledby="methodology-heading">',
    'How we assess conditions',
    'MeteoGalicia (MeteoSIX)',
    '<noscript>Checking a location requires JavaScript.',
  ],
  fr: [
    '<meta name="referrer" content="same-origin">',
    'Consulter la météo d’un lieu',
    'Choisissez un point de Galice pour consulter les conditions de randonnée',
    'Une catégorie favorable ne garantit pas le temps à venir',
    'L’absence d’avis de neige ne signifie pas qu’il n’y a pas de neige.',
    '<section aria-labelledby="methodology-heading">',
    'Comment nous évaluons les conditions',
    'MeteoGalicia (MeteoSIX)',
    '<noscript>La consultation d’un lieu nécessite JavaScript.',
  ],
  de: [
    '<meta name="referrer" content="same-origin">',
    'Das Wetter an einem Ort abfragen',
    'Wähle einen Punkt in Galicien, um die Bedingungen zum Wandern abzufragen',
    'Eine günstige Kategorie garantiert nicht das künftige Wetter',
    'Fehlt ein Schneehinweis, heißt das nicht, dass kein Schnee liegt.',
    '<section aria-labelledby="methodology-heading">',
    'So bewerten wir die Bedingungen',
    'MeteoGalicia (MeteoSIX)',
    '<noscript>Die Abfrage eines Ortes benötigt JavaScript.',
  ],
}

const editorialTitles = {
  methodology: { gl: 'Metodoloxía', es: 'Metodología', en: 'Methodology', fr: 'Méthodologie', de: 'Methodik' },
  sources: { gl: 'Fontes e licenzas', es: 'Fuentes y licencias', en: 'Sources and licences', fr: 'Sources et licences', de: 'Quellen und Lizenzen' },
  privacy: { gl: 'Privacidade e condicións', es: 'Privacidad y condiciones', en: 'Privacy and terms', fr: 'Confidentialité et conditions', de: 'Datenschutz und Bedingungen' },
  status: { gl: 'Estado do servizo', es: 'Estado del servicio', en: 'Service status', fr: 'État du service', de: 'Dienststatus' },
}

// The catalogue shell's heading and loading notice in each locale.
const catalogueContent = {
  gl: ['Rutas de sendeirismo', 'Cargando as rutas.'],
  es: ['Rutas de senderismo', 'Cargando las rutas.'],
  en: ['Hiking routes', 'Loading routes.'],
  fr: ['Itinéraires de randonnée', 'Chargement des itinéraires.'],
  de: ['Wanderrouten', 'Routen werden geladen.'],
}

/** Every generic page the static verifier checks, in every locale. */
export const pages = LOCALES.flatMap((locale) => [
  sectionPage('home', locale, { content: ['Sae Fora', ...homeContent[locale]], forbidden: homeForbidden }),
  sectionPage('routes', locale, { content: ['Sae Fora', ...catalogueContent[locale]], forbidden: catalogueShellForbidden }),
  sectionPage('locations', locale, { content: locationContent[locale], forbidden: locationEntryForbidden }),
  ...Object.entries(editorialTitles).map(([section, titles]) =>
    sectionPage(section, locale, { content: [`<h1>${titles[locale]}</h1>`] })),
])
