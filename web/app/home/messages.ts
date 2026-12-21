import { withGalicianFallback } from '../i18n/locales.ts'

/** Home page texts, with Galician as the canonical source. */
export const homeMessages = withGalicianFallback({
  gl: {
    title: 'Tempo para o sendeirismo en Galicia',
    description: 'Predición de MeteoGalicia interpretada para o sendeirismo: escolle unha ruta ou consulta calquera punto de Galicia para ver as condicións previstas.',
    presentation: 'Consulta o tempo previsto para saír camiñar por Galicia e mira que condicións atoparás en cada tramo.',
    entries: 'Por onde comezar',
    routes: 'Escoller unha ruta',
    routesDescription: 'Explora rutas de sendeirismo en Galicia con distancia, desnivel e a valoración do tempo hora a hora.',
    locations: 'Consultar un punto',
    locationsDescription: 'Busca unha vila, un cumio ou marca un punto no mapa de Galicia para revisar tramos de 2 h, 4 h ou 6 h.',
    observations: 'Ver as observacións históricas',
    observationsDescription: 'Consulta o que mediron as estacións de MeteoGalicia e compárao co mesmo período doutros anos.',
    note: 'As valoracións axúdanche a ler a predición, pero non garanten o tempo nin que a saída sexa segura.',
    methodology: 'Como valoramos as condicións',
  },
  es: {
    title: 'Tiempo para el senderismo en Galicia',
    description: 'Predicción de MeteoGalicia interpretada para el senderismo: elige una ruta o consulta cualquier punto de Galicia para ver las condiciones previstas.',
    presentation: 'Consulta el tiempo previsto para salir a caminar por Galicia y mira qué condiciones encontrarás en cada tramo.',
    entries: 'Por dónde empezar',
    routes: 'Elegir una ruta',
    routesDescription: 'Explora rutas de senderismo en Galicia con distancia, desnivel y la valoración del tiempo hora a hora.',
    locations: 'Consultar un punto',
    locationsDescription: 'Busca una localidad, una cumbre o marca un punto en el mapa de Galicia para revisar tramos de 2 h, 4 h o 6 h.',
    observations: 'Ver las observaciones históricas',
    observationsDescription: 'Consulta lo que midieron las estaciones de MeteoGalicia y compáralo con la misma época de otros años.',
    note: 'Las valoraciones te ayudan a leer la predicción, pero no garantizan el tiempo ni que la salida sea segura.',
    methodology: 'Cómo valoramos las condiciones',
  },
} satisfies Record<'gl' | 'es', unknown>)
