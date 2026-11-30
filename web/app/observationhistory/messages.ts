import type { Locale } from '../i18n/messages'

/** Public paths to the direct station selector. */
export const observationPaths: Record<Locale, string> = {
  gl: '/observacions/',
  es: '/es/observaciones/',
}

/** Labels for the daily archive in the two public languages. */
export const observationMessages = {
  gl: {
    title: 'Observacións históricas',
    station: 'Estación',
    date: 'Data do rexistro (UTC)',
    select: 'Escolle unha estación',
    submit: 'Consultar',
    loading: 'Cargando o arquivo…',
    unavailable: 'Non se puido consultar o arquivo.',
    noStations: 'Aínda non hai estacións no arquivo.',
    invalid: 'Revisa a estación e a data.',
    empty: 'Non hai rexistros para esta estación e data.',
    missing: 'Sen medida',
    coverage: 'Cobertura do arquivo',
    days: 'Días con medida',
    original: 'Orixinal válida',
    interpolated: 'Interpolada',
    source: 'Fonte: MeteoGalicia (Xunta de Galicia)',
    noScript: 'Activa JavaScript para consultar o arquivo.',
    fields: {
      'TA_MIN_1.5m': 'Temperatura mínima',
      'TA_MAX_1.5m': 'Temperatura máxima',
      'PP_SUM_1.5m': 'Precipitación acumulada',
      'VV_MAX_10m': 'Racha máxima',
    },
  },
  es: {
    title: 'Observaciones históricas',
    station: 'Estación',
    date: 'Fecha del registro (UTC)',
    select: 'Elige una estación',
    submit: 'Consultar',
    loading: 'Cargando el archivo…',
    unavailable: 'No se pudo consultar el archivo.',
    noStations: 'Aún no hay estaciones en el archivo.',
    invalid: 'Revisa la estación y la fecha.',
    empty: 'No hay registros para esta estación y fecha.',
    missing: 'Sin medida',
    coverage: 'Cobertura del archivo',
    days: 'Días con medida',
    original: 'Original válida',
    interpolated: 'Interpolada',
    source: 'Fuente: MeteoGalicia (Xunta de Galicia)',
    noScript: 'Activa JavaScript para consultar el archivo.',
    fields: {
      'TA_MIN_1.5m': 'Temperatura mínima',
      'TA_MAX_1.5m': 'Temperatura máxima',
      'PP_SUM_1.5m': 'Precipitación acumulada',
      'VV_MAX_10m': 'Racha máxima',
    },
  },
} as const
