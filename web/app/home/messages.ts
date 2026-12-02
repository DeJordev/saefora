import type { Locale } from '../i18n/messages'

/** Home page texts, with Galician as the canonical source. */
export const homeMessages = {
  gl: {
    title: 'Tempo para o sendeirismo en Galicia',
    description: 'Predición de MeteoGalicia interpretada para o sendeirismo: escolle unha ruta ou consulta un punto de Galicia e mira como se valoran as condicións previstas.',
    presentation: 'Información meteorolóxica para escoller rutas de sendeirismo e entender as condicións previstas.',
    entries: 'Por onde comezar',
    routes: 'Escoller unha ruta',
    locations: 'Consultar un punto',
    observations: 'Ver as observacións históricas',
    note: 'As valoracións explican as condicións previstas e non certifican que a actividade sexa segura.',
    methodology: 'Como valoramos as condicións',
  },
  es: {
    title: 'Tiempo para el senderismo en Galicia',
    description: 'Predicción de MeteoGalicia interpretada para el senderismo: elige una ruta o consulta un punto de Galicia y mira cómo se valoran las condiciones previstas.',
    presentation: 'Información meteorológica para elegir rutas de senderismo y entender las condiciones previstas.',
    entries: 'Por dónde empezar',
    routes: 'Elegir una ruta',
    locations: 'Consultar un punto',
    observations: 'Ver las observaciones históricas',
    note: 'Las valoraciones explican las condiciones previstas y no certifican que la actividad sea segura.',
    methodology: 'Cómo valoramos las condiciones',
  },
} satisfies Record<Locale, unknown>
