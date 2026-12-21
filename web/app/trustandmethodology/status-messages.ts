import { withGalicianFallback } from '../i18n/locales.ts'

/** Language-equivalent static entries for the service status. */
export const serviceStatusPaths = {
  gl: '/estado-do-servizo/',
  es: '/es/estado-del-servicio/',
  en: '/en/service-status/',
  fr: '/fr/etat-du-service/',
  de: '/de/dienststatus/',
}

/** Service status labels and independent outcomes for each public reading. */
export const serviceStatusMessages = withGalicianFallback({
  gl: {
    title: 'Estado do servizo',
    description: 'Dispoñibilidade da API de Sae Fora e antigüidade da última predición de MeteoGalicia (WRF 1 km) en uso.',
    intro: 'Comproba se a API responde e de cando é a predición meteorolóxica que está a usar Sae Fora agora mesmo.',
    apiHeading: 'Dispoñibilidade da API',
    forecastHeading: 'Última predición de MeteoGalicia (WRF 1 km)',
    forecastExplanation: 'A data e a hora indican cando calculou o modelo esta predición. Que o servizo responda e a predición sexa recente non garante que non falte algún dato puntual.',
    awaiting: 'Pendente de comprobar.',
    ready: 'A API está dispoñible.',
    notReady: 'A API non está dispoñible agora mesmo.',
    readinessUnknown: 'Non se puido comprobar se a API está dispoñible.',
    referenceTime: 'Data de cálculo do modelo',
    stale: 'Leva máis de 36 horas sen actualizarse.',
    noRun: 'Aínda non hai ningunha predición cargada.',
    forecastUnknown: 'Non se puido comprobar a última predición dispoñible.',
    badges: {
      awaiting: 'Pendente',
      ready: 'Dispoñible',
      notReady: 'Non dispoñible',
      unknown: 'Sen confirmar',
      current: 'Ao día',
      stale: 'Sen actualizar',
      noRun: 'Sen predición',
    },
  },
  es: {
    title: 'Estado del servicio',
    description: 'Disponibilidad de la API de Sae Fora y antigüedad de la última predicción de MeteoGalicia (WRF 1 km) en uso.',
    intro: 'Comprueba si la API responde y de cuándo es la predicción meteorológica que está usando Sae Fora ahora mismo.',
    apiHeading: 'Disponibilidad de la API',
    forecastHeading: 'Última predicción de MeteoGalicia (WRF 1 km)',
    forecastExplanation: 'La fecha y la hora indican cuándo calculó el modelo esta predicción. Que el servicio responda y la predicción sea reciente no garantiza que no falte algún dato puntual.',
    awaiting: 'Pendiente de comprobar.',
    ready: 'La API está disponible.',
    notReady: 'La API no está disponible ahora mismo.',
    readinessUnknown: 'No se pudo comprobar si la API está disponible.',
    referenceTime: 'Fecha de cálculo del modelo',
    stale: 'Lleva más de 36 horas sin actualizarse.',
    noRun: 'Todavía no hay ninguna predicción cargada.',
    forecastUnknown: 'No se pudo comprobar la última predicción disponible.',
    badges: {
      awaiting: 'Pendiente',
      ready: 'Disponible',
      notReady: 'No disponible',
      unknown: 'Sin confirmar',
      current: 'Al día',
      stale: 'Sin actualizar',
      noRun: 'Sin predicción',
    },
  },
})
