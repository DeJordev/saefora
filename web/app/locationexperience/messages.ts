import type { Locale } from '../i18n/messages'

/**
 * Canonical Galician and semantically equivalent Spanish strings of the
 * location entry, with the same keys and placeholders in both locales;
 * components must not define visitor-facing strings.
 */
export const locationMessages = {
  gl: {
    title: 'Localizacións',
    description: 'Valoración das condicións para o sendeirismo nun punto de Galicia, en xanelas de dúas, catro ou seis horas coa predición meteorolóxica.',
    heading: 'Consultar o tempo nunha localización',
    explanation: 'Valóranse as condicións para o sendeirismo nun único punto de Galicia, durante xanelas de dúas, catro ou seis horas dentro do horizonte da predición. O punto non se engade ao arquivo meteorolóxico nin se asocia a quen o consulta.',
    uncertainty: 'A predición é unha estimación con incerteza, non unha observación. Unha categoría favorable non garante o tempo futuro nin certifica que a actividade sexa segura nin que o lugar sexa practicable. Tampouco indica ningunha ruta nin garante que se poida acceder ao lugar.',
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
      refresh: 'Actualizar',
      /** Marks a kept result while its update is pending or has failed. */
      previousResult: 'Este é o resultado da consulta anterior, conservado durante a actualización ou tras un fallo temporal.',
      /** {latitude} and {longitude} are the confirmed decimal degrees. */
      confirmedPoint: 'Punto consultado: latitude {latitude}, lonxitude {longitude}',
      /** {time} is the API consultation instant in Europe/Madrid. */
      consultedAt: 'Consulta feita o {time}.',
      /** {reference} is the run's reference instant in Europe/Madrid; {hours} its whole age in hours. */
      run: 'Predición {model} {grid} da execución do {reference}, con {hours} h de antigüidade.',
      staleRun: 'Esta execución é antiga: debería existir unha máis recente.',
      provenance: {
        heading: 'Procedencia xeográfica da predición',
        /** {latitude} and {longitude} are decimal degrees, as are those of queried and effective. */
        selected: 'Punto escollido: latitude {latitude}, lonxitude {longitude}',
        queried: 'Punto consultado na predición: latitude {latitude}, lonxitude {longitude}',
        effectiveLabel: 'Coordenadas que usou a predición para cada variable:',
        /** {variable} is one of the variable labels below. */
        effective: '{variable}: latitude {latitude}, lonxitude {longitude}',
        noEffective: 'A predición non indicou a coordenada efectiva de ningunha variable.',
        variables: {
          air_temperature: 'Temperatura do aire',
          hourly_precipitation: 'Precipitación nunha hora',
          wind_speed: 'Velocidade do vento',
          wind_direction: 'Dirección do vento',
          snow_level: 'Cota de neve',
        },
        grid: 'Para consultar a predición, o punto escollido lévase ao centro da súa cela de 500 m, que pode estar a uns 354 m del como moito.',
        adjustment: 'A fonte pode usar para cada variable outra coordenada próxima ao punto consultado, mesmo fóra de Galicia.',
        interpretation: 'A predición corresponde a estas coordenadas, non a toda a zona arredor nin exactamente ao punto escollido.',
      },
      /** Policy-independent words of the applied methodology; criteria words come from the shared resources. */
      methodology: {
        heading: 'Política de valoración desta consulta',
        window: 'Valórase un único punto durante toda a xanela, sen supoñer cando se chega a el nin percorrer ningunha ruta. A temperatura e o vento examínanse desde o inicio ata o final, ambos incluídos. A precipitación describe a hora anterior, polo que se examina desde unha hora despois do inicio ata o final.',
        notices: 'Un dato que falta non se trata como cero nin como mal tempo. Os avisos informativos, como o de execución antiga, non cambian as categorías.',
      },
      /** {hours} is the consulted duration. */
      candidates: 'Xanelas candidatas de {hours} horas',
      /** Appended to the announcement of a chosen day without favourable windows. */
      dayNoFavorable: 'Ningunha xanela deste día ten unha valoración favorable.',
      status: {
        invalidFields: 'Revisa os campos marcados.',
        loading: 'Consultando a valoración meteorolóxica do punto.',
        updating: 'Actualizando a valoración meteorolóxica do punto.',
        /** {count} is the number of candidate windows over every day. */
        loaded: 'Valoración cargada: {count} xanelas candidatas en total.',
        loadedOne: 'Valoración cargada: 1 xanela candidata en total.',
        noFavorable: 'Ningunha xanela candidata de ningún día ten unha valoración favorable; cada día amosa as súas xanelas coa súa categoría.',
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
      share: {
        notice: 'A ligazón contén as coordenadas do punto e abre unha consulta cos datos dispoñibles nese momento.',
        button: 'Copiar ligazón',
        copying: 'Copiando a ligazón.',
        copied: 'Ligazón copiada.',
        manual: 'Non foi posible copiar a ligazón. Podes copiala manualmente no campo seguinte.',
        manualLabel: 'Ligazón para copiar manualmente',
      },
      /** Corrections of an opened link, announced in their reported order. */
      link: {
        coordinate_invalid: 'A ligazón tiña unhas coordenadas incompletas ou non válidas, así que non se consultou ningún punto e quitáronse da ligazón.',
        duration_invalid: 'A duración da ligazón non era válida, así que se usan 2 horas.',
        date_invalid: 'A data da ligazón non era válida e quitouse.',
        date_without_point: 'A data da ligazón quitouse porque non ía cun punto válido.',
        date_unavailable: 'O día da ligazón non ten xanelas candidatas nesta consulta e quitouse da ligazón.',
      },
    },
  },
  es: {
    title: 'Localizaciones',
    description: 'Valoración de las condiciones para el senderismo en un punto de Galicia, en ventanas de dos, cuatro o seis horas con la predicción meteorológica.',
    heading: 'Consultar el tiempo en una localización',
    explanation: 'Se valoran las condiciones para el senderismo en un único punto de Galicia, durante ventanas de dos, cuatro o seis horas dentro del horizonte de la predicción. El punto no se añade al archivo meteorológico ni se asocia a quien lo consulta.',
    uncertainty: 'La predicción es una estimación con incertidumbre, no una observación. Una categoría favorable no garantiza el tiempo futuro ni certifica que la actividad sea segura ni que el lugar sea practicable. Tampoco indica ninguna ruta ni garantiza que se pueda acceder al lugar.',
    snow: 'No se compara la cota de nieve con la altitud del punto. Que no haya aviso de nieve no significa que no haya nieve.',
    methodology: {
      heading: 'Cómo valoramos las condiciones',
      indicators: 'Cada ventana se valora con la política de senderismo a partir de cuatro indicadores: precipitación, viento, temperatura y luz diurna. Los datos proceden de MeteoGalicia (MeteoSIX).',
      precedence: 'La condición menos favorable determina la categoría de la ventana. Si falta un dato que podría cambiarla, la valoración queda incompleta en lugar de favorable.',
    },
    noScript: 'La consulta de una localización necesita JavaScript. Esta página explica igualmente cómo se valoran las condiciones.',
    consultation: {
      heading: 'Consultar un punto',
      latitude: { label: 'Latitud', hint: 'Grados decimales WGS 84, por ejemplo 42,8806.' },
      longitude: { label: 'Longitud', hint: 'Grados decimales WGS 84, por ejemplo -8,5457.' },
      fieldErrors: {
        latitude: {
          empty: 'Escribe la latitud.',
          malformed: 'Escribe grados decimales con una coma o un punto, sin grados, minutos ni segundos.',
          out_of_range: 'La latitud debe estar entre -90 y 90.',
        },
        longitude: {
          empty: 'Escribe la longitud.',
          malformed: 'Escribe grados decimales con una coma o un punto, sin grados, minutos ni segundos.',
          out_of_range: 'La longitud debe estar entre -180 y 180.',
        },
      },
      duration: {
        label: 'Duración de las ventanas',
        option: '{hours} horas',
      },
      confirm: 'Consultar el punto',
      retry: 'Reintentar',
      refresh: 'Actualizar',
      previousResult: 'Este es el resultado de la consulta anterior, conservado durante la actualización o tras un fallo temporal.',
      confirmedPoint: 'Punto consultado: latitud {latitude}, longitud {longitude}',
      consultedAt: 'Consulta realizada el {time}.',
      run: 'Predicción {model} {grid} de la ejecución del {reference}, con {hours} h de antigüedad.',
      staleRun: 'Esta ejecución es antigua: debería existir una más reciente.',
      provenance: {
        heading: 'Procedencia geográfica de la predicción',
        selected: 'Punto elegido: latitud {latitude}, longitud {longitude}',
        queried: 'Punto consultado en la predicción: latitud {latitude}, longitud {longitude}',
        effectiveLabel: 'Coordenadas que usó la predicción para cada variable:',
        effective: '{variable}: latitud {latitude}, longitud {longitude}',
        noEffective: 'La predicción no indicó la coordenada efectiva de ninguna variable.',
        variables: {
          air_temperature: 'Temperatura del aire',
          hourly_precipitation: 'Precipitación en una hora',
          wind_speed: 'Velocidad del viento',
          wind_direction: 'Dirección del viento',
          snow_level: 'Cota de nieve',
        },
        grid: 'Para consultar la predicción, el punto elegido se lleva al centro de su celda de 500 m, que puede estar como mucho a unos 354 m de él.',
        adjustment: 'La fuente puede usar para cada variable otra coordenada próxima al punto consultado, incluso fuera de Galicia.',
        interpretation: 'La predicción corresponde a estas coordenadas, no a toda la zona alrededor ni exactamente al punto elegido.',
      },
      methodology: {
        heading: 'Política de valoración de esta consulta',
        window: 'Se valora un único punto durante toda la ventana, sin suponer cuándo se llega a él ni recorrer ninguna ruta. La temperatura y el viento se examinan desde el inicio hasta el final, ambos incluidos. La precipitación describe la hora anterior, por lo que se examina desde una hora después del inicio hasta el final.',
        notices: 'Un dato que falta no se trata como cero ni como mal tiempo. Los avisos informativos, como el de ejecución antigua, no cambian las categorías.',
      },
      candidates: 'Ventanas candidatas de {hours} horas',
      dayNoFavorable: 'Ninguna ventana de este día tiene una valoración favorable.',
      status: {
        invalidFields: 'Revisa los campos marcados.',
        loading: 'Consultando la valoración meteorológica del punto.',
        updating: 'Actualizando la valoración meteorológica del punto.',
        loaded: 'Valoración cargada: {count} ventanas candidatas en total.',
        loadedOne: 'Valoración cargada: 1 ventana candidata en total.',
        noFavorable: 'Ninguna ventana candidata de ningún día tiene una valoración favorable; cada día muestra sus ventanas con su categoría.',
        noUsableRun: 'No hay ninguna ejecución de la predicción disponible para este punto, por lo que no se ofrecen ventanas candidatas.',
        noHorizon: 'La predicción disponible ya no cubre ninguna hora futura, por lo que no se ofrecen ventanas candidatas.',
        insufficientHorizon: 'El horizonte de la predicción disponible no cubre una ventana completa de {hours} horas, por lo que no se ofrecen ventanas candidatas.',
        temporaryFailure: 'No ha sido posible valorar la predicción en este momento. Inténtalo de nuevo.',
        outside_galicia: 'El punto está fuera de Galicia. Sae Fora solo valora puntos situados en Galicia.',
        eligibility_unavailable: 'No ha sido posible comprobar si el punto está en Galicia. Inténtalo de nuevo.',
        busy: 'El servicio está ocupado en este momento. Inténtalo de nuevo en unos segundos.',
        invalid_request: 'El servicio no ha aceptado la consulta.',
        unexpected_response: 'No ha sido posible interpretar la respuesta del servicio. Inténtalo de nuevo.',
        network: 'No ha sido posible conectar con el servicio. Inténtalo de nuevo.',
        timeout: 'El servicio ha tardado demasiado en responder. Inténtalo de nuevo.',
      },
      share: {
        notice: 'El enlace contiene las coordenadas del punto y abre una consulta con los datos disponibles en ese momento.',
        button: 'Copiar enlace',
        copying: 'Copiando el enlace.',
        copied: 'Enlace copiado.',
        manual: 'No se ha podido copiar el enlace. Puedes copiarlo manualmente en el campo siguiente.',
        manualLabel: 'Enlace para copiar manualmente',
      },
      link: {
        coordinate_invalid: 'El enlace tenía unas coordenadas incompletas o no válidas, así que no se ha consultado ningún punto y se han quitado del enlace.',
        duration_invalid: 'La duración del enlace no era válida, así que se usan 2 horas.',
        date_invalid: 'La fecha del enlace no era válida y se ha quitado.',
        date_without_point: 'La fecha del enlace se ha quitado porque no iba con un punto válido.',
        date_unavailable: 'El día del enlace no tiene ventanas candidatas en esta consulta y se ha quitado del enlace.',
      },
    },
  },
} as const satisfies Record<Locale, unknown>
