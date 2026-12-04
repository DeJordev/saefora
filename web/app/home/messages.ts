import type { Locale } from '../i18n/messages'

/** Home page texts, with Galician as the canonical source. */
export const homeMessages = {
  gl: {
    title: 'Tempo para o sendeirismo en Galicia',
    description: 'Predición de MeteoGalicia interpretada para o sendeirismo: escolle unha ruta ou consulta un punto de Galicia e mira como se valoran as condicións previstas.',
    presentation: 'Información meteorolóxica para escoller rutas de sendeirismo e entender as condicións previstas.',
    entries: 'Por onde comezar',
    routes: 'Escoller unha ruta',
    routesDescription: 'Rutas seleccionadas e datos abertos en Galicia con distancia, desnivel e xanelas meteorolóxicas valoradas.',
    locations: 'Consultar un punto',
    locationsDescription: 'Busca calquera vila, cumio ou coordenada exacta en Galicia para xanelas candidatas de 2 h, 4 h ou 6 h.',
    observations: 'Ver as observacións históricas',
    observationsDescription: 'Arquivo de estacións de MeteoGalicia e comparación estacional interanual.',
    note: 'As valoracións explican as condicións previstas e non certifican que a actividade sexa segura.',
    methodology: 'Como valoramos as condicións',
  },
  es: {
    title: 'Tiempo para el senderismo en Galicia',
    description: 'Predicción de MeteoGalicia interpretada para el senderismo: elige una ruta o consulta un punto de Galicia y mira cómo se valoran las condiciones previstas.',
    presentation: 'Información meteorológica para elegir rutas de senderismo y entender las condiciones previstas.',
    entries: 'Por dónde empezar',
    routes: 'Elegir una ruta',
    routesDescription: 'Rutas seleccionadas y datos abiertos en Galicia con distancia, desnivel y ventanas meteorológicas valoradas.',
    locations: 'Consultar un punto',
    locationsDescription: 'Busca cualquier localidad, cumbre o coordenada exacta en Galicia para ventanas candidatas de 2 h, 4 h o 6 h.',
    observations: 'Ver las observaciones históricas',
    observationsDescription: 'Archivo de estaciones de MeteoGalicia y comparación estacional interanual.',
    note: 'Las valoraciones explican las condiciones previstas y no certifican que la actividad sea segura.',
    methodology: 'Cómo valoramos las condiciones',
  },
} satisfies Record<Locale, unknown>
