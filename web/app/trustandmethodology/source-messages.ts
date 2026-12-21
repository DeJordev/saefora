import { withGalicianFallback } from '../i18n/locales.ts'

/** Public entries for the bilingual source and licence inventory. */
export const sourcePaths = {
  gl: '/fontes-e-licenzas/',
  es: '/es/fuentes-y-licencias/',
  en: '/en/sources-and-licenses/',
  fr: '/fr/sources-et-licences/',
  de: '/de/quellen-und-lizenzen/',
} as const

/** Publisher references shared by both translations. */
export const sourceReferences = {
  meteosix: 'https://abertos.xunta.gal/catalogo/medio-abiente/-/dataset/0274/',
  dailyStations: 'https://abertos.xunta.gal/catalogo/medio-abiente/-/dataset/0114/estaciones-meteorologicas',
  hourlyStations: 'https://abertos.xunta.gal/catalogo/medio-abiente/-/dataset/0689/datos-horarios-historicos-estaciones-meteorologicas',
  openStreetMap: 'https://www.openstreetmap.org/copyright',
  caminoFrances: 'https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0004/ruta-camino-frances',
  caminoIngles: 'https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0049/ruta-del-camino-ingles',
  caminoPrimitivo: 'https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0076/ruta-camino-primitivo',
  caminoFisterraMuxia: 'https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0255/ruta-camino-fisterra-muxia',
  caminoPortugues: 'https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0256/ruta-camino-portugues',
  caminoSuesteViaPrata: 'https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0258/ruta-camino-sueste-via-prata',
  caminoNorte: 'https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0259/ruta-camino-norte',
  caminoInverno: 'https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0390/ruta-camino-inverno',
  caminoPortuguesCosta: 'https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/0391/ruta-camino-portugues-costa',
  xunta: 'https://abertos.xunta.gal/condicions-de-uso',
  cartoCiudad: 'https://www.cartociudad.es/web/portal/faq',
  ngbe: 'https://api-features.ign.es/collections/namedplace',
  ign: 'https://www.ign.es/web/politica-datos',
  galiciaBoundary: 'https://www.scne.es/tablaProductos.html',
  code: 'https://www.gnu.org/licenses/agpl-3.0.html',
} as const

type SourceCopy = {
  title: string
  description: string
  sections: readonly {
    heading: string
    entries: readonly {
      description: string
      links?: readonly { reference: keyof typeof sourceReferences, label: string }[]
    }[]
  }[]
}

