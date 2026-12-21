import { withGalicianFallback } from '../i18n/locales.ts'

/** Editorial paths and equivalent Galician and Spanish methodology copy. */
export const methodologyPaths = {
  gl: '/metodoloxia/',
  es: '/es/metodologia/',
  en: '/en/methodology/',
  fr: '/fr/methodologie/',
  de: '/de/methodik/',
} as const

export const methodologyMessages = withGalicianFallback({
  gl: {
    title: 'Metodoloxía',
    description: 'Como valora Sae Fora as condicións para o sendeirismo: indicadores, que empeora un tramo, valoración incompleta e alcance do histórico.',
    introduction: 'Sae Fora traduce a predición de MeteoGalicia (MeteoSIX) para axudarche a decidir cando saír. Unha valoración favorable non garante o tempo que vai facer nin que a saída sexa segura.',
    evaluation: 'Como valoramos cada tramo',
    policy: 'Criterios aplicados:',
    indicators: 'Miramos catro cousas en cada tramo: precipitación, vento medio, temperatura do aire e luz diúrna. Nunha ruta revisamos todas as horas en varios puntos do trazado; nunha localización, no punto que escolliches.',
    limitingHeading: 'O peor dato decide o resultado',
    limitingExample: 'Se choven 3 mm nunha soa hora en calquera punto da ruta, a precipitación sae desfavorable e todo o tramo queda desfavorable, aínda que no resto das horas faga bo tempo.',
    missingHeading: 'Se falta algún dato',
    missingExample: 'Se falta a temperatura pero o demais é favorable, a valoración queda incompleta porque ese dato podería cambiar o resultado. Se xa hai 3 mm de chuvia nunha hora, o tramo é desfavorable e avisamos igualmente de que falta a temperatura.',
    notices: 'Os avisos de cota de neve próxima ou de predición sen actualizar son só informativos e non cambian a categoría.',
    observations: 'Que mostra o histórico dunha estación',
    source: 'A predición estima o que pode pasar. As observacións recollen o que mediu MeteoGalicia nese lugar. Se un valor aparece como interpolado, é unha estimación da fonte para cubrir un oco: nas estatísticas só contan as medidas orixinais válidas desa mesma estación e variable.',
    coverage: 'A distancia e a diferenza de altitude marcan ata que punto unha estación representa outro sitio. Ademais, a calidade e a cobertura real de cada variable deciden cantos días e anos entran na comparación. O histórico describe só o que pasou na estación.',
    archive: 'Consultar observacións históricas',
  },
  es: {
    title: 'Metodología',
    description: 'Cómo valora Sae Fora las condiciones para el senderismo: indicadores, qué empeora un tramo, valoración incompleta y alcance del histórico.',
    introduction: 'Sae Fora traduce la predicción de MeteoGalicia (MeteoSIX) para ayudarte a decidir cuándo salir. Una valoración favorable no garantiza el tiempo que hará ni que la salida sea segura.',
    evaluation: 'Cómo valoramos cada tramo',
    policy: 'Criterios aplicados:',
    indicators: 'Miramos cuatro cosas en cada tramo: precipitación, viento medio, temperatura del aire y luz diurna. En una ruta revisamos todas las horas en varios puntos del trazado; en una localización, en el punto que elegiste.',
    limitingHeading: 'El peor dato decide el resultado',
    limitingExample: 'Si caen 3 mm en una sola hora en cualquier punto de la ruta, la precipitación sale desfavorable y todo el tramo queda desfavorable, aunque el resto de las horas haga buen tiempo.',
    missingHeading: 'Si falta algún dato',
    missingExample: 'Si falta la temperatura pero lo demás es favorable, la valoración queda incompleta porque ese dato podría cambiar el resultado. Si ya hay 3 mm de lluvia en una hora, el tramo es desfavorable y avisamos igualmente de que falta la temperatura.',
    notices: 'Los avisos de cota de nieve cercana o de predicción sin actualizar son solo informativos y no cambian la categoría.',
    observations: 'Qué muestra el histórico de una estación',
    source: 'La predicción estima lo que puede pasar. Las observaciones recogen lo que midió MeteoGalicia en ese lugar. Si un valor aparece como interpolado, es una estimación de la fuente para cubrir un hueco: en las estadísticas solo cuentan las medidas originales válidas de esa misma estación y variable.',
    coverage: 'La distancia y la diferencia de altitud marcan hasta qué punto una estación representa otro sitio. Además, la calidad y la cobertura real de cada variable deciden cuántos días y años entran en la comparación. El histórico describe solo lo que pasó en la estación.',
    archive: 'Consultar observaciones históricas',
  },
})
