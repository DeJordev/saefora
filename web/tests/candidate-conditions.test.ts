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

    expect(indicatorText(conditions, 'precipitation')).toContain('0,000000000000000000001 mm')
    expect(indicatorText(conditions, 'wind')).toContain('0,00000012345678901234566 km/h')
    expect(indicatorText(conditions, 'wind')).toContain('0°')
    expect(indicatorText(conditions, 'temperature')).toContain('-0,000000000000000000001 °C')
    expect(conditions.get('[data-snow]').text()).toContain('1450,5 m')
    expect(indicatorText(conditions, 'precipitation')).toContain('Precipitación: Favorable')
  })

  it.each([
    ['gl', 'Ver condicións', 'Ver condicións da xanela'],
    ['es', 'Ver condiciones', 'Ver condiciones de la ventana'],
  ] as const)('starts as a closed native %s disclosure named after its window', (locale, visible, name) => {
    const conditions = mountConditions(candidate(), locale)
    const details = conditions.get('details').element as HTMLDetailsElement
    const summary = conditions.get('summary')

    expect(details.open).toBe(false)
    expect(details.hasAttribute('name')).toBe(false)
    expect(summary.text()).toBe(visible)
    expect(summary.attributes('aria-label')).toBe(`${name} ${WINDOW_LABEL}`)
  })

  it('opens and closes from its summary, keeping focus and making no request', async () => {
    const fetchSpy = vi.fn()
    vi.stubGlobal('fetch', fetchSpy)
    const conditions = mountConditions(candidate())
    const details = conditions.get('details').element as HTMLDetailsElement
    const summary = conditions.get('summary').element as HTMLElement

    summary.focus()
    summary.click()
    expect(details.open).toBe(true)
    expect(document.activeElement).toBe(summary)
    summary.click()
    expect(details.open).toBe(false)
    expect(document.activeElement).toBe(summary)
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it.each([
    ['gl', ['Precipitación: Favorable', 'Vento: Mixta', 'Temperatura: Desfavorable', 'Luz diúrna: Valoración incompleta']],
    ['es', ['Precipitación: Favorable', 'Viento: Mixta', 'Temperatura: Desfavorable', 'Luz diurna: Valoración incompleta']],
  ] as const)('lists the four %s indicators in contract order with textual categories', (locale, expected) => {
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
    items.forEach((item, index) => expect(item.find('p').text()).toContain(expected[index]))
  })

  it('presents worst observations in their units, points and local instants', () => {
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

    expect(indicatorText(conditions, 'precipitation'))
      .toContain('Peor observación: 0 mm de precipitación horaria, Punto 1, domingo, 4/10/2026, 11:00 (UTC+02:00)')
    expect(indicatorText(conditions, 'wind'))
      .toContain('Peor observación: 38,5 km/h, dirección 270°, Punto 5, domingo, 4/10/2026, 13:00 (UTC+02:00)')
    expect(indicatorText(conditions, 'temperature'))
      .toContain('Peor observación: -2,5 °C, Punto 2, luns, 5/10/2026, 00:00 (UTC+02:00)')
    expect(indicatorText(conditions, 'daylight')).toContain(
      'Peor observación: Punto 1, instante valorado domingo, 4/10/2026, 20:00 (UTC+02:00); '
      + 'saída do sol domingo, 4/10/2026, 08:30 (UTC+02:00); posta do sol domingo, 4/10/2026, 20:10 (UTC+02:00)',
    )
    expect(conditions.get('[data-indicator="daylight"] time[datetime="2026-10-04T06:30:00Z"]').exists()).toBe(true)
  })

  it.each([
    ['gl', 'luns, 5/10/2026, 04:00 (UTC+02:00); a xanela remata na data UTC seguinte e non hai información solar do día de inicio'],
    ['es', 'lunes, 5/10/2026, 04:00 (UTC+02:00); la ventana termina en la fecha UTC siguiente y no hay información solar del día de inicio'],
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

    expect(indicatorText(conditions, 'daylight')).toContain(expected)
    expect(conditions.get('[data-principal]').text()).toContain(expected)
    expect(conditions.text()).not.toMatch(/saída do sol|salida del sol|undefined|Invalid/)
  })

  it('keeps a wind observation without direction and both instants of the autumn repeated hour', () => {
    const withoutDirection = {
      indicator: 'wind', category: 'mixed', pointOrder: 5, instant: '2026-10-25T01:30:00Z', value: 38.5,
    } as const
    const conditions = mountConditions(candidate({
      indicators: [
        indicator('precipitation', {
          absences: [{ indicator: 'precipitation', pointOrder: 1, instant: '2026-10-25T00:30:00Z', cause: 'missing' }],
        }),
        indicator('wind', { worstObservation: withoutDirection }),
        indicator('temperature'),
        indicator('daylight'),
      ],
    }))

    expect(indicatorText(conditions, 'wind')).toContain('38,5 km/h, Punto 5, domingo, 25/10/2026, 02:30 (UTC+01:00)')
    expect(indicatorText(conditions, 'wind')).not.toContain('dirección')
    expect(indicatorText(conditions, 'precipitation')).toContain('Punto 1, domingo, 25/10/2026, 02:30 (UTC+02:00)')
  })

  it('says when no worst observation exists and keeps an incomplete category with its known evidence', () => {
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
    expect(precipitation).toContain('Precipitación: Valoración incompleta')
    expect(precipitation).toContain('Peor categoría cos datos coñecidos: Favorable')
    expect(precipitation).toContain('Non hai ningunha peor observación dispoñible.')
    expect(precipitation).toContain('Punto 2, domingo, 4/10/2026, 12:00 (UTC+02:00): a fonte non ofreceu o dato')
    expect(indicatorText(conditions, 'wind')).not.toContain('Peor categoría')
    expect(indicatorText(conditions, 'wind')).not.toMatch(/\d+(,\d+)? km\/h/)
  })

  const CAUSES: [AbsenceCause, string, string][] = [
    ['missing', 'falta o dato', 'falta el dato'],
    ['source_absent', 'a fonte non ofreceu o dato', 'la fuente no ofreció el dato'],
    ['target_error', 'houbo un erro ao consultar este punto', 'hubo un error al consultar este punto'],
    ['normalization_rejected', 'o dato rexeitouse ao normalizalo', 'el dato se rechazó al normalizarlo'],
    ['unprocessed', 'o dato non se procesou', 'el dato no se procesó'],
    ['attempt_failed', 'fallou o intento de obter o dato', 'falló el intento de obtener el dato'],
    ['not_attempted', 'non se intentou obter o dato', 'no se intentó obtener el dato'],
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

    expect(indicatorText(mountConditions(window, 'gl'), 'temperature')).toContain(`Punto 4, domingo, 4/10/2026, 11:00 (UTC+02:00): ${gl}`)
    wrapper?.unmount()
    expect(indicatorText(mountConditions(window, 'es'), 'temperature')).toContain(`Punto 4, domingo, 4/10/2026, 11:00 (UTC+02:00): ${es}`)
  })

  it('labels a daylight absence by its UTC solar date without inventing an instant', () => {
    const conditions = mountConditions(candidate({
      indicators: [
        indicator('precipitation'), indicator('wind'), indicator('temperature'),
        indicator('daylight', {
          category: 'incomplete', worstKnown: undefined,
          absences: [{ indicator: 'daylight', pointOrder: 1, solarDate: '2026-10-04', cause: 'not_attempted' }],
        }),
      ],
    }))

    expect(indicatorText(conditions, 'daylight')).toContain('Punto 1, data solar UTC 4/10/2026: non se intentou obter o dato')
    expect(conditions.get('[data-indicator="daylight"] time').attributes('datetime')).toBe('2026-10-04')
    expect(indicatorText(conditions, 'daylight')).not.toContain('UTC+')
  })

  it.each(['mixed', 'unfavorable'] as const)('presents the supplied principal limit of a %s candidate and keeps tied indicators', (category) => {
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
      .toBe('Condición limitante principal: vento, 38,5 km/h, dirección 270°, Punto 5, domingo, 4/10/2026, 13:00 (UTC+02:00)')
    expect(conditions.findAll('[data-principal]')).toHaveLength(1)
    expect(indicatorText(conditions, 'temperature')).toContain('31 °C, Punto 1')
  })

  it.each(['favorable', 'incomplete'] as const)('presents no principal limit for a %s candidate', (category) => {
    const conditions = mountConditions(candidate({ category }))

    expect(conditions.find('[data-principal]').exists()).toBe(false)
    expect(conditions.text()).not.toContain('Condición limitante')
  })

  it('presents every supplied snow reading, absence and warning as information outside the indicators', () => {
    const conditions = mountConditions(candidate({
      snowReadings: [{ pointOrder: 3, instant: '2026-10-04T10:00:00Z', levelMeters: 1450 }],
      snowAbsences: [{ indicator: 'snow_level', pointOrder: 2, instant: '2026-10-04T09:00:00Z', cause: 'attempt_failed' }],
      warnings: [{ code: 'snow_level_near_point', pointOrder: 3, instant: '2026-10-04T10:00:00Z', lowestLevelMeters: 1200 }],
    }))
    const snow = conditions.get('[data-snow]').text()

    expect(conditions.findAll('[data-indicator]')).toHaveLength(4)
    expect(snow).toContain('Esta información non cambia a categoría da xanela.')
    expect(snow).toContain('Que non haxa avisos informativos non quere dicir que non haxa neve.')
    expect(snow).toContain('Punto 3, domingo, 4/10/2026, 12:00 (UTC+02:00): cota de neve de 1450 m')
    expect(snow).toContain('Punto 2, domingo, 4/10/2026, 11:00 (UTC+02:00): fallou o intento de obter o dato')
    expect(snow).toContain('Punto 3, domingo, 4/10/2026, 12:00 (UTC+02:00): cota de neve próxima ao punto, mínima de 1200 m')
    expect(conditions.get('summary').text()).toBe('Ver condicións')
  })

  it.each([
    ['gl', 'Non se subministrou información de cota de neve para esta xanela.'],
    ['es', 'No se ha suministrado información de cota de nieve para esta ventana.'],
  ] as const)('invents no %s snow finding from empty snow arrays', (locale, none) => {
    const conditions = mountConditions(candidate(), locale)

    expect(conditions.get('[data-snow]').text()).toContain(none)
    expect(conditions.findAll('[data-snow] li')).toHaveLength(0)
  })
})
