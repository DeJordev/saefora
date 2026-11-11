import type { Locale } from '../i18n/messages'

/**
 * Canonical Galician and semantically equivalent Spanish strings of the
 * geographic-name search, with the same keys and placeholders in both
 * locales. Attribution texts are the licensors' required formulas and stay
 * verbatim in every locale.
 */
export const searchMessages = {
  gl: {
    heading: 'Buscar un lugar polo nome',
    disclosure: 'Ao premer «Buscar», o texto envíase a CartoCiudad a través do servidor de Sae Fora; ao Nomenclátor Xeográfico Básico de España (NGBE) só chegan os identificadores dos resultados. Ao escoller un resultado, envíanse só a súa fonte e o seu identificador, a través do mesmo servidor, a CartoCiudad ou ao NGBE para obter o punto que o representa. Mentres escribes non se envía nada. Non podemos garantir como conservan as fontes as peticións nin que estean dispoñibles.',
    coordinateAlternative: 'Se xa coñeces as coordenadas, podes escribilas no formulario de coordenadas sen buscar.',
    label: 'Nome do lugar',
    hint: 'Entre 2 e 100 caracteres, por exemplo Monte Pindo.',
    submit: 'Buscar',
    retry: 'Buscar de novo',
    sources: 'Fontes:',
    results: 'Resultados da busca',
    choiceNotice: 'Escoller un resultado aínda non consulta o tempo.',
    limited: 'A lista mostra como moito 10 resultados, na orde en que os entrega a fonte.',
    incomplete: 'A busca pode estar incompleta: é posible que falten lugares. Proba cun nome máis concreto.',
    kinds: {
      population: 'Poboación (CartoCiudad)',
      /** {code} is the official NGBE class code; one family label prefixes it. */
      ngbe: {
        '2.1': 'Poboación, NGBE {code}',
        '4': 'Orografía ou área xeográfica, NGBE {code}',
        '5': 'Hidrografía continental, NGBE {code}',
        '6': 'Relevo ou hidrografía costeira, NGBE {code}',
        other: 'Entidade xeográfica, NGBE {code}',
      },
    },
    /** {name} is a municipality or province exactly as the source supplies it. */
    municipality: 'concello de {name}',
    province: 'provincia de {name}',
    /** {latitude} and {longitude} are decimal degrees of the source point. */
    coordinate: 'latitude {latitude}, lonxitude {longitude}',
    /** {source} and {id} identify the result in its source. */
    identity: 'identificador {source} {id}',
    sourceNames: { cartociudad_population: 'CartoCiudad', ngbe: 'NGBE' },
    status: {
      loading: 'Buscando lugares.',
      /** {count} is the number of results shown. */
      found: 'Atopáronse {count} lugares.',
      foundOne: 'Atopouse 1 lugar.',
      empty: 'Non se atopou ningún lugar con ese nome. Proba con outro nome ou escribe as coordenadas.',
      invalid_request: 'Escribe un nome de 2 a 100 caracteres, sen caracteres de control.',
      busy: 'O servizo de busca está ocupado neste momento. Téntao de novo nuns segundos ou escribe as coordenadas.',
      source_unavailable: 'Non foi posible consultar as fontes de nomes. Téntao de novo ou escribe as coordenadas.',
      unexpected_response: 'Non foi posible interpretar a resposta da busca. Téntao de novo ou escribe as coordenadas.',
      network: 'Non foi posible conectar co servizo de busca. Téntao de novo ou escribe as coordenadas.',
      timeout: 'A busca tardou demasiado en responder. Téntao de novo ou escribe as coordenadas.',
    },
  },
  es: {
    heading: 'Buscar un lugar por el nombre',
    disclosure: 'Al pulsar «Buscar», el texto se envía a CartoCiudad a través del servidor de Sae Fora; al Nomenclátor Geográfico Básico de España (NGBE) solo llegan los identificadores de los resultados. Al elegir un resultado, se envían solo su fuente y su identificador, a través del mismo servidor, a CartoCiudad o al NGBE para obtener el punto que lo representa. Mientras escribes no se envía nada. No podemos garantizar cómo conservan las fuentes las peticiones ni que estén disponibles.',
    coordinateAlternative: 'Si ya conoces las coordenadas, puedes escribirlas en el formulario de coordenadas sin buscar.',
    label: 'Nombre del lugar',
    hint: 'Entre 2 y 100 caracteres, por ejemplo Monte Pindo.',
    submit: 'Buscar',
    retry: 'Buscar de nuevo',
    sources: 'Fuentes:',
    results: 'Resultados de la búsqueda',
    choiceNotice: 'Elegir un resultado todavía no consulta el tiempo.',
    limited: 'La lista muestra como mucho 10 resultados, en el orden en que los entrega la fuente.',
    incomplete: 'La búsqueda puede estar incompleta: es posible que falten lugares. Prueba con un nombre más concreto.',
    kinds: {
      population: 'Población (CartoCiudad)',
      ngbe: {
        '2.1': 'Población, NGBE {code}',
        '4': 'Orografía o área geográfica, NGBE {code}',
        '5': 'Hidrografía continental, NGBE {code}',
        '6': 'Relieve o hidrografía costera, NGBE {code}',
        other: 'Entidad geográfica, NGBE {code}',
      },
    },
    municipality: 'municipio de {name}',
    province: 'provincia de {name}',
    coordinate: 'latitud {latitude}, longitud {longitude}',
    identity: 'identificador {source} {id}',
    sourceNames: { cartociudad_population: 'CartoCiudad', ngbe: 'NGBE' },
    status: {
      loading: 'Buscando lugares.',
      found: 'Se han encontrado {count} lugares.',
      foundOne: 'Se ha encontrado 1 lugar.',
      empty: 'No se ha encontrado ningún lugar con ese nombre. Prueba con otro nombre o escribe las coordenadas.',
      invalid_request: 'Escribe un nombre de 2 a 100 caracteres, sin caracteres de control.',
      busy: 'El servicio de búsqueda está ocupado en este momento. Inténtalo de nuevo en unos segundos o escribe las coordenadas.',
      source_unavailable: 'No ha sido posible consultar las fuentes de nombres. Inténtalo de nuevo o escribe las coordenadas.',
      unexpected_response: 'No ha sido posible interpretar la respuesta de la búsqueda. Inténtalo de nuevo o escribe las coordenadas.',
      network: 'No ha sido posible conectar con el servicio de búsqueda. Inténtalo de nuevo o escribe las coordenadas.',
      timeout: 'La búsqueda ha tardado demasiado en responder. Inténtalo de nuevo o escribe las coordenadas.',
    },
  },
} as const satisfies Record<Locale, unknown>

/** Licensor attribution formulas, identical in every locale, each linked to its source. */
export const searchAttributions = [
  { text: 'CC BY 4.0 www.scne.es/productos.html#CartoCiudad', href: 'https://www.scne.es/productos.html#CartoCiudad' },
  { text: 'NGBE Continua CC-BY 4.0 ign.es', href: 'https://www.ign.es/' },
] as const
