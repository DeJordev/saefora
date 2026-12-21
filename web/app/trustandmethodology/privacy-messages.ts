import { withGalicianFallback } from '../i18n/locales.ts'

/** Static privacy and terms entries, by language. */
export const privacyPaths = {
  gl: '/privacidade-e-condicions/',
  es: '/es/privacidad-y-condiciones/',
  en: '/en/privacy-and-terms/',
  fr: '/fr/confidentialite-et-conditions/',
  de: '/de/datenschutz-und-bedingungen/',
} as const

/** Editorial account of the consultation data flows and service limits. */
export const privacyMessages = withGalicianFallback({
  gl: {
    title: 'Privacidade e condicións',
    description: 'Como trata Sae Fora os datos das túas consultas e en que condicións se ofrece o servizo.',
    sections: [
      {
        heading: 'Buscar unha localización',
        paragraphs: [
          'A API de Sae Fora recibe o texto da busca e envíallo a CartoCiudad. Cando cómpre comprobar un candidato do Nomenclátor Xeográfico Básico de España (NGBE), o NGBE do IGN recibe o identificador dese candidato. Ao escolleres un resultado, a API consulta CartoCiudad ou o NGBE con ese identificador para obter a coordenada. Sae Fora non garda o texto buscado nin os identificadores.',
        ],
      },
      {
        heading: 'Confirmar unha coordenada',
        paragraphs: [
          'Ao confirmar o punto, a API recibe a coordenada exacta e a duración que escolliches. Se precisa pedir a predición a MeteoSIX, usa o centro da cela de 500 m na que cae ese punto. Non reenviamos as cabeceiras da túa petición aos provedores.',
          'A caché de Sae Fora pode gardar a cela, o seu centro, os puntos efectivos da fonte e a resposta de MeteoSIX asociados á predición dese modelo para reutilizar os datos se outra persoa consulta a mesma cela. A coordenada exacta pode aparecer na resposta da API, que se serve sen caché HTTP. Sae Fora non garda esa coordenada na base de datos nin engade a consulta puntual ao arquivo.',
        ],
      },
      {
        heading: 'Ver o mapa',
        paragraphs: [
          'Ao abrir unha páxina con mapa, e cada vez que o moves ou fas zoom, o navegador pídelle ao IGN os recursos e as teselas da zona visible. Esas peticións van directamente ao IGN, que recibe, coma calquera servidor web, o teu enderezo de rede e os datos técnicos da petición, pero non envían a páxina de procedencia nin as cookies de Sae Fora. Sae Fora non garda que zona miras.',
        ],
      },
      {
        heading: 'Buscar a estación máis próxima',
        paragraphs: [
          'Nas observacións históricas, «Estación máis próxima» pide a túa posición só ao premelo, e o navegador pode pedirche permiso. A posición úsase só no navegador para escoller a estación máis próxima con datos arquivados; Sae Fora non a garda nin a envía a ningún servidor. Despois, coma en calquera consulta do histórico, a API recibe o identificador da estación e a data.',
        ],
      },
      {
        heading: 'Compartir unha ligazón',
        paragraphs: [
          'Ao copiar a ligazón, compartes a coordenada confirmada, a duración e, se hai un día aberto, a súa data. Van no fragmento (o texto que segue ao signo #). Copiar a ligazón non envía eses datos a Sae Fora, e o navegador non o envía ao pedir a páxina nin na cabeceira de procedencia. Ollo: quen reciba a ligazón si pode ler o fragmento. Ao abrila con JavaScript, a páxina le o fragmento e consulta a API coa coordenada e a duración.',
        ],
      },
      {
        heading: 'Rexistros e provedores',
        paragraphs: [
          'Os rexistros da aplicación non inclúen o texto buscado, a coordenada exacta nin datos persoais. O almacenamento local só garda a preferencia visual de tema (claro ou escuro) se a cambias; ningunha consulta, coordenada nin busca queda gardada no navegador nin se envía telemetría. Comprobámolo en probas locais; os rexistros e a configuración do despregamento quedan fóra desa comprobación. Cada provedor recibe só os datos indicados arriba e Sae Fora non comprobou canto tempo os conserva.',
        ],
      },
      {
        heading: 'Condicións do servizo',
        paragraphs: [
          'Sae Fora ofrécese segundo os medios dispoñibles, sen garantía de dispoñibilidade. As valoracións interpretan a predición para o sendeirismo: unha xanela favorable non garante o tempo, a seguridade da saída nin que un acceso estea aberto.',
          'Cada ficha indica de onde sae a ruta. Unha ruta sincronizada vén dunha fonte externa e publícase tras as validacións do catálogo, sen revisión individual; unha ruta manual si pasa por revisión editorial. Mira na ficha os créditos e os límites de cada trazado.',
        ],
      },
    ],
  },
  es: {
    title: 'Privacidad y condiciones',
    description: 'Cómo trata Sae Fora los datos de tus consultas y en qué condiciones se ofrece el servicio.',
    sections: [
      {
        heading: 'Buscar una localización',
        paragraphs: [
          'La API de Sae Fora recibe el texto de la búsqueda y se lo envía a CartoCiudad. Cuando hace falta comprobar un candidato del Nomenclátor Geográfico Básico de España (NGBE), el NGBE del IGN recibe el identificador de ese candidato. Al elegir un resultado, la API consulta CartoCiudad o el NGBE con ese identificador para obtener la coordenada. Sae Fora no guarda el texto buscado ni los identificadores.',
        ],
      },
      {
        heading: 'Confirmar una coordenada',
        paragraphs: [
          'Al confirmar el punto, la API recibe la coordenada exacta y la duración que elegiste. Si necesita pedir la predicción a MeteoSIX, usa el centro de la celda de 500 m en la que cae ese punto. No reenviamos las cabeceras de tu petición a los proveedores.',
          'La caché de Sae Fora puede guardar la celda, su centro, los puntos efectivos de la fuente y la respuesta de MeteoSIX asociados a la predicción de ese modelo para reutilizar los datos si otra persona consulta la misma celda. La coordenada exacta puede aparecer en la respuesta de la API, que se sirve sin caché HTTP. Sae Fora no guarda esa coordenada en la base de datos ni añade la consulta puntual al archivo.',
        ],
      },
      {
        heading: 'Ver el mapa',
        paragraphs: [
          'Al abrir una página con mapa, y cada vez que lo mueves o haces zoom, el navegador pide al IGN los recursos y las teselas de la zona visible. Esas peticiones van directamente al IGN, que recibe, como cualquier servidor web, tu dirección de red y los datos técnicos de la petición, pero no envían la página de procedencia ni las cookies de Sae Fora. Sae Fora no guarda qué zona miras.',
        ],
      },
      {
        heading: 'Buscar la estación más cercana',
        paragraphs: [
          'En las observaciones históricas, «Estación más cercana» pide tu posición solo al pulsarlo, y el navegador puede pedirte permiso. La posición se usa solo en el navegador para elegir la estación más cercana con datos archivados; Sae Fora no la guarda ni la envía a ningún servidor. Después, como en cualquier consulta del histórico, la API recibe el identificador de la estación y la fecha.',
        ],
      },
      {
        heading: 'Compartir un enlace',
        paragraphs: [
          'Al copiar el enlace, compartes la coordenada confirmada, la duración y, si hay un día abierto, su fecha. Van en el fragmento (el texto que sigue al signo #). Copiar el enlace no envía esos datos a Sae Fora, y el navegador no lo envía al pedir la página ni en la cabecera de procedencia. Ojo: quien reciba el enlace sí puede leer el fragmento. Al abrirlo con JavaScript, la página lee el fragmento y consulta a la API con la coordenada y la duración.',
        ],
      },
      {
        heading: 'Registros y proveedores',
        paragraphs: [
          'Los registros de la aplicación no incluyen el texto buscado, la coordenada exacta ni datos personales. El almacenamiento local solo guarda la preferencia visual de tema (claro u oscuro) si la cambias; ninguna consulta, coordenada ni búsqueda queda guardada en el navegador ni se envía telemetría. Lo comprobamos en pruebas locales; los registros y la configuración del despliegue quedan fuera de esa comprobación. Cada proveedor recibe solo los datos indicados arriba y Sae Fora no ha comprobado cuánto tiempo los conserva.',
        ],
      },
      {
        heading: 'Condiciones del servicio',
        paragraphs: [
          'Sae Fora se ofrece según los medios disponibles, sin garantía de disponibilidad. Las valoraciones interpretan la predicción para el senderismo: una ventana favorable no garantiza el tiempo, la seguridad de la salida ni que un acceso esté abierto.',
          'Cada ficha indica de dónde sale la ruta. Una ruta sincronizada viene de una fuente externa y se publica tras las validaciones del catálogo, sin revisión individual; una ruta manual sí pasa por revisión editorial. Mira en la ficha los créditos y los límites de cada trazado.',
        ],
      },
    ],
  },
} as const)
