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
  },
} as const
