import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'

import CandidateConditions from '../app/hikingevaluation/CandidateConditions.vue'
import type { AbsenceCause, CandidateWindow, ConditionIndicator } from '../generated/types.gen'

type Locale = 'gl' | 'es'

const WINDOW_LABEL = 'domingo, 4/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00)'

function indicator(name: ConditionIndicator['indicator'], overrides: Partial<ConditionIndicator> = {}): ConditionIndicator {
  return { indicator: name, category: 'favorable', worstKnown: 'favorable', absences: [], ...overrides }
}

function candidate(overrides: Partial<CandidateWindow> = {}): CandidateWindow {
  return {
    start: '2026-10-04T08:00:00Z',
    end: '2026-10-04T12:00:00Z',
    category: 'favorable',
    indicators: [indicator('precipitation'), indicator('wind'), indicator('temperature'), indicator('daylight')],
    snowAbsences: [],
    snowReadings: [],
    warnings: [],
    ...overrides,
  }
}

const WIND = {
  indicator: 'wind', category: 'mixed', pointOrder: 5, instant: '2026-10-04T11:00:00Z', value: 38.5, windDirectionDegrees: 270,
} as const

let wrapper: VueWrapper | undefined

function mountConditions(window: CandidateWindow, locale: Locale = 'gl') {
  wrapper = mount(CandidateConditions, { props: { locale, candidate: window, windowLabel: WINDOW_LABEL }, attachTo: document.body })
  return wrapper
}

function indicatorText(conditions: VueWrapper, name: string) {
  return conditions.get(`[data-indicator="${name}"]`).text()
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.unstubAllGlobals()
})

