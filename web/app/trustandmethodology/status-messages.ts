/** Language-equivalent static entries for the service status. */
export const serviceStatusPaths = {
  gl: '/estado-do-servizo/',
  es: '/es/estado-del-servicio/',
}

/** Service status labels and independent outcomes for each public reading. */
export const serviceStatusMessages = {
  gl: {
    title: 'Estado do servizo',
    description: 'Dispoñibilidade da API de Sae Fora e predición de MeteoGalicia (WRF 1 km) que usa agora o servizo.',
    intro: 'Estas comprobacións corresponden ao arquivo de prognósticos monitorizados de Sae Fora.',
    apiHeading: 'Dispoñibilidade da API',
    forecastHeading: 'Execución promovida de WRF 1 km',
    forecastExplanation: 'A data e a hora corresponden á referencia do modelo. A dispoñibilidade e a antigüidade non confirman que a cobertura sexa completa.',
    awaiting: 'Pendente de comprobar.',
    ready: 'A API está dispoñible.',
    notReady: 'A API non está preparada.',
    readinessUnknown: 'Non se puido comprobar a dispoñibilidade da API.',
    referenceTime: 'Data e hora de referencia do modelo',
    stale: 'Execución antiga (máis de 36 horas).',
    noRun: 'Aínda non hai unha execución promovida.',
    forecastUnknown: 'Non se puido comprobar a execución promovida.',
    badges: {
      awaiting: 'Pendente',
      ready: 'Dispoñible',
      notReady: 'Non preparada',
      unknown: 'Sen confirmar',
      current: 'Vixente',
      stale: 'Execución antiga',
      noRun: 'Sen execución',
    },
  },
  es: {
    title: 'Estado del servicio',
    description: 'Disponibilidad de la API de Sae Fora y predicción de MeteoGalicia (WRF 1 km) que usa ahora el servicio.',
    intro: 'Estas comprobaciones corresponden al archivo de pronósticos monitorizados de Sae Fora.',
    apiHeading: 'Disponibilidad de la API',
    forecastHeading: 'Ejecución promovida de WRF 1 km',
    forecastExplanation: 'La fecha y la hora corresponden a la referencia del modelo. La disponibilidad y la antigüedad no confirman que la cobertura sea completa.',
    awaiting: 'Pendiente de comprobar.',
    ready: 'La API está disponible.',
    notReady: 'La API no está preparada.',
    readinessUnknown: 'No se pudo comprobar la disponibilidad de la API.',
    referenceTime: 'Fecha y hora de referencia del modelo',
    stale: 'Ejecución antigua (más de 36 horas).',
    noRun: 'Todavía no hay una ejecución promovida.',
    forecastUnknown: 'No se pudo comprobar la ejecución promovida.',
    badges: {
      awaiting: 'Pendiente',
      ready: 'Disponible',
      notReady: 'No preparada',
      unknown: 'Sin confirmar',
      current: 'Vigente',
      stale: 'Ejecución antigua',
      noRun: 'Sin ejecución',
    },
  },
}
