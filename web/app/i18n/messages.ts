/** Supported public locales. */
export type Locale = 'gl' | 'es'

/**
 * Canonical Galician and semantically equivalent Spanish interface strings.
 * Components must not define visitor-facing strings.
 */
export const messages = {
  gl: {
    brand: 'Sae Fora',
    presentation: 'Información meteorolóxica para escoller rutas de sendeirismo e entender as condicións previstas.',
    entry: {
      catalogueLink: 'Ir ao catálogo de rutas',
    },
    service: {
      available: 'O servizo está dispoñible.',
      loading: 'Comprobando a dispoñibilidade do servizo.',
      unavailable: 'O servizo non está dispoñible neste momento.',
    },
    catalogue: {
      title: 'Rutas de sendeirismo',
      loading: 'Cargando as rutas.',
      empty: 'Aínda non hai rutas dispoñibles no catálogo.',
      filteredEmpty: 'Non hai rutas que se axusten á duración máxima escollida.',
      error: 'Non foi posible cargar as rutas. Téntao de novo.',
      retry: 'Reintentar',
      loaded: 'Rutas cargadas.',
      moreRemaining: 'Hai máis rutas no catálogo que non se amosan aquí.',
      loadMore: 'Cargar máis',
      loadingMore: 'Cargando máis rutas.',
      moreError: 'Non foi posible cargar máis rutas. Téntao de novo.',
      noMore: 'Non hai máis rutas.',
      duration: {
        label: 'Duración máxima',
        any: 'Calquera duración',
        limits: { 120: 'Ata 2 h', 240: 'Ata 4 h', 360: 'Ata 6 h', 480: 'Ata 8 h' },
      },
      /** Shown when a shared link carried a malformed filter, which was not applied. */
      linkNotices: {
        bbox: 'A zona indicada na ligazón non é válida e non se aplicou.',
        maxDurationMinutes: 'A duración máxima indicada na ligazón non é válida e non se aplicou.',
      },
    },
    detail: {
      title: 'Ruta de sendeirismo',
      loading: 'Cargando a ruta.',
      loaded: 'Ruta cargada.',
      replaced: 'Ruta cargada coa publicación vixente, que pode non coincidir coa amosada antes.',
      unavailable: 'Esta ruta non está dispoñible.',
      error: 'Non foi posible cargar a ruta. Téntao de novo.',
      retry: 'Reintentar',
      catalogueLink: 'Volver ao catálogo de rutas',
      accessReviewed: 'Última revisión do acceso',
      accessNote: 'É a data da última revisión rexistrada do acceso; non garante que hoxe se poida acceder nin que a ruta sexa segura.',
      attribution: 'Autoría e fonte',
    },
    evaluation: {
      title: 'Valoración meteorolóxica',
      loading: 'Consultando a valoración meteorolóxica.',
      loaded: 'Valoración meteorolóxica cargada.',
      noFavorable: 'Ningunha xanela candidata ten unha valoración favorable; amósanse todas coa súa categoría.',
      noPromotedRun: 'Non hai ningunha execución da predición dispoñible, polo que non se ofrecen xanelas candidatas.',
      noHorizon: 'A predición dispoñible xa non cobre ningunha hora futura, polo que non se ofrecen xanelas candidatas.',
      insufficientHorizon: 'O horizonte da predición dispoñible non cobre a duración completa da ruta, polo que non se ofrecen xanelas candidatas.',
      /** {hours} is the supplied maximum evaluated duration. */
      unsupportedDuration: 'A valoración só cobre rutas de ata {hours} h redondeadas; esta ruta non se valora nin se substitúe por unha xanela máis curta.',
      temporaryFailure: 'Non foi posible valorar a predición neste momento. Téntao de novo.',
      invalid: 'Non foi posible amosar a valoración. Téntao de novo.',
      retry: 'Reintentar',
      editorialDuration: 'Duración prevista',
      evaluatedDuration: 'Duración valorada (redondeada á hora superior)',
      candidates: 'Xanelas candidatas',
      day: 'Día',
      /** {day} is the selected local date; the count of shown windows is one. */
      dayShownOne: '{day}: 1 xanela candidata.',
      /** {day} is the selected local date; {count} is the number of shown windows. */
      dayShownOther: '{day}: {count} xanelas candidatas.',
      previousDayUnavailable: 'O día seleccionado antes xa non ten xanelas candidatas.',
      /** Explains why the day requested by a shared link is not the one shown. */
      linkedDay: {
        invalidFirstDay: 'O día indicado na ligazón non é válido; amósase o primeiro día dispoñible.',
        invalidNoDays: 'O día indicado na ligazón non é válido.',
        unavailableFirstDay: 'O día indicado na ligazón non ten xanelas candidatas; amósase o primeiro día dispoñible.',
        unavailableNoDays: 'Non se pode amosar o día indicado na ligazón porque non hai xanelas candidatas.',
      },
      categories: {
        favorable: 'Favorable',
        mixed: 'Mixta',
        unfavorable: 'Desfavorable',
        incomplete: 'Valoración incompleta: faltan datos necesarios e non se asigna categoría',
      },
      limitingCondition: 'Condición limitante principal',
      conditions: { precipitation: 'precipitación', wind: 'vento', temperature: 'temperatura', daylight: 'luz diurna' },
      evidence: {
        show: 'Ver condicións',
        /** {window} names the candidate's local start and end. */
        showFor: 'Ver condicións da xanela {window}',
        indicators: { precipitation: 'Precipitación', wind: 'Vento', temperature: 'Temperatura', daylight: 'Luz diurna' },
        indicatorList: 'Indicadores de condición',
        worstKnown: 'Peor categoría cos datos coñecidos',
        worstObservation: 'Peor observación',
        noWorstObservation: 'Non hai ningunha peor observación dispoñible.',
        absences: 'Datos non dispoñibles',
        /** {order} is the supplied 1-based editorial order of the evaluation point. */
        point: 'Punto {order}',
        /** {value} is the supplied hourly precipitation. */
        precipitation: '{value} mm de precipitación horaria',
        /** {value} is the supplied wind speed. */
        wind: '{value} km/h',
        /** {value} is the supplied wind direction. */
        windDirection: 'dirección {value}°',
        /** {value} is the supplied air temperature. */
        temperature: '{value} °C',
        evaluatedInstant: 'instante valorado',
        sunrise: 'saída do sol',
        sunset: 'posta do sol',
        solarDate: 'data solar UTC',
        causes: {
          missing: 'falta o dato',
          source_absent: 'a fonte non ofreceu o dato',
          target_error: 'houbo un erro ao consultar este punto',
          normalization_rejected: 'o dato rexeitouse ao normalizalo',
          unprocessed: 'o dato non se procesou',
          attempt_failed: 'fallou o intento de obter o dato',
          not_attempted: 'non se intentou obter o dato',
        },
        snow: {
          title: 'Neve: información complementaria',
          note: 'Esta información non cambia a categoría da xanela. Que non haxa avisos informativos non quere dicir que non haxa neve.',
          none: 'Non se subministrou información de cota de neve para esta xanela.',
          readings: 'Cotas de neve',
          /** {value} is the supplied snow level. */
          reading: 'cota de neve de {value} m',
          absences: 'Cotas de neve non dispoñibles',
          warnings: 'Avisos informativos',
          /** {value} is the supplied lowest snow level. */
          nearPoint: 'cota de neve próxima ao punto, mínima de {value} m',
        },
      },
    },
    forecastContext: {
      title: 'Predición consultada',
      consultedAt: 'Consulta da predición',
      model: 'Modelo',
      grid: 'Malla',
      referenceTime: 'Instante de referencia da execución',
      runAge: 'Antigüidade da execución no momento da consulta',
      /** {hours}, {minutes} and {seconds} are the parts of a supplied age; seconds may be fractional. */
      age: '{hours} h {minutes} min {seconds} s',
      noRun: 'Este resultado non usou ningunha execución da predición.',
      /** {age} is the age supplied with the stale-run warning. */
      staleRun: 'Execución antiga: segue usándose aínda que xa debería haber unha máis recente. Antigüidade indicada no aviso: {age}.',
      refresh: 'Actualizar predición',
      retry: 'Reintentar',
      updating: 'Actualizando a predición. Mentres tanto amósase a consulta anterior.',
      updated: 'Predición actualizada.',
      failed: 'Non foi posible actualizar a predición. Amósase a consulta anterior, coas súas datas. Téntao de novo.',
    },
    methodology: {
      summary: 'Como valoramos as condicións',
      /** {version} is the supplied applied policy version. */
      applied: 'Esta valoración aplicou a política {version}.',
      /** {version} is the supplied applied policy version, whose criteria this page cannot explain. */
      unknown: 'Esta valoración aplicou a política {version}. Os seus criterios non están dispoñibles nesta páxina.',
      /** {version} is the documented policy version. */
      documented: 'Esta consulta non ten dispoñible ningunha política de valoración aplicada. Descríbese a política documentada {version}, sen afirmar que se usase nesta consulta.',
      source: 'Fonte da predición',
      sourceName: 'MeteoGalicia (MeteoSIX)',
      noRun: 'Esta consulta non ten ningunha execución da predición.',
      /** {version} is the explained policy version. */
      caption: 'Límites da política {version}. Os límites inferiores de cada tramo inclúense.',
      indicator: 'Indicador',
      /** Placeholders are the explained policy's numeric limits. */
      limits: {
        precipitation: {
          label: 'Precipitación da hora anterior',
          favorable: '< {mixedFrom} mm',
          mixed: '≥ {mixedFrom} e < {unfavorableFrom} mm',
          unfavorable: '≥ {unfavorableFrom} mm',
        },
        wind: {
          label: 'Vento medio',
          favorable: '< {mixedFrom} km/h',
          mixed: '≥ {mixedFrom} e < {unfavorableFrom} km/h',
          unfavorable: '≥ {unfavorableFrom} km/h',
        },
        temperature: {
          label: 'Temperatura do aire',
          favorable: '≥ {favorableFrom} e < {mixedFrom} °C',
          mixed: '≥ {unfavorableBelow} e < {favorableFrom} °C, ou ≥ {mixedFrom} e < {unfavorableFrom} °C',
          unfavorable: '< {unfavorableBelow} ou ≥ {unfavorableFrom} °C',
        },
        daylight: {
          label: 'Luz diúrna',
          favorable: 'Toda a xanela entre a saída e a posta do sol, extremos incluídos',
          mixed: 'Noutro caso, dentro dos {margin} minutos anteriores á saída ou posteriores á posta do sol',
          unfavorable: 'Fóra desas marxes, ou se a xanela alcanza a seguinte data UTC',
        },
      },
      /** {factor} converts m/s into km/h; {step} is the rounding step in km/h. */
      wind: 'O vento chega en m/s: multiplícase por {factor} e redondéase a {step} km/h antes de comparalo cos límites. Os refachos non se valoran.',
      daylight: 'A luz diúrna usa a saída e a posta do sol da data UTC do inicio da xanela, aínda que as horas das xanelas se amosan na hora de Europe/Madrid.',
      window: 'Valórase a xanela completa en todos os puntos de avaliación, sen simular o avance pola ruta. A temperatura, o vento e a cota de neve examínanse desde o inicio ata o final, ambos incluídos. A precipitación describe a hora anterior, polo que se examina desde unha hora despois do inicio ata o final.',
      precedence: 'A evidencia menos favorable determina cada categoría, nesta orde: desfavorable, incompleta, mixta e favorable. Unha condición desfavorable coñecida prevalece aínda que falten datos; se non a hai, a falta dun dato necesario pode impedir unha categoría completa.',
      notices: 'Os avisos de cota de neve e de execución antiga son informativos e non cambian as categorías. Que non haxa aviso de neve non significa que non haxa neve.',
      uncertainty: 'A predición é unha estimación con incerteza, non unha observación. Unha categoría favorable non garante o tempo futuro nin certifica que a ruta ou a actividade sexan seguras.',
      access: 'A data de revisión do acceso non garante que hoxe se poida acceder á ruta.',
    },
    calendar: {
      /** Sunday first, matching Date#getUTCDay. */
      weekdays: ['domingo', 'luns', 'martes', 'mércores', 'xoves', 'venres', 'sábado'],
    },
    routeFacts: {
      duration: 'Duración prevista',
      distance: 'Distancia',
      ascent: 'Desnivel positivo',
      units: {
        hours: 'h',
        minutes: 'min',
        kilometres: 'km',
        metres: 'm',
      },
    },
  },
  es: {
    brand: 'Sae Fora',
    presentation: 'Información meteorológica para elegir rutas de senderismo y entender las condiciones previstas.',
    entry: {
      catalogueLink: 'Ir al catálogo de rutas',
    },
    service: {
      available: 'El servicio está disponible.',
      loading: 'Comprobando la disponibilidad del servicio.',
      unavailable: 'El servicio no está disponible en este momento.',
    },
    catalogue: {
      title: 'Rutas de senderismo',
      loading: 'Cargando las rutas.',
      empty: 'Todavía no hay rutas disponibles en el catálogo.',
      filteredEmpty: 'No hay rutas que se ajusten a la duración máxima elegida.',
      error: 'No ha sido posible cargar las rutas. Inténtalo de nuevo.',
      retry: 'Reintentar',
      loaded: 'Rutas cargadas.',
      moreRemaining: 'Hay más rutas en el catálogo que no se muestran aquí.',
      loadMore: 'Cargar más',
      loadingMore: 'Cargando más rutas.',
      moreError: 'No ha sido posible cargar más rutas. Inténtalo de nuevo.',
      noMore: 'No hay más rutas.',
      duration: {
        label: 'Duración máxima',
        any: 'Cualquier duración',
        limits: { 120: 'Hasta 2 h', 240: 'Hasta 4 h', 360: 'Hasta 6 h', 480: 'Hasta 8 h' },
      },
      /** Shown when a shared link carried a malformed filter, which was not applied. */
      linkNotices: {
        bbox: 'La zona indicada en el enlace no es válida y no se ha aplicado.',
        maxDurationMinutes: 'La duración máxima indicada en el enlace no es válida y no se ha aplicado.',
      },
    },
    detail: {
      title: 'Ruta de senderismo',
      loading: 'Cargando la ruta.',
      loaded: 'Ruta cargada.',
      replaced: 'Ruta cargada con la publicación vigente, que puede no coincidir con la mostrada antes.',
      unavailable: 'Esta ruta no está disponible.',
      error: 'No ha sido posible cargar la ruta. Inténtalo de nuevo.',
      retry: 'Reintentar',
      catalogueLink: 'Volver al catálogo de rutas',
      accessReviewed: 'Última revisión del acceso',
      accessNote: 'Es la fecha de la última revisión registrada del acceso; no garantiza que hoy se pueda acceder ni que la ruta sea segura.',
      attribution: 'Autoría y fuente',
    },
    evaluation: {
      title: 'Valoración meteorológica',
      loading: 'Consultando la valoración meteorológica.',
      loaded: 'Valoración meteorológica cargada.',
      noFavorable: 'Ninguna ventana candidata tiene una valoración favorable; se muestran todas con su categoría.',
      noPromotedRun: 'No hay ninguna ejecución de la predicción disponible, por lo que no se ofrecen ventanas candidatas.',
      noHorizon: 'La predicción disponible ya no cubre ninguna hora futura, por lo que no se ofrecen ventanas candidatas.',
      insufficientHorizon: 'El horizonte de la predicción disponible no cubre la duración completa de la ruta, por lo que no se ofrecen ventanas candidatas.',
      unsupportedDuration: 'La valoración solo cubre rutas de hasta {hours} h redondeadas; esta ruta no se valora ni se sustituye por una ventana más corta.',
      temporaryFailure: 'No ha sido posible valorar la predicción en este momento. Inténtalo de nuevo.',
      invalid: 'No ha sido posible mostrar la valoración. Inténtalo de nuevo.',
      retry: 'Reintentar',
      editorialDuration: 'Duración prevista',
      evaluatedDuration: 'Duración valorada (redondeada a la hora superior)',
      candidates: 'Ventanas candidatas',
      day: 'Día',
      dayShownOne: '{day}: 1 ventana candidata.',
      dayShownOther: '{day}: {count} ventanas candidatas.',
      previousDayUnavailable: 'El día seleccionado antes ya no tiene ventanas candidatas.',
      /** Explains why the day requested by a shared link is not the one shown. */
      linkedDay: {
        invalidFirstDay: 'El día indicado en el enlace no es válido; se muestra el primer día disponible.',
        invalidNoDays: 'El día indicado en el enlace no es válido.',
        unavailableFirstDay: 'El día indicado en el enlace no tiene ventanas candidatas; se muestra el primer día disponible.',
        unavailableNoDays: 'No se puede mostrar el día indicado en el enlace porque no hay ventanas candidatas.',
      },
      categories: {
        favorable: 'Favorable',
        mixed: 'Mixta',
        unfavorable: 'Desfavorable',
        incomplete: 'Valoración incompleta: faltan datos necesarios y no se asigna categoría',
      },
      limitingCondition: 'Condición limitante principal',
      conditions: { precipitation: 'precipitación', wind: 'viento', temperature: 'temperatura', daylight: 'luz diurna' },
      evidence: {
        show: 'Ver condiciones',
        showFor: 'Ver condiciones de la ventana {window}',
        indicators: { precipitation: 'Precipitación', wind: 'Viento', temperature: 'Temperatura', daylight: 'Luz diurna' },
        indicatorList: 'Indicadores de condición',
        worstKnown: 'Peor categoría con los datos conocidos',
        worstObservation: 'Peor observación',
        noWorstObservation: 'No hay ninguna peor observación disponible.',
        absences: 'Datos no disponibles',
        point: 'Punto {order}',
        precipitation: '{value} mm de precipitación horaria',
        wind: '{value} km/h',
        windDirection: 'dirección {value}°',
        temperature: '{value} °C',
        evaluatedInstant: 'instante valorado',
        sunrise: 'salida del sol',
        sunset: 'puesta del sol',
        solarDate: 'fecha solar UTC',
        causes: {
          missing: 'falta el dato',
          source_absent: 'la fuente no ofreció el dato',
          target_error: 'hubo un error al consultar este punto',
          normalization_rejected: 'el dato se rechazó al normalizarlo',
          unprocessed: 'el dato no se procesó',
          attempt_failed: 'falló el intento de obtener el dato',
          not_attempted: 'no se intentó obtener el dato',
        },
        snow: {
          title: 'Nieve: información complementaria',
          note: 'Esta información no cambia la categoría de la ventana. Que no haya avisos informativos no quiere decir que no haya nieve.',
          none: 'No se ha suministrado información de cota de nieve para esta ventana.',
          readings: 'Cotas de nieve',
          reading: 'cota de nieve de {value} m',
          absences: 'Cotas de nieve no disponibles',
          warnings: 'Avisos informativos',
          nearPoint: 'cota de nieve próxima al punto, mínima de {value} m',
        },
      },
    },
    forecastContext: {
      title: 'Predicción consultada',
      consultedAt: 'Consulta de la predicción',
      model: 'Modelo',
      grid: 'Malla',
      referenceTime: 'Instante de referencia de la ejecución',
      runAge: 'Antigüedad de la ejecución en el momento de la consulta',
      age: '{hours} h {minutes} min {seconds} s',
      noRun: 'Este resultado no usó ninguna ejecución de la predicción.',
      staleRun: 'Ejecución antigua: se sigue utilizando aunque ya debería existir una más reciente. Antigüedad indicada en el aviso: {age}.',
      refresh: 'Actualizar predicción',
      retry: 'Reintentar',
      updating: 'Actualizando la predicción. Mientras tanto se muestra la consulta anterior.',
      updated: 'Predicción actualizada.',
      failed: 'No ha sido posible actualizar la predicción. Se muestra la consulta anterior, con sus fechas. Inténtalo de nuevo.',
    },
    methodology: {
      summary: 'Cómo valoramos las condiciones',
      /** {version} is the supplied applied policy version. */
      applied: 'Esta valoración aplicó la política {version}.',
      /** {version} is the supplied applied policy version, whose criteria this page cannot explain. */
      unknown: 'Esta valoración aplicó la política {version}. Sus criterios no están disponibles en esta página.',
      /** {version} is the documented policy version. */
      documented: 'Esta consulta no tiene disponible ninguna política de valoración aplicada. Se describe la política documentada {version}, sin afirmar que se usase en esta consulta.',
      source: 'Fuente de la predicción',
      sourceName: 'MeteoGalicia (MeteoSIX)',
      noRun: 'Esta consulta no tiene ninguna ejecución de la predicción.',
      /** {version} is the explained policy version. */
      caption: 'Límites de la política {version}. Los límites inferiores de cada tramo se incluyen.',
      indicator: 'Indicador',
      /** Placeholders are the explained policy's numeric limits. */
      limits: {
        precipitation: {
          label: 'Precipitación de la hora anterior',
          favorable: '< {mixedFrom} mm',
          mixed: '≥ {mixedFrom} y < {unfavorableFrom} mm',
          unfavorable: '≥ {unfavorableFrom} mm',
        },
        wind: {
          label: 'Viento medio',
          favorable: '< {mixedFrom} km/h',
          mixed: '≥ {mixedFrom} y < {unfavorableFrom} km/h',
          unfavorable: '≥ {unfavorableFrom} km/h',
        },
        temperature: {
          label: 'Temperatura del aire',
          favorable: '≥ {favorableFrom} y < {mixedFrom} °C',
          mixed: '≥ {unfavorableBelow} y < {favorableFrom} °C, o ≥ {mixedFrom} y < {unfavorableFrom} °C',
          unfavorable: '< {unfavorableBelow} o ≥ {unfavorableFrom} °C',
        },
        daylight: {
          label: 'Luz diurna',
          favorable: 'Toda la ventana entre la salida y la puesta del sol, extremos incluidos',
          mixed: 'En otro caso, dentro de los {margin} minutos anteriores a la salida o posteriores a la puesta del sol',
          unfavorable: 'Fuera de esos márgenes, o si la ventana alcanza la siguiente fecha UTC',
        },
      },
      /** {factor} converts m/s into km/h; {step} is the rounding step in km/h. */
      wind: 'El viento llega en m/s: se multiplica por {factor} y se redondea a {step} km/h antes de compararlo con los límites. Las rachas no se valoran.',
      daylight: 'La luz diurna usa la salida y la puesta del sol de la fecha UTC del inicio de la ventana, aunque las horas de las ventanas se muestran en la hora de Europe/Madrid.',
      window: 'Se valora la ventana completa en todos los puntos de evaluación, sin simular el avance por la ruta. La temperatura, el viento y la cota de nieve se examinan desde el inicio hasta el final, ambos incluidos. La precipitación describe la hora anterior, por lo que se examina desde una hora después del inicio hasta el final.',
      precedence: 'La evidencia menos favorable determina cada categoría, en este orden: desfavorable, incompleta, mixta y favorable. Una condición desfavorable conocida prevalece aunque falten datos; si no la hay, la falta de un dato necesario puede impedir una categoría completa.',
      notices: 'Los avisos de cota de nieve y de ejecución antigua son informativos y no cambian las categorías. Que no haya aviso de nieve no significa que no haya nieve.',
      uncertainty: 'La predicción es una estimación con incertidumbre, no una observación. Una categoría favorable no garantiza el tiempo futuro ni certifica que la ruta o la actividad sean seguras.',
      access: 'La fecha de revisión del acceso no garantiza que hoy se pueda acceder a la ruta.',
    },
    calendar: {
      weekdays: ['domingo', 'lunes', 'martes', 'miércoles', 'jueves', 'viernes', 'sábado'],
    },
    routeFacts: {
      duration: 'Duración prevista',
      distance: 'Distancia',
      ascent: 'Desnivel positivo',
      units: {
        hours: 'h',
        minutes: 'min',
        kilometres: 'km',
        metres: 'm',
      },
    },
  },
} as const