describe('CandidateConditions', () => {
  it.each(['gl', 'es'] as const)('preserves supplied numeric precision and units in %s', (locale) => {
    const conditions = mountConditions(candidate({
      indicators: [
        indicator('precipitation', { worstObservation: {
          indicator: 'precipitation', category: 'favorable', pointOrder: 1, instant: '2026-10-04T09:00:00Z', value: 1e-21,
        } }),
        indicator('wind', { worstObservation: { ...WIND, value: 1.2345678901234566e-7, windDirectionDegrees: 0 } }),
        indicator('temperature', { worstObservation: {
          indicator: 'temperature', category: 'favorable', pointOrder: 1, instant: '2026-10-04T09:00:00Z', value: -1e-21,
        } }),
        indicator('daylight'),
      ],
      snowReadings: [{ pointOrder: 1, instant: '2026-10-04T09:00:00Z', levelMeters: 1450.5 }],
    }), locale)

    expect(indicatorText(conditions, 'precipitation')).toContain('0,000000000000000000001 mm/h')
    expect(indicatorText(conditions, 'wind')).toContain('0,00000012345678901234566 km/h')
    expect(indicatorText(conditions, 'wind')).toContain('0°')
    expect(indicatorText(conditions, 'temperature')).toContain('-0,000000000000000000001 °C')
    expect(conditions.get('[data-snow]').text()).toContain('1450,5 m')
    expect(indicatorText(conditions, 'precipitation')).toContain('PrecipitaciónFavorable')
  })

  it.each([
    ['gl', 'Condicións do tramo', 'Favorable'],
    ['es', 'Condiciones del tramo', 'Favorable'],
  ] as const)('is an always visible %s panel named after its full window label, with compact header range and no disclosure', (locale, name, category) => {
    const conditions = mountConditions(candidate(), locale)
    const panel = conditions.get('[data-candidate-panel]')

    expect(panel.element.tagName).toBe('SECTION')
    expect(panel.attributes('aria-label')).toBe(`${name} ${WINDOW_LABEL}`)
    expect(panel.get('[data-panel-summary]').text()).toBe(`10:00–14:00 ${category}`)
    expect(conditions.find('details').exists()).toBe(false)
  })

  it('marks every indicator with a decorative icon beside its text', () => {
    const conditions = mountConditions(candidate())

    for (const item of conditions.findAll('[data-indicator]')) {
      expect(item.get('p svg').attributes('aria-hidden')).toBe('true')
    }
  })

  it.each([
    ['gl', ['PrecipitaciónFavorable', 'VentoMixta', 'TemperaturaDesfavorable', 'Luz diúrnaValoración incompleta']],
    ['es', ['PrecipitaciónFavorable', 'VientoMixta', 'TemperaturaDesfavorable', 'Luz diurnaValoración incompleta']],
  ] as const)('lists the four %s indicators in contract order with short textual categories', (locale, expected) => {
    const conditions = mountConditions(candidate({
      indicators: [
        indicator('precipitation'),
        indicator('wind', { category: 'mixed', worstKnown: 'mixed' }),
        indicator('temperature', { category: 'unfavorable', worstKnown: 'unfavorable' }),
        indicator('daylight', { category: 'incomplete', worstKnown: undefined }),
      ],
    }), locale)

    const items = conditions.findAll('[data-indicator]')

    expect(items.map((item) => item.attributes('data-indicator'))).toEqual(['precipitation', 'wind', 'temperature', 'daylight'])
    items.forEach((item, index) => expect(item.find('p').text()).toBe(expected[index]))
  })

  it('presents concise headline values, brief local instants and points without repeating date or UTC offset on normal days', () => {
    const conditions = mountConditions(candidate({
      indicators: [
        indicator('precipitation', {
          worstObservation: { indicator: 'precipitation', category: 'favorable', pointOrder: 1, instant: '2026-10-04T09:00:00Z', value: 0 },
        }),
        indicator('wind', { category: 'mixed', worstKnown: 'mixed', worstObservation: WIND }),
        indicator('temperature', {
          worstObservation: { indicator: 'temperature', category: 'favorable', pointOrder: 2, instant: '2026-10-04T22:00:00Z', value: -2.5 },
        }),
        indicator('daylight', {
          worstObservation: {
            indicator: 'daylight', category: 'favorable', pointOrder: 1, instant: '2026-10-04T18:00:00Z',
            sunrise: '2026-10-04T06:30:00Z', sunset: '2026-10-04T18:10:00Z',
          },
        }),
      ],
    }))

    expect(indicatorText(conditions, 'precipitation')).toContain('0 mm/h')
    expect(indicatorText(conditions, 'precipitation')).toContain('ás 11:00 · punto 1')
    expect(indicatorText(conditions, 'precipitation')).not.toContain('UTC+')
    expect(indicatorText(conditions, 'precipitation')).not.toContain('Cos datos dispoñibles')
    expect(indicatorText(conditions, 'wind')).toContain('38,5 km/h')
    expect(indicatorText(conditions, 'wind')).toContain('dirección 270°')
    expect(indicatorText(conditions, 'wind')).toContain('ás 13:00 · punto 5')
    expect(indicatorText(conditions, 'temperature')).toContain('-2,5 °C')
    expect(indicatorText(conditions, 'temperature')).toContain('luns, 5/10/2026, 00:00 · punto 2')
    expect(indicatorText(conditions, 'temperature')).not.toContain('ás luns')
    expect(indicatorText(conditions, 'daylight')).toContain('08:30')
    expect(indicatorText(conditions, 'daylight')).toContain('20:10')
    expect(indicatorText(conditions, 'daylight')).toContain('valorado ás 20:00 · punto 1')
    expect(indicatorText(conditions, 'daylight')).not.toMatch(/luns|2026/)
    expect(conditions.get('[data-indicator="daylight"] time[datetime="2026-10-04T06:30:00Z"]').exists()).toBe(true)
    expect(conditions.get('[data-indicator="daylight"] time[datetime="2026-10-04T18:10:00Z"]').exists()).toBe(true)
    expect(conditions.get('[data-indicator="daylight"] time[datetime="2026-10-04T18:00:00Z"]').exists()).toBe(true)
  })

  it.each([
    ['gl', 'Sen luz diúrna ás 04:00 (punto 1): o tramo pasa ao día seguinte sen datos solares'],
    ['es', 'Sin luz diurna a las 04:00 (punto 1): el tramo pasa al día siguiente sin datos solares'],
  ] as const)('explains daylight reaching the next UTC date without solar times in %s', (locale, expected) => {
    const nextDate = { indicator: 'daylight', category: 'unfavorable', pointOrder: 1, instant: '2026-10-05T02:00:00Z' } as const
    const conditions = mountConditions(candidate({
      start: '2026-10-04T22:00:00Z',
      end: '2026-10-05T02:00:00Z',
      category: 'unfavorable',
      limitingCondition: nextDate,
      indicators: [indicator('precipitation'), indicator('wind'), indicator('temperature'), indicator('daylight', {
        category: 'unfavorable', worstKnown: 'unfavorable', worstObservation: nextDate,
        absences: [{ indicator: 'daylight', pointOrder: 1, solarDate: '2026-10-04', cause: 'missing' }],
      })],
    }), locale)

    expect(indicatorText(conditions, 'daylight')).toContain(expected.split(': ')[1]!)
    expect(conditions.get('[data-principal]').text()).toBe(expected)
    expect(conditions.text()).not.toMatch(/saída|salida|undefined|Invalid/)
  })

  it.each([
    ['gl', 'o luns, 5/10/2026, 01:00', 'valorado ás 01:00 (05/10) · punto 1'],
    ['es', 'el lunes, 5/10/2026, 01:00', 'valorado a las 01:00 (05/10) · punto 1'],
  ] as const)('formats next-day limiting and daylight instants with a single short date in %s', (locale, principalTime, daylightTime) => {
    const nextDayRain = {
      indicator: 'precipitation', category: 'unfavorable', pointOrder: 2, instant: '2026-10-04T23:00:00Z', value: 4.5,
    } as const
    const nextDayLight = {
      indicator: 'daylight', category: 'unfavorable', pointOrder: 1, instant: '2026-10-04T23:00:00Z',
      sunrise: '2026-10-04T06:30:00Z', sunset: '2026-10-04T18:10:00Z',
    } as const
    const conditions = mountConditions(candidate({
      start: '2026-10-04T20:00:00Z',
      end: '2026-10-05T00:00:00Z',
      category: 'unfavorable',
      limitingCondition: nextDayRain,
      indicators: [
        indicator('precipitation', { category: 'unfavorable', worstKnown: 'unfavorable', worstObservation: nextDayRain }),
        indicator('wind'),
        indicator('temperature'),
        indicator('daylight', { category: 'unfavorable', worstKnown: 'unfavorable', worstObservation: nextDayLight }),
      ],
    }), locale)

    expect(conditions.get('[data-principal]').text()).toContain(principalTime)
    expect(conditions.get('[data-principal]').text()).not.toMatch(/ás luns|a las lunes/)
    const daylight = indicatorText(conditions, 'daylight')
    expect(daylight).toContain('08:30')
    expect(daylight).toContain('20:10')
    expect(daylight).toContain(daylightTime)
    expect(daylight).not.toMatch(/luns|lunes|2026/)
  })

  it('shows the short solar date once when sunrise and sunset fall on the next local day', () => {
    const conditions = mountConditions(candidate({
      start: '2026-12-20T19:00:00Z',
      end: '2026-12-20T23:00:00Z',
      indicators: [
        indicator('precipitation'),
        indicator('wind'),
        indicator('temperature'),
        indicator('daylight', {
          category: 'unfavorable',
          worstKnown: 'unfavorable',
          worstObservation: {
            indicator: 'daylight', category: 'unfavorable', pointOrder: 1, instant: '2026-12-20T21:00:00Z',
            sunrise: '2026-12-21T08:01:00Z', sunset: '2026-12-21T17:04:00Z',
          },
        }),
      ],
    }))

    const daylight = indicatorText(conditions, 'daylight')
    expect(daylight).toContain('09:01')
    expect(daylight).toContain('18:04')
    expect(daylight).toContain('valorado ás 22:00 (21/12) · punto 1')
    expect(daylight).not.toMatch(/luns|2026/)
  })

  it('keeps a wind observation without direction and preserves both offsets of the autumn repeated hour', () => {
    const withoutDirection = {
      indicator: 'wind', category: 'mixed', pointOrder: 5, instant: '2026-10-25T01:30:00Z', value: 38.5,
    } as const
    const conditions = mountConditions(candidate({
      start: '2026-10-25T00:00:00Z',
      end: '2026-10-25T03:00:00Z',
      indicators: [
        indicator('precipitation', {
          absences: [{ indicator: 'precipitation', pointOrder: 1, instant: '2026-10-25T00:30:00Z', cause: 'missing' }],
        }),
        indicator('wind', { worstObservation: withoutDirection }),
        indicator('temperature'),
        indicator('daylight'),
      ],
    }))

    expect(indicatorText(conditions, 'wind')).toContain('38,5 km/h')
    expect(indicatorText(conditions, 'wind')).toContain('ás 02:30 (UTC+01:00) · punto 5')
    expect(indicatorText(conditions, 'wind')).not.toContain('dirección')
    expect(indicatorText(conditions, 'precipitation')).toContain('Punto 1, 02:30 (UTC+02:00): falta o dato')
  })

  it('shows worstKnown and absences only when data is missing, keeping an incomplete category distinct', () => {
    const conditions = mountConditions(candidate({
      category: 'incomplete',
      indicators: [
        indicator('precipitation', {
          category: 'incomplete',
          absences: [{ indicator: 'precipitation', pointOrder: 2, instant: '2026-10-04T10:00:00Z', cause: 'source_absent' }],
        }),
        indicator('wind', { category: 'incomplete', worstKnown: undefined }),
        indicator('temperature'),
        indicator('daylight'),
      ],
    }))

    const precipitation = indicatorText(conditions, 'precipitation')
    expect(precipitation).toContain('PrecipitaciónValoración incompleta')
    expect(precipitation).toContain('Cos datos dispoñibles: Favorable')
    expect(precipitation).toContain('Sen datos dispoñibles.')
    expect(precipitation).toContain('Punto 2, 12:00: a fonte non enviou este dato')
    expect(indicatorText(conditions, 'wind')).not.toContain('Cos datos dispoñibles')
    expect(indicatorText(conditions, 'wind')).not.toMatch(/\d+(,\d+)? km\/h/)
    expect(indicatorText(conditions, 'temperature')).not.toContain('Cos datos dispoñibles')
  })

  const CAUSES: [AbsenceCause, string, string][] = [
    ['missing', 'falta o dato', 'falta el dato'],
    ['source_absent', 'a fonte non enviou este dato', 'la fuente no envió este dato'],
    ['target_error', 'erro ao consultar este punto', 'error al consultar este punto'],
    ['normalization_rejected', 'o dato recibido non era válido', 'el dato recibido no era válido'],
    ['unprocessed', 'este dato non se procesou', 'este dato no se procesó'],
    ['attempt_failed', 'fallou a descarga deste dato', 'falló la descarga de este dato'],
    ['not_attempted', 'non se puido consultar este dato', 'no se pudo consultar este dato'],
  ]

  it.each(CAUSES)('names the %s absence cause in both locales', (cause, gl, es) => {
    const window = candidate({
      indicators: [
        indicator('precipitation'), indicator('wind'),
        indicator('temperature', {
          category: 'incomplete', absences: [{ indicator: 'temperature', pointOrder: 4, instant: '2026-10-04T09:00:00Z', cause }],
        }),
        indicator('daylight'),
      ],
    })

    expect(indicatorText(mountConditions(window, 'gl'), 'temperature')).toContain(`Punto 4, 11:00: ${gl}`)
    wrapper?.unmount()
    expect(indicatorText(mountConditions(window, 'es'), 'temperature')).toContain(`Punto 4, 11:00: ${es}`)
  })

  it('labels a daylight absence by its solar date without inventing an instant or UTC offset', () => {
    const conditions = mountConditions(candidate({
      indicators: [
        indicator('precipitation'), indicator('wind'), indicator('temperature'),
        indicator('daylight', {
          category: 'incomplete', worstKnown: undefined,
          absences: [{ indicator: 'daylight', pointOrder: 1, solarDate: '2026-10-04', cause: 'not_attempted' }],
        }),
      ],
    }))

    expect(indicatorText(conditions, 'daylight')).toContain('Punto 1, día 4/10/2026: non se puido consultar este dato')
    expect(conditions.get('[data-indicator="daylight"] time').attributes('datetime')).toBe('2026-10-04')
    expect(indicatorText(conditions, 'daylight')).not.toContain('UTC+')
  })

  it.each(['mixed', 'unfavorable'] as const)('presents the supplied principal limit of a %s candidate in plain language and keeps tied indicators', (category) => {
    const tied = {
      indicator: 'temperature', category, pointOrder: 1, instant: '2026-10-04T09:00:00Z', value: 31,
    } as const
    const conditions = mountConditions(candidate({
      category,
      limitingCondition: { ...WIND, category },
      indicators: [
        indicator('precipitation'),
        indicator('wind', { category, worstKnown: category, worstObservation: { ...WIND, category } }),
        indicator('temperature', { category, worstKnown: category, worstObservation: tied }),
        indicator('daylight'),
      ],
    }))

    expect(conditions.get('[data-principal]').text())
      .toBe('Vento de 38,5 km/h, dirección 270° ás 13:00 (punto 5)')
    expect(conditions.findAll('[data-principal]')).toHaveLength(1)
    expect(indicatorText(conditions, 'temperature')).toContain('31 °C')
    expect(indicatorText(conditions, 'temperature')).toContain('punto 1')
  })

  it.each(['favorable', 'incomplete'] as const)('presents no principal limit for a %s candidate', (category) => {
    const conditions = mountConditions(candidate({ category }))

    expect(conditions.find('[data-principal]').exists()).toBe(false)
    expect(conditions.text()).not.toContain('Factor limitante')
  })

  it('presents snow summary, prominent warning and collapsed detail table outside the indicators', () => {
    const conditions = mountConditions(candidate({
      snowReadings: [{ pointOrder: 3, instant: '2026-10-04T10:00:00Z', levelMeters: 1450 }],
      snowAbsences: [{ indicator: 'snow_level', pointOrder: 2, instant: '2026-10-04T09:00:00Z', cause: 'attempt_failed' }],
      warnings: [{ code: 'snow_level_near_point', pointOrder: 3, instant: '2026-10-04T10:00:00Z', lowestLevelMeters: 1200 }],
    }))
    const snow = conditions.get('[data-snow]')
    const details = snow.get('details')

    expect(conditions.findAll('[data-indicator]')).toHaveLength(4)
    expect(snow.text()).toContain('Información complementaria; non cambia a categoría.')
    expect(snow.text()).toContain('Que non haxa avisos non quere dicir que non haxa neve.')
    expect(snow.get('[data-snow-summary]').text()).toContain('Cota de 1450 m')
    expect(snow.text()).toContain('Punto 3, 12:00: cota de neve preto do punto, mínima de 1200 m')
    expect(details.attributes('open')).toBeUndefined()
    expect(details.findAll('thead th').map((cell) => cell.text())).toEqual(['Hora', 'Cota'])
    expect(details.get('table').text()).toContain('1450 m')
    expect(details.text()).toContain('Punto 2, 11:00: fallou a descarga deste dato')
  })

  it('summarizes multi-point snow readings as a range with a collapsed hour × point matrix', () => {
    const readings = [
      { pointOrder: 1, instant: '2026-10-04T08:00:00Z', levelMeters: 1883 },
      { pointOrder: 2, instant: '2026-10-04T08:00:00Z', levelMeters: 1806 },
      { pointOrder: 3, instant: '2026-10-04T08:00:00Z', levelMeters: 1793 },
      { pointOrder: 4, instant: '2026-10-04T08:00:00Z', levelMeters: 1770 },
      { pointOrder: 5, instant: '2026-10-04T08:00:00Z', levelMeters: 1774 },
      { pointOrder: 1, instant: '2026-10-04T09:00:00Z', levelMeters: 1578.5 },
      { pointOrder: 5, instant: '2026-10-04T09:00:00Z', levelMeters: 1374 },
    ] as const
    const conditions = mountConditions(candidate({ snowReadings: [...readings] }))
    const snow = conditions.get('[data-snow]')
    const details = snow.get('details')

    expect(snow.get('[data-snow-summary]').text()).toContain('Cota entre 1374 m e 1883 m')
    expect(snow.get('[data-snow-summary]').text()).toContain('Máis baixa: 1374 m · P5, 11:00')
    expect(details.attributes('open')).toBeUndefined()
    expect(details.findAll('thead th').map((cell) => cell.text())).toEqual(['Hora', 'P1', 'P2', 'P3', 'P4', 'P5'])
    expect(details.findAll('tbody tr')).toHaveLength(2)
    expect(details.get('table').text()).toContain('1578,5 m')
    expect(details.get('table').text()).toContain('—')
  })

  it('shows absence count without an invented range when only snow absences are present', () => {
    const conditions = mountConditions(candidate({
      snowAbsences: [
        { indicator: 'snow_level', pointOrder: 1, instant: '2026-10-04T08:00:00Z', cause: 'missing' },
        { indicator: 'snow_level', pointOrder: 2, instant: '2026-10-04T09:00:00Z', cause: 'source_absent' },
      ],
    }))
    const snow = conditions.get('[data-snow]')

    expect(snow.find('[data-snow-summary]').exists()).toBe(false)
    expect(snow.text()).toContain('2 datos de cota de neve sen dispoñibilidade')
    expect(snow.get('details').attributes('open')).toBeUndefined()
    expect(snow.get('details').find('table').exists()).toBe(false)
    expect(snow.get('details').text()).toContain('Punto 1, 10:00: falta o dato')
  })

  it.each([
    ['gl', '1 dato de cota de neve sen dispoñibilidade'],
    ['es', '1 dato de cota de nieve sin disponibilidad'],
  ] as const)('uses singular grammar when only one snow absence is present in %s', (locale, expected) => {
    const conditions = mountConditions(candidate({
      snowAbsences: [
        { indicator: 'snow_level', pointOrder: 1, instant: '2026-10-04T08:00:00Z', cause: 'missing' },
      ],
    }), locale)
    const snow = conditions.get('[data-snow]')

    expect(snow.find('[data-snow-summary]').exists()).toBe(false)
    expect(snow.text()).toContain(expected)
    expect(snow.get('details > summary').text()).toBe(expected)
  })

  it.each([
    ['gl', 'Sen datos nin avisos de cota de neve para este tramo.'],
    ['es', 'Sin datos ni avisos de cota de nieve para este tramo.'],
  ] as const)('renders a single discreet %s line when snow arrays are empty', (locale, none) => {
    const conditions = mountConditions(candidate(), locale)
    const snow = conditions.get('[data-snow]')

    expect(snow.element.tagName).toBe('P')
    expect(snow.text()).toBe(none)
    expect(conditions.findAll('[data-snow] li')).toHaveLength(0)
  })
})
