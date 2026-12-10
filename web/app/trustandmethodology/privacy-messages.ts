/** Static privacy and terms entries, by language. */
export const privacyPaths = {
  gl: '/privacidade-e-condicions/',
  es: '/es/privacidad-y-condiciones/',
} as const

/** Editorial account of the consultation data flows and service limits. */
export const privacyMessages = {
  gl: {
    title: 'Privacidade e condicións',
    description: 'Como trata Sae Fora os datos das túas consultas e en que condicións se ofrece o servizo.',
    sections: [
      {
        heading: 'Buscar unha localización',
        paragraphs: [
          'A API de Sae Fora recibe o texto da busca e envíao a CartoCiudad. Se hai que comprobar un candidato do Nomenclátor Xeográfico Básico de España (NGBE), o NGBE do IGN recibe o identificador dese candidato. Ao escoller un resultado, a API recibe o seu identificador e consulta CartoCiudad ou o NGBE para obter a coordenada. Sae Fora non garda o texto nin os identificadores da consulta.',
        ],
      },
      {
        heading: 'Confirmar unha coordenada',
        paragraphs: [
          'Ao confirmar o punto, a API recibe a coordenada exacta e a duración escollida. Se precisa pedir a predición a MeteoSIX, usa o centro da cela de 500 m na que cae o punto. As cabeceiras de quen fai a consulta non se reenvían aos provedores.',
          'A caché de Sae Fora pode gardar a cela, o seu centro, os puntos efectivos da fonte e a resposta de MeteoSIX asociados á execución do modelo. Así, outra consulta na mesma cela pode reutilizar os datos. A coordenada exacta pode aparecer na resposta da API, que se serve sen caché HTTP. Sae Fora non garda esa coordenada na base de datos nin incorpora a consulta puntual ao arquivo.',
        ],
      },
      {
        heading: 'Ver o mapa',
        paragraphs: [
          'Ao abrir unha páxina con mapa, e cada vez que o moves ou achegas, o navegador pide aos servidores de cartografía do IGN os recursos e as teselas da zona que ves. Esas peticións van directamente do navegador ao IGN, que recibe, como calquera servidor web, o teu enderezo de rede e os datos técnicos da petición. Indican a zona do mapa e non envían a páxina de procedencia nin as cookies de Sae Fora. Sae Fora non garda a zona que miras.',
        ],
      },
      {
        heading: 'Buscar a estación máis próxima',
        paragraphs: [
          'Nas observacións históricas, «Estación máis próxima» pide a túa posición ao navegador só ao premelo, e o navegador pode pedirche permiso. A posición úsase no navegador para escoller a estación con arquivo máis próxima; Sae Fora non a garda nin a envía a ningún servidor. Despois, como en calquera consulta do histórico, a API recibe o identificador da estación escollida e a data.',
        ],
      },
      {
        heading: 'Compartir unha ligazón',
        paragraphs: [
          'Ao copiar a ligazón, compartes a coordenada confirmada, a duración e, se hai un día á vista, a súa data. Van no fragmento, a parte da ligazón que segue ao signo #. Copiar a ligazón non envía eses datos a Sae Fora. Quen reciba a ligazón pode ler o fragmento. O navegador non o envía ao pedir a páxina nin na cabeceira de procedencia. Ao abrir a ligazón con JavaScript, a páxina le o fragmento e consulta a API coa coordenada e a duración.',
        ],
      },
      {
        heading: 'Rexistros e provedores',
        paragraphs: [
          'Os rexistros da aplicación non inclúen o texto buscado, a coordenada exacta nin os datos de quen consulta. O almacenamento local só garda a preferencia visual de tema (claro ou escuro) se a escolles; ningunha consulta, coordenada nin busca se garda no navegador nin se envía telemetría. Estas afirmacións están comprobadas en probas locais. Os rexistros e a configuración do despregamento quedan fóra desa comprobación. Cada provedor recibe os datos indicados arriba e Sae Fora non comprobou canto tempo pode conservalos.',
        ],
      },
      {
        heading: 'Condicións do servizo',
        paragraphs: [
          'Sae Fora ofrece o servizo segundo os medios dispoñibles, sen garantía de dispoñibilidade. As valoracións interpretan predicións meteorolóxicas para o sendeirismo. Unha xanela favorable non garante o tempo que vai facer, a seguridade da actividade nin que un acceso estea aberto.',
          'A ficha dunha ruta indica a súa procedencia. Unha ruta sincronizada procede dunha fonte externa e pode publicarse tras as validacións do catálogo sen revisión individual. Unha ruta publicada pola vía manual pasa por revisión editorial. Consulta na ficha os créditos e os límites de cada trazado.',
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
          'La API de Sae Fora recibe el texto de la búsqueda y lo envía a CartoCiudad. Si hay que comprobar un candidato del Nomenclátor Geográfico Básico de España (NGBE), el NGBE del IGN recibe el identificador de ese candidato. Al elegir un resultado, la API recibe su identificador y consulta CartoCiudad o el NGBE para obtener la coordenada. Sae Fora no guarda el texto ni los identificadores de la consulta.',
        ],
      },
      {
        heading: 'Confirmar una coordenada',
        paragraphs: [
          'Al confirmar el punto, la API recibe la coordenada exacta y la duración elegida. Si necesita pedir la predicción a MeteoSIX, usa el centro de la celda de 500 m en la que cae el punto. Las cabeceras de quien realiza la consulta no se reenvían a los proveedores.',
          'La caché de Sae Fora puede guardar la celda, su centro, los puntos efectivos de la fuente y la respuesta de MeteoSIX asociados a la ejecución del modelo. Así, otra consulta en la misma celda puede reutilizar los datos. La coordenada exacta puede aparecer en la respuesta de la API, que se sirve sin caché HTTP. Sae Fora no guarda esa coordenada en la base de datos ni incorpora la consulta puntual al archivo.',
        ],
      },
      {
        heading: 'Ver el mapa',
        paragraphs: [
          'Al abrir una página con mapa, y cada vez que lo mueves o acercas, el navegador pide a los servidores de cartografía del IGN los recursos y las teselas de la zona que ves. Esas peticiones van directamente del navegador al IGN, que recibe, como cualquier servidor web, tu dirección de red y los datos técnicos de la petición. Indican la zona del mapa y no envían la página de procedencia ni las cookies de Sae Fora. Sae Fora no guarda la zona que miras.',
        ],
      },
      {
        heading: 'Buscar la estación más cercana',
        paragraphs: [
          'En las observaciones históricas, «Estación más cercana» pide tu posición al navegador solo al pulsarlo, y el navegador puede pedirte permiso. La posición se usa en el navegador para elegir la estación con archivo más cercana; Sae Fora no la guarda ni la envía a ningún servidor. Después, como en cualquier consulta del histórico, la API recibe el identificador de la estación elegida y la fecha.',
        ],
      },
      {
        heading: 'Compartir un enlace',
        paragraphs: [
          'Al copiar el enlace, compartes la coordenada confirmada, la duración y, si hay un día a la vista, su fecha. Van en el fragmento, la parte del enlace que sigue al signo #. Copiar el enlace no envía esos datos a Sae Fora. Quien reciba el enlace puede leer el fragmento. El navegador no lo envía al pedir la página ni en la cabecera de procedencia. Al abrir el enlace con JavaScript, la página lee el fragmento y consulta la API con la coordenada y la duración.',
        ],
      },
      {
        heading: 'Registros y proveedores',
        paragraphs: [
          'Los registros de la aplicación no incluyen el texto buscado, la coordenada exacta ni los datos de quien realiza la consulta. El almacenamiento local solo guarda la preferencia visual de tema (claro u oscuro) si la eliges; ninguna consulta, coordenada ni búsqueda se guarda en el navegador ni se envía telemetría. Estas afirmaciones están comprobadas en pruebas locales. Los registros y la configuración del despliegue quedan fuera de esa comprobación. Cada proveedor recibe los datos indicados arriba y Sae Fora no ha comprobado cuánto tiempo puede conservarlos.',
        ],
      },
      {
        heading: 'Condiciones del servicio',
        paragraphs: [
          'Sae Fora ofrece el servicio según los medios disponibles, sin garantía de disponibilidad. Las valoraciones interpretan predicciones meteorológicas para el senderismo. Una ventana favorable no garantiza el tiempo que hará, la seguridad de la actividad ni que un acceso esté abierto.',
          'La ficha de una ruta indica su procedencia. Una ruta sincronizada procede de una fuente externa y puede publicarse tras las validaciones del catálogo sin revisión individual. Una ruta publicada por la vía manual pasa por revisión editorial. Consulta en la ficha los créditos y los límites de cada trazado.',
        ],
      },
    ],
  },
} as const
