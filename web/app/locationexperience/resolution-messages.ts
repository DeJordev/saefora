import { withGalicianFallback } from '../i18n/locales.ts'

/**
 * Canonical Galician and semantically equivalent Spanish strings of the
 * review of a resolved geographic name, with the same keys in both locales.
 * Each outcome has its own announced status; only temporary failures
 * mention trying again, and every failure keeps coordinates as an
 * alternative.
 */
export const resolutionMessages = withGalicianFallback({
  gl: {
    name: 'Nome',
    municipality: 'Concello',
    latitude: 'Latitude',
    longitude: 'Lonxitude',
    representative: 'Este é o punto que a fonte usa para representar o lugar. O tempo calcularase só para este punto, non para toda a área que poida abarcar o nome.',
    confirmation: 'Revisa as coordenadas. Cando estean ben, preme «Consultar o punto» para ver o tempo.',
    retry: 'Obter o punto de novo',
    status: {
      loading: 'Obtendo o punto do lugar escollido.',
      resolved: 'Preparouse o punto do lugar escollido. Aínda non se consultou o tempo.',
      invalid_request: 'Non foi posible usar o resultado escollido. Escolle outro resultado ou escribe as coordenadas.',
      result_unavailable: 'O resultado escollido xa non está dispoñible na fonte. Escolle outro resultado ou escribe as coordenadas.',
      busy: 'O servizo de nomes está ocupado neste momento. Téntao de novo nuns segundos ou escribe as coordenadas.',
      source_unavailable: 'Non foi posible consultar a fonte do lugar escollido. Téntao de novo ou escribe as coordenadas.',
      unexpected_response: 'Non foi posible interpretar o punto do lugar escollido. Téntao de novo ou escribe as coordenadas.',
      network: 'Non foi posible conectar co servizo de nomes. Téntao de novo ou escribe as coordenadas.',
      timeout: 'O punto do lugar escollido tardou demasiado en chegar. Téntao de novo ou escribe as coordenadas.',
    },
  },
  es: {
    name: 'Nombre',
    municipality: 'Municipio',
    latitude: 'Latitud',
    longitude: 'Longitud',
    representative: 'Este es el punto que la fuente usa para representar el lugar. El tiempo se calculará solo para este punto, no para toda el área que pueda abarcar el nombre.',
    confirmation: 'Revisa las coordenadas. Cuando estén bien, pulsa «Consultar el punto» para ver el tiempo.',
    retry: 'Obtener el punto de nuevo',
    status: {
      loading: 'Obteniendo el punto del lugar elegido.',
      resolved: 'Se ha preparado el punto del lugar elegido. Todavía no se ha consultado el tiempo.',
      invalid_request: 'No ha sido posible usar el resultado elegido. Elige otro resultado o escribe las coordenadas.',
      result_unavailable: 'El resultado elegido ya no está disponible en la fuente. Elige otro resultado o escribe las coordenadas.',
      busy: 'El servicio de nombres está ocupado en este momento. Inténtalo de nuevo en unos segundos o escribe las coordenadas.',
      source_unavailable: 'No ha sido posible consultar la fuente del lugar elegido. Inténtalo de nuevo o escribe las coordenadas.',
      unexpected_response: 'No ha sido posible interpretar el punto del lugar elegido. Inténtalo de nuevo o escribe las coordenadas.',
      network: 'No ha sido posible conectar con el servicio de nombres. Inténtalo de nuevo o escribe las coordenadas.',
      timeout: 'El punto del lugar elegido ha tardado demasiado en llegar. Inténtalo de nuevo o escribe las coordenadas.',
    },
  },
} as const satisfies Record<'gl' | 'es', unknown>)
