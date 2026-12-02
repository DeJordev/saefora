/** Editorial paths and equivalent Galician and Spanish methodology copy. */
export const methodologyPaths = {
  gl: '/metodoloxia/',
  es: '/es/metodologia/',
} as const

export const methodologyMessages = {
  gl: {
    title: 'Metodoloxía',
    description: 'Como valora Sae Fora as condicións para o sendeirismo: indicadores, condición limitante, valoración incompleta e alcance do histórico de observacións.',
    introduction: 'Sae Fora interpreta a predición de MeteoGalicia (MeteoSIX) para axudarche a escoller cando saír. Unha valoración favorable non garante o tempo futuro nin a seguridade da actividade.',
    evaluation: 'Como valoramos unha xanela',
    policy: 'Versión da política de sendeirismo',
    indicators: 'Os catro indicadores son a precipitación, o vento medio, a temperatura do aire e a luz diúrna. Nunha ruta revísase toda a xanela en cada punto de avaliación. Nunha localización revísase a xanela no punto consultado.',
    limitingHeading: 'A peor condición pode decidir o resultado',
    limitingExample: 'Se a predición dá 3 mm nunha soa hora nun punto dunha ruta, a precipitación é desfavorable. A xanela enteira queda desfavorable aínda que o resto das horas e dos puntos teñan condicións favorables.',
    missingHeading: 'Cando falta un dato da predición',
    missingExample: 'Se falta a temperatura nun punto e o resto dos datos é favorable, a valoración queda incompleta porque a temperatura podería cambiar a categoría. Se xa hai 3 mm de precipitación nunha hora, a xanela queda desfavorable e a ausencia de temperatura segue indicada.',
    notices: 'Os avisos de cota de neve próxima ou de predición antiga son informativos e non cambian a categoría.',
    observations: 'Que conta o histórico dunha estación',
    source: 'A predición estima condicións futuras. Unha medición de estación recolle o que rexistrou MeteoGalicia nese lugar. Un valor interpolado é unha estimación identificada no histórico. Nas estatísticas só contan as medicións orixinais válidas da mesma estación e magnitude.',
    coverage: 'A distancia e a diferenza de altitude limitan o que unha estación pode contarche sobre outro punto. A calidade, os ocos e a cobertura real de cada magnitude determinan cantos días e anos poden contribuír á comparación. As comparacións describen o pasado na estación.',
    archive: 'Consultar observacións históricas',
  },
  es: {
    title: 'Metodología',
    description: 'Cómo valora Sae Fora las condiciones para el senderismo: indicadores, condición limitante, valoración incompleta y alcance del histórico de observaciones.',
    introduction: 'Sae Fora interpreta la predicción de MeteoGalicia (MeteoSIX) para ayudarte a elegir cuándo salir. Una valoración favorable no garantiza el tiempo futuro ni la seguridad de la actividad.',
    evaluation: 'Cómo valoramos una ventana',
    policy: 'Versión de la política de senderismo',
    indicators: 'Los cuatro indicadores son la precipitación, el viento medio, la temperatura del aire y la luz diurna. En una ruta se revisa toda la ventana en cada punto de evaluación. En una localización se revisa la ventana en el punto consultado.',
    limitingHeading: 'La peor condición puede decidir el resultado',
    limitingExample: 'Si la predicción da 3 mm en una sola hora en un punto de una ruta, la precipitación es desfavorable. La ventana entera queda desfavorable aunque el resto de las horas y los puntos tengan condiciones favorables.',
    missingHeading: 'Cuando falta un dato de la predicción',
    missingExample: 'Si falta la temperatura en un punto y el resto de los datos es favorable, la valoración queda incompleta porque la temperatura podría cambiar la categoría. Si ya hay 3 mm de precipitación en una hora, la ventana queda desfavorable y la ausencia de temperatura sigue indicada.',
    notices: 'Los avisos de cota de nieve cercana o de predicción antigua son informativos y no cambian la categoría.',
    observations: 'Qué cuenta el histórico de una estación',
    source: 'La predicción estima condiciones futuras. Una medición de estación recoge lo que registró MeteoGalicia en ese lugar. Un valor interpolado es una estimación identificada en el histórico. En las estadísticas solo cuentan las mediciones originales válidas de la misma estación y magnitud.',
    coverage: 'La distancia y la diferencia de altitud limitan lo que una estación puede contarte sobre otro punto. La calidad, los huecos y la cobertura real de cada magnitud determinan cuántos días y años pueden contribuir a la comparación. Las comparaciones describen el pasado en la estación.',
    archive: 'Consultar observaciones históricas',
  },
}
