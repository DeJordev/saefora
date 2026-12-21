import { withGalicianFallback } from '../i18n/locales.ts'

/**
 * Canonical Galician and semantically equivalent Spanish strings of the
 * optional location map, with the same keys in both locales. The notice is
 * the external-connection disclosure shown before any cartographic request;
 * the marker text states what the mark does and does not mean on a map that
 * only shows the confirmed point. Where points are prepared on the map, the
 * preparation text replaces it, the legend names each marker by its shape,
 * and `prepared` is the polite announcement of a prepared point. The IGN
 * credit keeps the licensor's formula verbatim.
 */
export const mapMessages = withGalicianFallback({
  gl: {
    title: 'Mapa do punto',
    hide: 'Ocultar o mapa',
    show: 'Mostrar o mapa',
    notice: 'O mapa descarga a cartografía do Instituto Geográfico Nacional (IGN) directamente desde os seus servidores. Ao abrir esta páxina, e cada vez que o moves ou achegas, eses servidores reciben o teu enderezo IP e a zona que miras. Podes consultar o tempo sen usar o mapa.',
    marker: 'A marca sinala o punto confirmado da consulta; non indica que estea dentro de Galicia, que haxa predición dispoñible nin que sexa un lugar seguro ou un acceso. Sen punto confirmado, o mapa mostra Galicia. Para cambiar o punto, usa a busca polo nome ou as coordenadas.',
    preparation: 'Preme ou toca o mapa para preparar un punto: a súa latitude e lonxitude pasan aos campos de coordenadas, onde podes revisalas ou editalas. A consulta non cambia ata que confirmes o punto. Tamén podes buscar polo nome ou escribir as coordenadas. As marcas non indican que o punto estea dentro de Galicia, que haxa predición dispoñible nin que sexa un lugar seguro ou un acceso. Sen punto confirmado, o mapa mostra Galicia.',
    legend: {
      confirmed: 'Círculo cheo: punto confirmado da consulta.',
      draft: 'Cadrado baleiro con bordo descontinuo: punto preparado, pendente de confirmar.',
    },
    prepared: 'Punto preparado nos campos de coordenadas. Confírmao para consultar o tempo.',
    retry: 'Reintentar mapa',
    loading: 'Cargando o mapa.',
    ready: 'Mapa cargado.',
    failed: 'Non foi posible mostrar o mapa. A consulta segue dispoñible nesta páxina.',
    creditLabel: 'Cartografía:',
    credit: '© Instituto Geográfico Nacional',
    licence: 'CC BY 4.0',
    licensor: 'scne.es',
    dataPolicy: 'Política de datos do IGN',
    /** MapLibre interface strings, keyed as MapLibre's locale. */
    controls: {
      'Map.Title': 'Mapa do punto confirmado',
      'NavigationControl.ZoomIn': 'Achegar',
      'NavigationControl.ZoomOut': 'Afastar',
      'AttributionControl.ToggleAttribution': 'Mostrar ou ocultar a atribución',
      'CooperativeGesturesHandler.WindowsHelpText': 'Usa os botóns de achegar e afastar para cambiar o zoom do mapa',
      'CooperativeGesturesHandler.MacHelpText': 'Usa os botóns de achegar e afastar para cambiar o zoom do mapa',
      'CooperativeGesturesHandler.MobileHelpText': 'Usa dous dedos para mover o mapa',
    },
  },
  es: {
    title: 'Mapa del punto',
    hide: 'Ocultar el mapa',
    show: 'Mostrar el mapa',
    notice: 'El mapa descarga la cartografía del Instituto Geográfico Nacional (IGN) directamente desde sus servidores. Al abrir esta página, y cada vez que lo mueves o acercas, esos servidores reciben tu dirección IP y la zona que miras. Puedes consultar el tiempo sin usar el mapa.',
    marker: 'La marca señala el punto confirmado de la consulta; no indica que esté dentro de Galicia, que haya predicción disponible ni que sea un lugar seguro o un acceso. Sin punto confirmado, el mapa muestra Galicia. Para cambiar el punto, usa la búsqueda por el nombre o las coordenadas.',
    preparation: 'Pulsa o toca el mapa para preparar un punto: su latitud y longitud pasan a los campos de coordenadas, donde puedes revisarlas o editarlas. La consulta no cambia hasta que confirmes el punto. También puedes buscar por el nombre o escribir las coordenadas. Las marcas no indican que el punto esté dentro de Galicia, que haya predicción disponible ni que sea un lugar seguro o un acceso. Sin punto confirmado, el mapa muestra Galicia.',
    legend: {
      confirmed: 'Círculo relleno: punto confirmado de la consulta.',
      draft: 'Cuadrado vacío con borde discontinuo: punto preparado, pendiente de confirmar.',
    },
    prepared: 'Punto preparado en los campos de coordenadas. Confírmalo para consultar el tiempo.',
    retry: 'Reintentar mapa',
    loading: 'Cargando el mapa.',
    ready: 'Mapa cargado.',
    failed: 'No ha sido posible mostrar el mapa. La consulta sigue disponible en esta página.',
    creditLabel: 'Cartografía:',
    credit: '© Instituto Geográfico Nacional',
    licence: 'CC BY 4.0',
    licensor: 'scne.es',
    dataPolicy: 'Política de datos del IGN',
    /** MapLibre interface strings, keyed as MapLibre's locale. */
    controls: {
      'Map.Title': 'Mapa del punto confirmado',
      'NavigationControl.ZoomIn': 'Acercar',
      'NavigationControl.ZoomOut': 'Alejar',
      'AttributionControl.ToggleAttribution': 'Mostrar u ocultar la atribución',
      'CooperativeGesturesHandler.WindowsHelpText': 'Usa los botones de acercar y alejar para cambiar el zoom del mapa',
      'CooperativeGesturesHandler.MacHelpText': 'Usa los botones de acercar y alejar para cambiar el zoom del mapa',
      'CooperativeGesturesHandler.MobileHelpText': 'Usa dos dedos para mover el mapa',
    },
  },
} as const satisfies Record<'gl' | 'es', unknown>)

/** IGN licensor and data-policy pages linked from the HTML credit. */
export const IGN_LINKS = {
  licensor: 'https://www.scne.es/',
  dataPolicy: 'https://www.ign.es/web/ign/portal/politica-datos',
} as const
