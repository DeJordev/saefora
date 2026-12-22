import type { Locale } from '../i18n/locales.ts'

/** Public entries for the multilingual source and licence inventory. */
export const sourcePaths = {
  gl: '/fontes-e-licenzas/',
  es: '/es/fuentes-y-licencias/',
  en: '/en/sources-and-licenses/',
  fr: '/fr/sources-et-licences/',
  de: '/de/quellen-und-lizenzen/',
} as const

/** Publisher references shared across all locales. */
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
export const sourceMessages: Record<Locale, SourceCopy> = {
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
            description: 'Sae Fora usa un extracto do límite autonómico oficial do CNIG/IGN para comprobar se un punto está en Galicia, e os límites municipais da mesma edición para indicar os concellos e a provincia de cada ruta. A atribución é «Obra derivada de BDLJE CC-BY 4.0 ign.es».',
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
            description: 'Sae Fora usa un extracto del límite autonómico oficial del CNIG/IGN para comprobar si un punto está en Galicia, y los límites municipales de la misma edición para indicar los municipios y la provincia de cada ruta. La atribución es «Obra derivada de BDLJE CC-BY 4.0 ign.es».',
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
  en: {
    title: 'Sources and licences',
    description: 'Sae Fora’s data sources, licences and attributions: MeteoGalicia, IGN, CartoCiudad, OpenStreetMap and open data from the Xunta de Galicia.',
    sections: [
      {
        heading: 'Forecast and observations',
        entries: [
          {
            description: 'MeteoGalicia (Xunta de Galicia) publishes the forecast of its 1 km WRF model through MeteoSIX. Sae Fora uses it to assess hiking time slots. The Abert@s record states a CC BY-SA 4.0 licence.',
            links: [
              { reference: 'meteosix', label: 'MeteoSIX record on Abert@s' },
            ],
          },
          {
            description: 'The data in the historical archive comes from MeteoGalicia’s station network, with the CC BY-SA 4.0 licence that Abert@s states for the daily and hourly datasets. We show the source next to each measurement.',
            links: [
              { reference: 'dailyStations', label: 'Daily station data record' },
              { reference: 'hourlyStations', label: 'Hourly station history record' },
            ],
          },
        ],
      },
      {
        heading: 'Routes',
        entries: [
          {
            description: 'The catalogue includes community tracks from OpenStreetMap under ODbL 1.0 (© OpenStreetMap contributors) and the unofficial tourist tracks of the Camino de Santiago stages published by Turismo de Galicia in nine Abert@s datasets under CC BY-SA 4.0. The credit is “Fonte dos datos: Xunta de Galicia”, and the route page shows the update date when the source provides it.',
            links: [
              { reference: 'openStreetMap', label: 'OpenStreetMap attribution and licence' },
              { reference: 'caminoFrances', label: 'Camiño Francés record on Abert@s' },
              { reference: 'caminoIngles', label: 'Camiño Inglés record on Abert@s' },
              { reference: 'caminoPrimitivo', label: 'Camiño Primitivo record on Abert@s' },
              { reference: 'caminoFisterraMuxia', label: 'Camiño Fisterra–Muxía record on Abert@s' },
              { reference: 'caminoPortugues', label: 'Camiño Portugués record on Abert@s' },
              { reference: 'caminoSuesteViaPrata', label: 'Camiño Sueste–Vía da Prata record on Abert@s' },
              { reference: 'caminoNorte', label: 'Camiño do Norte record on Abert@s' },
              { reference: 'caminoInverno', label: 'Camiño de Inverno record on Abert@s' },
              { reference: 'caminoPortuguesCosta', label: 'Camiño Portugués da Costa record on Abert@s' },
              { reference: 'xunta', label: 'Abert@s reuse terms' },
            ],
          },
          {
            description: 'Each synced route states on its page the record, credit and licence of origin, with no individual manual review of its condition or access. A manually reviewed route records the last access review and the applicable attribution. If the source does not specify reuse terms, they remain undocumented.',
          },
        ],
      },
      {
        heading: 'Names, maps and boundaries',
        entries: [
          {
            description: 'Name search uses CartoCiudad for population centres and the IGN’s Spanish Basic Geographic Gazetteer (NGBE Continua) for place names. The search shows the credits of CartoCiudad and NGBE Continua (CC BY 4.0).',
            links: [
              { reference: 'cartoCiudad', label: 'CartoCiudad service licence' },
              { reference: 'ngbe', label: 'NGBE Continua service' },
            ],
          },
          {
            description: 'The maps use cartography from the Instituto Geográfico Nacional (IGN), with the visible credit CC BY 4.0 scne.es. Synced routes that use MDT25 to calculate elevations and ascent state on their page the attribution of the IGN elevation model, CC BY 4.0.',
            links: [
              { reference: 'ign', label: 'IGN data policy' },
            ],
          },
          {
            description: 'Sae Fora uses an extract of the official CNIG/IGN boundary of the autonomous community to check whether a point is in Galicia, and the municipal boundaries of the same edition to name the municipalities and province of each route. The attribution is “Obra derivada de BDLJE CC-BY 4.0 ign.es”.',
            links: [
              { reference: 'galiciaBoundary', label: 'BDLJE in the National Cartographic System catalogue' },
            ],
          },
        ],
      },
      {
        heading: 'Sae Fora’s code',
        entries: [
          {
            description: 'The code is published under AGPL-3.0. Each dataset keeps the terms of its source.',
            links: [
              { reference: 'code', label: 'Text of the AGPL-3.0 licence' },
            ],
          },
        ],
      },
    ],
  },
  fr: {
    title: 'Sources et licences',
    description: 'Sources de données, licences et attributions de Sae Fora : MeteoGalicia, IGN, CartoCiudad, OpenStreetMap et données ouvertes de la Xunta de Galicia.',
    sections: [
      {
        heading: 'Prévision et observations',
        entries: [
          {
            description: 'MeteoGalicia (Xunta de Galicia) publie la prévision de son modèle WRF à 1 km au moyen de MeteoSIX. Sae Fora l’utilise pour évaluer les créneaux de randonnée. La fiche sur Abert@s indique la licence CC BY-SA 4.0.',
            links: [
              { reference: 'meteosix', label: 'Fiche MeteoSIX sur Abert@s' },
            ],
          },
          {
            description: 'Les données de l’archive historique proviennent du réseau de stations de MeteoGalicia, sous la licence CC BY-SA 4.0 indiquée par Abert@s pour les jeux de données quotidiens et horaires. La source figure à côté de chaque mesure.',
            links: [
              { reference: 'dailyStations', label: 'Fiche des données quotidiennes des stations' },
              { reference: 'hourlyStations', label: 'Fiche de l’historique horaire des stations' },
            ],
          },
        ],
      },
      {
        heading: 'Itinéraires',
        entries: [
          {
            description: 'Le catalogue intègre des tracés communautaires d’OpenStreetMap sous ODbL 1.0 (© OpenStreetMap contributors) et les tracés touristiques non officiels des étapes des chemins de Saint-Jacques publiés par Turismo de Galicia dans neuf jeux de données d’Abert@s sous CC BY-SA 4.0. Le crédit est « Fonte dos datos: Xunta de Galicia » et la fiche indique la date de mise à jour quand la source la fournit.',
            links: [
              { reference: 'openStreetMap', label: 'Attribution et licence d’OpenStreetMap' },
              { reference: 'caminoFrances', label: 'Fiche du Camiño Francés sur Abert@s' },
              { reference: 'caminoIngles', label: 'Fiche du Camiño Inglés sur Abert@s' },
              { reference: 'caminoPrimitivo', label: 'Fiche du Camiño Primitivo sur Abert@s' },
              { reference: 'caminoFisterraMuxia', label: 'Fiche du Camiño Fisterra–Muxía sur Abert@s' },
              { reference: 'caminoPortugues', label: 'Fiche du Camiño Portugués sur Abert@s' },
              { reference: 'caminoSuesteViaPrata', label: 'Fiche du Camiño Sueste–Vía da Prata sur Abert@s' },
              { reference: 'caminoNorte', label: 'Fiche du Camiño do Norte sur Abert@s' },
              { reference: 'caminoInverno', label: 'Fiche du Camiño de Inverno sur Abert@s' },
              { reference: 'caminoPortuguesCosta', label: 'Fiche du Camiño Portugués da Costa sur Abert@s' },
              { reference: 'xunta', label: 'Conditions de réutilisation d’Abert@s' },
            ],
          },
          {
            description: 'Chaque itinéraire synchronisé indique sur sa fiche l’enregistrement, le crédit et la licence d’origine, sans vérification manuelle individuelle de son état ni de son accès. Pour un itinéraire vérifié manuellement figurent la dernière vérification de l’accès et l’attribution applicable. Si la source ne précise pas de conditions de réutilisation, elles restent non documentées.',
          },
        ],
      },
      {
        heading: 'Noms, cartes et limites',
        entries: [
          {
            description: 'La recherche par nom utilise CartoCiudad pour les localités et le Nomenclátor Geográfico Básico de España (NGBE Continua) de l’IGN pour les toponymes. La recherche affiche les crédits de CartoCiudad et du NGBE Continua (CC BY 4.0).',
            links: [
              { reference: 'cartoCiudad', label: 'Licence du service CartoCiudad' },
              { reference: 'ngbe', label: 'Service NGBE Continua' },
            ],
          },
          {
            description: 'Les cartes utilisent la cartographie de l’Instituto Geográfico Nacional (IGN), avec le crédit visible CC BY 4.0 scne.es. Les itinéraires synchronisés qui utilisent le MDT25 pour calculer les altitudes et le dénivelé indiquent sur la fiche l’attribution du modèle d’élévation de l’IGN, CC BY 4.0.',
            links: [
              { reference: 'ign', label: 'Politique de données de l’IGN' },
            ],
          },
          {
            description: 'Sae Fora utilise un extrait de la limite officielle de la communauté autonome établie par le CNIG/IGN pour vérifier qu’un point se trouve en Galice, et les limites communales de la même édition pour indiquer les communes et la province de chaque itinéraire. L’attribution est « Obra derivada de BDLJE CC-BY 4.0 ign.es ».',
            links: [
              { reference: 'galiciaBoundary', label: 'BDLJE dans le catalogue du Système cartographique national' },
            ],
          },
        ],
      },
      {
        heading: 'Code de Sae Fora',
        entries: [
          {
            description: 'Le code est publié sous AGPL-3.0. Chaque jeu de données conserve les conditions de sa source.',
            links: [
              { reference: 'code', label: 'Texte de la licence AGPL-3.0' },
            ],
          },
        ],
      },
    ],
  },
  de: {
    title: 'Quellen und Lizenzen',
    description: 'Datenquellen, Lizenzen und Namensnennungen von Sae Fora: MeteoGalicia, IGN, CartoCiudad, OpenStreetMap und offene Daten der Xunta de Galicia.',
    sections: [
      {
        heading: 'Vorhersage und Beobachtungen',
        entries: [
          {
            description: 'MeteoGalicia (Xunta de Galicia) veröffentlicht die Vorhersage ihres WRF-Modells mit 1 km Auflösung über MeteoSIX. Sae Fora bewertet damit die Zeitfenster zum Wandern. Der Eintrag bei Abert@s nennt die Lizenz CC BY-SA 4.0.',
            links: [
              { reference: 'meteosix', label: 'MeteoSIX-Eintrag bei Abert@s' },
            ],
          },
          {
            description: 'Die Daten des historischen Archivs stammen aus dem Stationsnetz von MeteoGalicia, unter der Lizenz CC BY-SA 4.0, die Abert@s für die Tages- und Stundendatensätze angibt. Neben jeder Messung zeigen wir ihre Quelle.',
            links: [
              { reference: 'dailyStations', label: 'Eintrag zu den Tagesdaten der Stationen' },
              { reference: 'hourlyStations', label: 'Eintrag zur Stundenhistorie der Stationen' },
            ],
          },
        ],
      },
      {
        heading: 'Routen',
        entries: [
          {
            description: 'Der Katalog enthält Verläufe aus der OpenStreetMap-Community unter ODbL 1.0 (© OpenStreetMap contributors) und die inoffiziellen touristischen Verläufe der Etappen der Jakobswege, die Turismo de Galicia in neun Datensätzen bei Abert@s unter CC BY-SA 4.0 veröffentlicht. Die Quellenangabe lautet „Fonte dos datos: Xunta de Galicia“, und die Routenseite zeigt das Aktualisierungsdatum, wenn die Quelle es liefert.',
            links: [
              { reference: 'openStreetMap', label: 'Namensnennung und Lizenz von OpenStreetMap' },
              { reference: 'caminoFrances', label: 'Eintrag zum Camiño Francés bei Abert@s' },
              { reference: 'caminoIngles', label: 'Eintrag zum Camiño Inglés bei Abert@s' },
              { reference: 'caminoPrimitivo', label: 'Eintrag zum Camiño Primitivo bei Abert@s' },
              { reference: 'caminoFisterraMuxia', label: 'Eintrag zum Camiño Fisterra–Muxía bei Abert@s' },
              { reference: 'caminoPortugues', label: 'Eintrag zum Camiño Portugués bei Abert@s' },
              { reference: 'caminoSuesteViaPrata', label: 'Eintrag zum Camiño Sueste–Vía da Prata bei Abert@s' },
              { reference: 'caminoNorte', label: 'Eintrag zum Camiño do Norte bei Abert@s' },
              { reference: 'caminoInverno', label: 'Eintrag zum Camiño de Inverno bei Abert@s' },
              { reference: 'caminoPortuguesCosta', label: 'Eintrag zum Camiño Portugués da Costa bei Abert@s' },
              { reference: 'xunta', label: 'Nutzungsbedingungen von Abert@s' },
            ],
          },
          {
            description: 'Jede synchronisierte Route nennt auf ihrer Seite den Datensatz, die Quellenangabe und die Ursprungslizenz; Zustand und Zugang werden nicht einzeln manuell geprüft. Bei einer manuell geprüften Route sind die letzte Zugangsprüfung und die geltende Namensnennung vermerkt. Nennt die Quelle keine Nutzungsbedingungen, bleiben diese undokumentiert.',
          },
        ],
      },
      {
        heading: 'Namen, Karten und Grenzen',
        entries: [
          {
            description: 'Die Namenssuche nutzt CartoCiudad für Siedlungen und den Nomenclátor Geográfico Básico de España (NGBE Continua) des IGN für geografische Namen. Die Suche zeigt die Quellenangaben von CartoCiudad und NGBE Continua (CC BY 4.0).',
            links: [
              { reference: 'cartoCiudad', label: 'Lizenz des Dienstes CartoCiudad' },
              { reference: 'ngbe', label: 'Dienst NGBE Continua' },
            ],
          },
          {
            description: 'Die Karten verwenden Kartenmaterial des Instituto Geográfico Nacional (IGN) mit der sichtbaren Quellenangabe CC BY 4.0 scne.es. Synchronisierte Routen, die Höhen und Höhenmeter mit dem MDT25 berechnen, nennen auf ihrer Seite das Höhenmodell des IGN, CC BY 4.0.',
            links: [
              { reference: 'ign', label: 'Datenrichtlinie des IGN' },
            ],
          },
          {
            description: 'Sae Fora nutzt einen Auszug der amtlichen Grenze der autonomen Gemeinschaft von CNIG/IGN, um zu prüfen, ob ein Punkt in Galicien liegt, und die Gemeindegrenzen derselben Ausgabe, um Gemeinden und Provinz jeder Route anzugeben. Die Namensnennung lautet „Obra derivada de BDLJE CC-BY 4.0 ign.es“.',
            links: [
              { reference: 'galiciaBoundary', label: 'BDLJE im Katalog des Nationalen Kartografiesystems' },
            ],
          },
        ],
      },
      {
        heading: 'Der Code von Sae Fora',
        entries: [
          {
            description: 'Der Code wird unter AGPL-3.0 veröffentlicht. Jeder Datensatz behält die Bedingungen seiner Quelle.',
            links: [
              { reference: 'code', label: 'Text der Lizenz AGPL-3.0' },
            ],
          },
        ],
      },
    ],
  },
}
