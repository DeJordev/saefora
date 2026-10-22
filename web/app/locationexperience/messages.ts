/**
 * Canonical Galician strings of the location entry. Spanish resources join
 * when the Spanish page is delivered; components must not define
 * visitor-facing strings.
 */
export const locationMessages = {
  gl: {
    title: 'Localizacións',
    heading: 'Consultar o tempo nunha localización',
    navigation: {
      label: 'Seccións',
      routes: 'Rutas',
      locations: 'Localizacións',
    },
    explanation: 'Valóranse as condicións para o sendeirismo nun único punto de Galicia, durante xanelas de dúas, catro ou seis horas dentro do horizonte da predición. O punto non se engade ao arquivo meteorolóxico nin se asocia a quen o consulta.',
    uncertainty: 'A predición é unha estimación con incerteza, non unha observación. Unha categoría favorable non garante o tempo futuro nin certifica que a actividade sexa segura nin que o lugar sexa practicable.',
    snow: 'Non se compara a cota de neve coa altitude do punto. Que non haxa aviso de neve non significa que non haxa neve.',
    methodology: {
      heading: 'Como valoramos as condicións',
      indicators: 'Cada xanela valórase coa política de sendeirismo a partir de catro indicadores: precipitación, vento, temperatura e luz diúrna. Os datos proceden de MeteoGalicia (MeteoSIX).',
      precedence: 'A condición menos favorable determina a categoría da xanela. Se falta un dato que podería cambiala, a valoración queda incompleta en vez de favorable.',
    },
    noScript: 'A consulta dunha localización necesita JavaScript. Esta páxina explica igualmente como se valoran as condicións.',
    consultation: {
      heading: 'Consultar un punto',
      latitude: { label: 'Latitude', hint: 'Graos decimais WGS 84, por exemplo 42,8806.' },
      longitude: { label: 'Lonxitude', hint: 'Graos decimais WGS 84, por exemplo -8,5457.' },
      fieldErrors: {
        latitude: {
          empty: 'Escribe a latitude.',
          malformed: 'Escribe graos decimais cunha coma ou un punto, sen graos, minutos nin segundos.',
          out_of_range: 'A latitude debe estar entre -90 e 90.',
        },
        longitude: {
          empty: 'Escribe a lonxitude.',
          malformed: 'Escribe graos decimais cunha coma ou un punto, sen graos, minutos nin segundos.',
          out_of_range: 'A lonxitude debe estar entre -180 e 180.',
        },
      },
      duration: {
        label: 'Duración das xanelas',
        /** {hours} is one of the offered durations. */
        option: '{hours} horas',
      },
      confirm: 'Consultar o punto',
      retry: 'Reintentar',
      /** {latitude} and {longitude} are the confirmed decimal degrees. */
      confirmedPoint: 'Punto consultado: latitude {latitude}, lonxitude {longitude}',
      /** {time} is the API consultation instant in Europe/Madrid. */
      consultedAt: 'Consulta feita o {time}.',
      /** {reference} is the run's reference instant in Europe/Madrid; {hours} its whole age in hours. */
      run: 'Predición {model} {grid} da execución do {reference}, con {hours} h de antigüidade.',
      staleRun: 'Esta execución é antiga: debería existir unha máis recente.',
      /** {hours} is the consulted duration. */
      candidates: 'Xanelas candidatas de {hours} horas',
      status: {
        invalidFields: 'Revisa os campos marcados.',
        loading: 'Consultando a valoración meteorolóxica do punto.',
        /** {count} is the number of candidate windows. */
        loaded: 'Valoración cargada: {count} xanelas candidatas.',
        loadedOne: 'Valoración cargada: 1 xanela candidata.',
        noFavorable: 'Ningunha xanela candidata ten unha valoración favorable; amósanse todas coa súa categoría.',
        noUsableRun: 'Non hai ningunha execución da predición dispoñible para este punto, polo que non se ofrecen xanelas candidatas.',
        noHorizon: 'A predición dispoñible xa non cobre ningunha hora futura, polo que non se ofrecen xanelas candidatas.',
        /** {hours} is the consulted duration. */
        insufficientHorizon: 'O horizonte da predición dispoñible non cobre unha xanela completa de {hours} horas, polo que non se ofrecen xanelas candidatas.',
        temporaryFailure: 'Non foi posible valorar a predición neste momento. Téntao de novo.',
        outside_galicia: 'O punto está fóra de Galicia. Sae Fora só valora puntos situados en Galicia.',
        eligibility_unavailable: 'Non foi posible comprobar se o punto está en Galicia. Téntao de novo.',
        busy: 'O servizo está ocupado neste momento. Téntao de novo nuns segundos.',
        invalid_request: 'O servizo non aceptou a consulta.',
        unexpected_response: 'Non foi posible interpretar a resposta do servizo. Téntao de novo.',
        network: 'Non foi posible conectar co servizo. Téntao de novo.',
        timeout: 'O servizo tardou demasiado en responder. Téntao de novo.',
      },
    },
  },
} as const