/** Source, use and attribution wording for each editorial page. */
export const sourceMessages = withGalicianFallback<Record<'gl' | 'es', SourceCopy>>({
  gl: {
    title: 'Fontes e licenzas',
    description: 'Fontes de datos, licenzas e atribucións de Sae Fora: MeteoGalicia, IGN, CartoCiudad, OpenStreetMap e datos abertos da Xunta de Galicia.',
    sections: [
      {
        heading: 'Predición e observacións',
        entries: [
          {
            description: 'MeteoGalicia (Xunta de Galicia) publica a predición do modelo WRF de 1 km a través de MeteoSIX. Sae Fora úsaa para valorar os tramos de sendeirismo. A ficha en Abert@s indica licenza CC BY-SA 4.0.',
            links: [{ reference: 'meteosix', label: 'Ficha de MeteoSIX en Abert@s' }],
          },
          {
            description: 'Os datos do arquivo histórico veñen da rede de estacións de MeteoGalicia, con licenza CC BY-SA 4.0 indicada por Abert@s nos conxuntos diarios e horarios. Xunto a cada medida mostramos a súa fonte.',
            links: [
              { reference: 'dailyStations', label: 'Ficha dos datos diarios das estacións' },
              { reference: 'hourlyStations', label: 'Ficha do histórico horario das estacións' },
            ],
          },
        ],
      },
      {
        heading: 'Rutas',
        entries: [
          {
            description: 'O catálogo incorpora trazados comunitarios de OpenStreetMap baixo ODbL 1.0 (© OpenStreetMap contributors) e os trazados turísticos non oficiais das etapas dos Camiños de Santiago publicados por Turismo de Galicia en nove conxuntos de Abert@s baixo CC BY-SA 4.0. O crédito é «Fonte dos datos: Xunta de Galicia» e na ficha mostramos a data de actualización cando a fonte a facilita.',
            links: [
              { reference: 'openStreetMap', label: 'Atribución e licenza de OpenStreetMap' },
              { reference: 'caminoFrances', label: 'Ficha do Camiño Francés en Abert@s' },
              { reference: 'caminoIngles', label: 'Ficha do Camiño Inglés en Abert@s' },
              { reference: 'caminoPrimitivo', label: 'Ficha do Camiño Primitivo en Abert@s' },
              { reference: 'caminoFisterraMuxia', label: 'Ficha do Camiño Fisterra–Muxía en Abert@s' },
              { reference: 'caminoPortugues', label: 'Ficha do Camiño Portugués en Abert@s' },
              { reference: 'caminoSuesteViaPrata', label: 'Ficha do Camiño Sueste–Vía da Prata en Abert@s' },
              { reference: 'caminoNorte', label: 'Ficha do Camiño do Norte en Abert@s' },
              { reference: 'caminoInverno', label: 'Ficha do Camiño de Inverno en Abert@s' },
              { reference: 'caminoPortuguesCosta', label: 'Ficha do Camiño Portugués da Costa en Abert@s' },
              { reference: 'xunta', label: 'Condicións de reutilización de Abert@s' },
            ],
          },
          {
            description: 'Cada ruta sincronizada indica na súa ficha o rexistro, o crédito e a licenza de orixe, sen revisión manual individual do estado nin do acceso. Nunha ruta revisada manualmente constan a última revisión do acceso e a atribución aplicable. Se a fonte non especifica condicións de reutilización, quedan sen documentar.',
          },
        ],
      },
      {
        heading: 'Nomes, mapas e límites',
        entries: [
          {
            description: 'A busca por nome usa CartoCiudad para núcleos de poboación e o Nomenclátor Geográfico Básico de España (NGBE Continua) do IGN para topónimos. A busca mostra os créditos de CartoCiudad e do NGBE Continua (CC BY 4.0).',
            links: [
              { reference: 'cartoCiudad', label: 'Licenza do servizo CartoCiudad' },
              { reference: 'ngbe', label: 'Servizo do NGBE Continua' },
            ],
          },
          {
            description: 'Os mapas empregan a cartografía do Instituto Geográfico Nacional (IGN), co crédito visible CC BY 4.0 scne.es. As rutas sincronizadas que usan MDT25 para calcular cotas e desnivel indican na ficha a atribución do modelo de elevación do IGN, CC BY 4.0.',
            links: [{ reference: 'ign', label: 'Política de datos do IGN' }],
          },
          {
            description: 'Sae Fora usa un extracto do límite autonómico oficial do CNIG/IGN para comprobar se un punto está en Galicia. A atribución é «Obra derivada de BDLJE CC-BY 4.0 ign.es».',
            links: [{ reference: 'galiciaBoundary', label: 'BDLJE no catálogo do Sistema Cartográfico Nacional' }],
          },
        ],
      },
      {
        heading: 'Código de Sae Fora',
        entries: [
          {
            description: 'O código publícase baixo AGPL-3.0. Cada conxunto de datos conserva as condicións da súa fonte.',
            links: [{ reference: 'code', label: 'Texto da licenza AGPL-3.0' }],
          },
        ],
      },
    ],
  },
  es: {
    title: 'Fuentes y licencias',
    description: 'Fuentes de datos, licencias y atribuciones de Sae Fora: MeteoGalicia, IGN, CartoCiudad, OpenStreetMap y datos abiertos de la Xunta de Galicia.',
    sections: [
      {
        heading: 'Predicción y observaciones',
        entries: [
          {
            description: 'MeteoGalicia (Xunta de Galicia) publica la predicción del modelo WRF de 1 km a través de MeteoSIX. Sae Fora la usa para valorar los tramos de senderismo. La ficha en Abert@s indica licencia CC BY-SA 4.0.',
            links: [{ reference: 'meteosix', label: 'Ficha de MeteoSIX en Abert@s' }],
          },
          {
            description: 'Los datos del archivo histórico vienen de la red de estaciones de MeteoGalicia, con licencia CC BY-SA 4.0 indicada por Abert@s en los conjuntos diarios y horarios. Junto a cada medida mostramos su fuente.',
            links: [
              { reference: 'dailyStations', label: 'Ficha de los datos diarios de las estaciones' },
              { reference: 'hourlyStations', label: 'Ficha del histórico horario de las estaciones' },
            ],
          },
        ],
      },
      {
        heading: 'Rutas',
        entries: [
          {
            description: 'El catálogo incorpora trazados comunitarios de OpenStreetMap bajo ODbL 1.0 (© OpenStreetMap contributors) y los trazados turísticos no oficiales de las etapas de los Caminos de Santiago publicados por Turismo de Galicia en nueve conjuntos de Abert@s bajo CC BY-SA 4.0. El crédito es «Fonte dos datos: Xunta de Galicia» y en la ficha mostramos la fecha de actualización cuando la fuente la facilita.',
            links: [
              { reference: 'openStreetMap', label: 'Atribución y licencia de OpenStreetMap' },
              { reference: 'caminoFrances', label: 'Ficha del Camino Francés en Abert@s' },
              { reference: 'caminoIngles', label: 'Ficha del Camino Inglés en Abert@s' },
              { reference: 'caminoPrimitivo', label: 'Ficha del Camino Primitivo en Abert@s' },
              { reference: 'caminoFisterraMuxia', label: 'Ficha del Camino Fisterra–Muxía en Abert@s' },
              { reference: 'caminoPortugues', label: 'Ficha del Camino Portugués en Abert@s' },
              { reference: 'caminoSuesteViaPrata', label: 'Ficha del Camino Sureste–Vía de la Plata en Abert@s' },
              { reference: 'caminoNorte', label: 'Ficha del Camino del Norte en Abert@s' },
              { reference: 'caminoInverno', label: 'Ficha del Camino de Invierno en Abert@s' },
              { reference: 'caminoPortuguesCosta', label: 'Ficha del Camino Portugués de la Costa en Abert@s' },
              { reference: 'xunta', label: 'Condiciones de reutilización de Abert@s' },
            ],
          },
          {
            description: 'Cada ruta sincronizada indica en su ficha el registro, el crédito y la licencia de origen, sin revisión manual individual del estado ni del acceso. En una ruta revisada manualmente constan la última revisión del acceso y la atribución aplicable. Si la fuente no especifica condiciones de reutilización, quedan sin documentar.',
          },
        ],
      },
      {
        heading: 'Nombres, mapas y límites',
        entries: [
          {
            description: 'La búsqueda por nombre usa CartoCiudad para núcleos de población y el Nomenclátor Geográfico Básico de España (NGBE Continua) del IGN para topónimos. La búsqueda muestra los créditos de CartoCiudad y del NGBE Continua (CC BY 4.0).',
            links: [
              { reference: 'cartoCiudad', label: 'Licencia del servicio CartoCiudad' },
              { reference: 'ngbe', label: 'Servicio del NGBE Continua' },
            ],
          },
          {
            description: 'Los mapas emplean la cartografía del Instituto Geográfico Nacional (IGN), con el crédito visible CC BY 4.0 scne.es. Las rutas sincronizadas que usan MDT25 para calcular cotas y desnivel indican en la ficha la atribución del modelo de elevación del IGN, CC BY 4.0.',
            links: [{ reference: 'ign', label: 'Política de datos del IGN' }],
          },
          {
            description: 'Sae Fora usa un extracto del límite autonómico oficial del CNIG/IGN para comprobar si un punto está en Galicia. La atribución es «Obra derivada de BDLJE CC-BY 4.0 ign.es».',
            links: [{ reference: 'galiciaBoundary', label: 'BDLJE en el catálogo del Sistema Cartográfico Nacional' }],
          },
        ],
      },
      {
        heading: 'Código de Sae Fora',
        entries: [
          {
            description: 'El código se publica bajo AGPL-3.0. Cada conjunto de datos conserva las condiciones de su fuente.',
            links: [{ reference: 'code', label: 'Texto de la licencia AGPL-3.0' }],
          },
        ],
      },
    ],
  },
})
