import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'

import RouteEvaluationSummary from '../app/routeexperience/RouteEvaluationSummary.vue'
import type { EvaluationView } from '../app/routeexperience/route-evaluation'
import type { CandidateWindow, ConditionIndicator, RouteEvaluationOutcome } from '../generated/types.gen'

type Locale = 'gl' | 'es'

function indicator(name: ConditionIndicator['indicator']): ConditionIndicator {
  return { indicator: name, category: 'favorable', worstKnown: 'favorable', absences: [] }
}

function candidate(start: string, end: string, overrides: Partial<CandidateWindow> = {}): CandidateWindow {
  return {
    start,
    end,
    category: 'favorable',
    indicators: [indicator('precipitation'), indicator('wind'), indicator('temperature'), indicator('daylight')],
    snowAbsences: [],
    snowReadings: [],
    warnings: [],
    ...overrides,
  }
}

function limit(indicatorName: 'precipitation' | 'wind' | 'temperature' | 'daylight', category: 'mixed' | 'unfavorable') {
  if (indicatorName === 'daylight') {
    return {
      indicator: 'daylight', category, pointOrder: 1, instant: '2026-10-04T18:00:00Z',
      sunrise: '2026-10-04T06:30:00Z', sunset: '2026-10-04T18:10:00Z',
    } as const
  }
  return { indicator: indicatorName, category, pointOrder: 1, instant: '2026-10-04T09:00:00Z', value: 42 } as const
}

const EVIDENCE = {
  policyVersion: 'hiking-2026-09',
  forecast: { model: 'WRF', grid: '1km', referenceTime: '2026-10-04T00:00:00Z', runAgeSeconds: 3600, warnings: [] },
  points: [],
}

function ready(candidates: CandidateWindow[]): RouteEvaluationOutcome {
  return { status: 'ready', ...EVIDENCE, candidates }
}

function evaluated(outcome: RouteEvaluationOutcome, durationHours = 4): EvaluationView {
  return { kind: 'evaluated', evaluation: { durationHours, outcome } }
}

let wrapper: VueWrapper | undefined

function mountSummary(view: EvaluationView, locale: Locale = 'gl', intendedDurationMinutes = 220) {
  wrapper = mount(RouteEvaluationSummary, { props: { locale, intendedDurationMinutes, view }, attachTo: document.body })
  return wrapper
}

function status(summary: VueWrapper) {
  return summary.get('[role="status"]').text()
}

function dayStatus(summary: VueWrapper) {
  return summary.get('[data-day-status]').text()
}

function dayPills(summary: VueWrapper) {
  return summary.findAll('[data-day-pill]')
}

function dayPill(summary: VueWrapper, date: string) {
  return summary.get(`[data-day-pill][data-day-date="${date}"]`)
}

function selectedDayValue(summary: VueWrapper) {
  return summary.get('[data-day-pill][aria-pressed="true"]').attributes('data-day-date')
}

async function chooseDay(summary: VueWrapper, date: string) {
  const pill = dayPill(summary, date)
  ;(pill.element as HTMLButtonElement).focus()
  await pill.trigger('click')
}

// The compact line of each candidate row; the evidence belongs to the single detail panel.
function items(summary: VueWrapper) {
  return summary.findAll('ol > li > button').map((item) => item.text())
}

function pressed(summary: VueWrapper) {
  return summary.findAll('ol > li > button').map((button) => button.attributes('aria-pressed'))
}

function panel(summary: VueWrapper) {
  return summary.get('[data-candidate-panel]')
}

async function select(summary: VueWrapper, index: number) {
  await summary.findAll('ol > li > button')[index]!.trigger('click')
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

describe('RouteEvaluationSummary', () => {
  it.each([
    ['gl', 'Valoración meteorolóxica', 'Consultando a predición.'],
    ['es', 'Valoración meteorológica', 'Consultando la predicción.'],
  ] as const)('announces initial %s loading under its own heading without results or retry', (locale, title, loading) => {
    const summary = mountSummary({ kind: 'loading', retrying: false }, locale)

    expect(summary.get('h2').text()).toBe(title)
    expect(status(summary)).toBe(loading)
    expect(summary.find('ol').exists()).toBe(false)
    expect(summary.find('button').exists()).toBe(false)
  })

  it('lists every candidate in chronological order with local times, offsets and categories', () => {
    const summary = mountSummary(evaluated(ready([
      candidate('2026-10-04T10:00:00Z', '2026-10-04T14:00:00Z', { category: 'mixed', limitingCondition: limit('wind', 'mixed') }),
      candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z'),
    ])))

    expect(status(summary)).toBe('Valoración lista.')
    expect(summary.get('[role="status"]').classes()).toContain('visually-hidden')
    expect(items(summary)).toEqual([
      '10:00–14:00 Favorable',
      '12:00–16:00 Mixta Factor limitante: vento',
    ])
    expect(summary.get('[data-day-zone]').text()).toBe('UTC+02:00')
    expect(summary.get('[data-day-selector]').classes()).toContain('print:hidden')
    expect(summary.get('h3').text()).toBe('domingo, 4/10/2026 (UTC+02:00)')
    expect(summary.get('h3').classes()).toEqual(expect.arrayContaining(['hidden', 'print:block']))
    const times = summary.findAll('ol > li > button')[0]!.findAll('time')
    expect(times.map((time) => time.attributes('datetime'))).toEqual(['2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z'])
  })

  it('shows a single duration chip, naming the intended duration only when rounded', () => {
    const rounded = mountSummary(evaluated(ready([candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z')]), 4), 'gl', 220)
    expect(rounded.find('dl').exists()).toBe(false)
    expect(rounded.get('[data-duration-chip]').text()).toBe('Tramos de 4 h (ruta de 3 h 40 min)')
    rounded.unmount()

    const exact = mountSummary(evaluated(ready([candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z')]), 4), 'gl', 240)
    expect(exact.get('[data-duration-chip]').text()).toBe('Tramos de 4 h')
  })

  it.each([
    ['precipitation', 'precipitación'],
    ['wind', 'vento'],
    ['temperature', 'temperatura'],
    ['daylight', 'luz diúrna'],
  ] as const)('names the supplied %s limit of an unfavorable window', (name, label) => {
    const summary = mountSummary(evaluated(ready([
      candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z', { category: 'unfavorable', limitingCondition: limit(name, 'unfavorable') }),
    ])))

    expect(items(summary)[0]).toContain(`Desfavorable Factor limitante: ${label}`)
  })

  it('explains an incomplete window as missing data, not bad weather, without inventing a limit', async () => {
    const summary = mountSummary(evaluated(ready([
      candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z', { category: 'incomplete' }),
      candidate('2026-10-04T09:00:00Z', '2026-10-04T13:00:00Z'),
    ])))

    const [incomplete, favorable] = items(summary)
    expect(incomplete).toBe('10:00–14:00 Valoración incompleta')
    expect(favorable).not.toContain('limitante')
    await select(summary, 0)
    expect(panel(summary).get('[data-panel-summary]').text())
      .toContain('Valoración incompleta: faltan datos para asignar categoría')
    expect(panel(summary).text()).not.toMatch(/Desfavorable|limitante/)
  })

  it('states that no window is favorable while still listing every candidate', () => {
    const summary = mountSummary(evaluated(ready([
      candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z', { category: 'unfavorable', limitingCondition: limit('wind', 'unfavorable') }),
      candidate('2026-10-04T09:00:00Z', '2026-10-04T13:00:00Z', { category: 'incomplete' }),
    ])))

    expect(status(summary)).toBe('Ningún tramo sae favorable; amósanse todos coa súa categoría.')
    expect(summary.get('[role="status"]').classes()).not.toContain('visually-hidden')
    expect(items(summary)).toHaveLength(2)
  })

  it('names the end date of a window that crosses local midnight', () => {
    const summary = mountSummary(evaluated(ready([candidate('2026-07-10T20:00:00Z', '2026-07-11T00:00:00Z')])))

    expect(items(summary)[0]).toBe('22:00–02:00 (día seguinte) Favorable')
    expect(panel(summary).attributes('aria-label'))
      .toContain('venres, 10/7/2026, 22:00 (UTC+02:00) – sábado, 11/7/2026, 02:00 (UTC+02:00)')
    expect(panel(summary).get('[data-panel-summary]').text()).toBe('22:00–02:00 (día seguinte) Favorable')
  })

  it('distinguishes windows starting at the repeated autumn hour by their offsets', () => {
    const summary = mountSummary(evaluated(ready([
      candidate('2026-10-25T00:00:00Z', '2026-10-25T04:00:00Z'),
      candidate('2026-10-25T01:00:00Z', '2026-10-25T05:00:00Z'),
    ])))

    expect(items(summary).map((item) => item.split('–')[0])).toEqual(['02:00 (UTC+02:00)', '02:00 (UTC+01:00)'])
    expect(summary.get('h3').text()).toBe('domingo, 25/10/2026 (UTC+02:00 / UTC+01:00)')
  })

  it.each([
    [{ status: 'no_forecast', reason: 'no_promoted_run' }, 'Non hai ningunha predición dispoñible neste momento.'],
    [{ status: 'no_forecast', reason: 'no_horizon', ...EVIDENCE, candidates: [] }, 'A predición dispoñible xa non cobre horas futuras.'],
    [{ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...EVIDENCE, candidates: [] }, 'A predición non cobre aínda a duración completa da ruta.'],
  ] as const)('explains a no-candidate outcome without results or retry', (outcome, message) => {
    const summary = mountSummary(evaluated(outcome as RouteEvaluationOutcome))

    expect(status(summary)).toBe(message)
    expect(summary.find('ol').exists()).toBe(false)
    expect(summary.find('button').exists()).toBe(false)
  })

  it('accepts the 12-hour boundary as an evaluated duration', () => {
    const summary = mountSummary(evaluated(ready([candidate('2026-10-04T08:00:00Z', '2026-10-04T20:00:00Z')]), 12), 'gl', 720)

    expect(summary.get('[data-duration-chip]').text()).toBe('Tramos de 12 h')
    expect(items(summary)).toHaveLength(1)
  })

  it.each([
    ['gl', 'Só se valoran rutas de ata 12 h redondeadas; esta ruta non se valora nin se acurta.'],
    ['es', 'Solo se valoran rutas de hasta 12 h redondeadas; esta ruta no se valora ni se acorta.'],
  ] as const)('explains the %s unsupported duration with both durations and no window', (locale, message) => {
    const summary = mountSummary(evaluated({ status: 'unsupported_duration', maximumDurationHours: 12 }, 13), locale, 721)

    expect(status(summary)).toBe(message)
    expect(summary.get('[data-duration-chip]').text()).toBe('Tramos de 13 h (ruta de 12 h 1 min)')
    expect(summary.find('ol').exists()).toBe(false)
    expect(summary.find('button').exists()).toBe(false)
  })

  it.each([
    ['temporary failure', evaluated({ status: 'temporary_failure' }), 'Non puidemos valorar a predición agora. Téntao de novo.'],
    ['invalid evaluation', { kind: 'invalid' } as const, 'Non puidemos amosar a valoración. Téntao de novo.'],
  ])('offers retry once for a %s', async (_, view, message) => {
    const summary = mountSummary(view)

    expect(status(summary)).toBe(message)
    expect(summary.find('ol').exists()).toBe(false)
    await summary.get('button').trigger('click')
    expect(summary.emitted('retry')).toHaveLength(1)
  })

  it('keeps a pending retry mounted and focused without emitting again', async () => {
    const summary = mountSummary(evaluated({ status: 'temporary_failure' }))
    const button = summary.get('button')
    ;(button.element as HTMLButtonElement).focus()

    await summary.setProps({ view: { kind: 'loading', retrying: true } })
    await summary.get('button').trigger('click')

    expect(status(summary)).toBe('Consultando a predición.')
    expect(summary.get('button').attributes('aria-disabled')).toBe('true')
    expect(document.activeElement).toBe(summary.get('button').element)
    expect(summary.emitted('retry')).toBeUndefined()
    expect(summary.text()).not.toContain('Non foi posible')
  })

  it('reports retry focus and moves focus to its heading on request', async () => {
    const summary = mountSummary(evaluated({ status: 'temporary_failure' }))
    const exposed = summary.vm as unknown as { retryHasFocus(): boolean, focusHeading(): void }

    expect(exposed.retryHasFocus()).toBe(false)
    ;(summary.get('button').element as HTMLButtonElement).focus()
    expect(exposed.retryHasFocus()).toBe(true)
    exposed.focusHeading()
    expect(document.activeElement).toBe(summary.get('h2').element)
  })

  it('presents Spanish categories, limits and labels', () => {
    const summary = mountSummary(evaluated(ready([
      candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z', { category: 'mixed', limitingCondition: limit('wind', 'mixed') }),
      candidate('2026-10-04T09:00:00Z', '2026-10-04T13:00:00Z', { category: 'incomplete' }),
    ])), 'es')

    expect(items(summary)).toEqual([
      '10:00–14:00 Mixta Factor limitante: viento',
      '11:00–15:00 Valoración incompleta',
    ])
    expect(summary.get('[data-duration-chip]').text()).toBe('Tramos de 4 h (ruta de 3 h 40 min)')
    expect(status(summary)).toBe('Ningún tramo sale favorable; se muestran todos con su categoría.')
  })

  describe('day selection', () => {
    const MONDAY_MORNING = candidate('2026-10-05T07:00:00Z', '2026-10-05T11:00:00Z')
    const MONDAY_NOON = candidate('2026-10-05T10:00:00Z', '2026-10-05T14:00:00Z', { category: 'incomplete' })
    const SUNDAY = candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z', {
      category: 'unfavorable', limitingCondition: limit('wind', 'unfavorable'),
    })
    // Thursday after a gap of two days without candidates.
    const THURSDAY = candidate('2026-10-08T08:00:00Z', '2026-10-08T12:00:00Z')

    it('labels a day pill group with only the available days and shows the first day initially', () => {
      const summary = mountSummary(evaluated(ready([THURSDAY, MONDAY_NOON, SUNDAY, MONDAY_MORNING])))

      expect(summary.get('[role="group"]').attributes('aria-label')).toBe('Día')
      expect(dayPills(summary).map((pill) => [pill.attributes('data-day-date'), pill.text(), pill.attributes('aria-pressed')])).toEqual([
        ['2026-10-04', 'domingo, 4/10/2026', 'true'],
        ['2026-10-05', 'luns, 5/10/2026', 'false'],
        ['2026-10-08', 'xoves, 8/10/2026', 'false'],
      ])
      expect(selectedDayValue(summary)).toBe('2026-10-04')
      expect(items(summary)).toEqual([
        '10:00–14:00 Desfavorable Factor limitante: vento',
      ])
      expect(dayStatus(summary)).toBe('')
      expect(document.activeElement).toBe(document.body)
    })

    it('shows the day pill even when only one day is available', () => {
      const summary = mountSummary(evaluated(ready([MONDAY_MORNING, MONDAY_NOON])))

      expect(dayPills(summary).map((pill) => pill.text())).toEqual(['luns, 5/10/2026'])
      expect(items(summary)).toHaveLength(2)
    })

    it('heads the shown windows with their day and marks each category by shape as well as text', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY, MONDAY_MORNING, MONDAY_NOON])))

      expect(summary.get('h3').text()).toBe('domingo, 4/10/2026 (UTC+02:00)')
      await chooseDay(summary, '2026-10-05')

      expect(summary.get('h3').text()).toBe('luns, 5/10/2026 (UTC+02:00)')
      expect(summary.findAll('ol > li > button svg').map((shape) => shape.attributes('data-shape'))).toEqual(['circle', 'dashed-outline'])
    })

    it('shows no day heading without candidate windows', () => {
      const summary = mountSummary(evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...EVIDENCE, candidates: [] }))

      expect(summary.find('h3').exists()).toBe(false)
    })

    it.each([
      ['gl', '2026-10-05', 'luns, 5/10/2026: 2 tramos.', 2],
      ['gl', '2026-10-08', 'xoves, 8/10/2026: 1 tramo.', 1],
      ['es', '2026-10-05', 'lunes, 5/10/2026: 2 tramos.', 2],
      ['es', '2026-10-08', 'jueves, 8/10/2026: 1 tramo.', 1],
    ] as const)('in %s, choosing %s shows its rows at once, keeps focus and announces the count', async (locale, date, announcement, count) => {
      const summary = mountSummary(evaluated(ready([SUNDAY, MONDAY_MORNING, MONDAY_NOON, THURSDAY])), locale)

      await chooseDay(summary, date)

      expect(items(summary)).toHaveLength(count)
      expect(summary.findAll('li time').map((time) => time.attributes('datetime'))[0]!.slice(0, 10)).toBe(date)
      expect(dayStatus(summary)).toBe(announcement)
      expect(summary.get('[data-day-status]').classes()).toContain('visually-hidden')
      expect(document.activeElement).toBe(dayPill(summary, date).element)
      expect(summary.emitted('retry')).toBeUndefined()
    })

    it('keeps feedback about favorable windows true for the complete evaluation', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY, MONDAY_MORNING])))

      expect(items(summary)[0]).toContain('Desfavorable')
      expect(status(summary)).toBe('Valoración lista.')
    })

    it('retains a selected day that a replacement evaluation still offers, without a notice', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY, MONDAY_MORNING])))
      await chooseDay(summary, '2026-10-05')

      await summary.setProps({ view: evaluated(ready([SUNDAY, MONDAY_MORNING, MONDAY_NOON])) })

      expect(selectedDayValue(summary)).toBe('2026-10-05')
      expect(items(summary)).toHaveLength(2)
      expect(dayStatus(summary)).toBe('')
    })

    it.each([
      ['gl', 'O día seleccionado antes xa non ten tramos dispoñibles. domingo, 4/10/2026: 1 tramo.'],
      ['es', 'El día seleccionado antes ya no tiene tramos disponibles. domingo, 4/10/2026: 1 tramo.'],
    ] as const)('in %s, falls back to the first day and explains a disappeared selection', async (locale, announcement) => {
      const summary = mountSummary(evaluated(ready([SUNDAY, THURSDAY])), locale)
      await chooseDay(summary, '2026-10-08')

      await summary.setProps({ view: evaluated(ready([SUNDAY, MONDAY_MORNING])) })

      expect(selectedDayValue(summary)).toBe('2026-10-04')
      expect(items(summary)).toHaveLength(1)
      expect(dayStatus(summary)).toBe(announcement)
      expect(summary.get('[data-day-status]').classes()).not.toContain('visually-hidden')
    })

    it.each([
      ['loading', { kind: 'loading', retrying: false } as const],
      ['invalid', { kind: 'invalid' } as const],
      ['temporary failure', evaluated({ status: 'temporary_failure' })],
      ['no run', evaluated({ status: 'no_forecast', reason: 'no_promoted_run' })],
      ['no horizon', evaluated({ status: 'no_forecast', reason: 'no_horizon', ...EVIDENCE, candidates: [] })],
      ['insufficient horizon', evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...EVIDENCE, candidates: [] })],
      ['unsupported duration', evaluated({ status: 'unsupported_duration', maximumDurationHours: 12 }, 13)],
    ])('removes the selector and rows while %s, then retains the same day', async (_, view) => {
      const summary = mountSummary(evaluated(ready([SUNDAY, MONDAY_MORNING])))
      await chooseDay(summary, '2026-10-05')

      await summary.setProps({ view })

      expect(summary.find('[data-day-selector]').exists()).toBe(false)
      expect(summary.find('li').exists()).toBe(false)
      expect(dayStatus(summary)).toBe('')

      await summary.setProps({ view: evaluated(ready([SUNDAY, MONDAY_NOON])) })

      expect(selectedDayValue(summary)).toBe('2026-10-05')
      expect(items(summary)[0]).toContain('Valoración incompleta')
      expect(dayStatus(summary)).toBe('')
    })

    it('gives the first ready evaluation after loading no disappearance notice', async () => {
      const summary = mountSummary({ kind: 'loading', retrying: false })

      await summary.setProps({ view: evaluated(ready([MONDAY_MORNING, THURSDAY])) })

      expect(selectedDayValue(summary)).toBe('2026-10-05')
      expect(dayStatus(summary)).toBe('')
      expect(document.activeElement).toBe(document.body)
    })
  })
  describe('candidate conditions', () => {
    const SUNDAY_MIXED = candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z', {
      category: 'mixed', limitingCondition: limit('wind', 'mixed'),
    })
    const SUNDAY_LATER = candidate('2026-10-04T09:00:00Z', '2026-10-04T13:00:00Z')
    const SUNDAY_LAST = candidate('2026-10-04T10:00:00Z', '2026-10-04T14:00:00Z', { category: 'unfavorable' })
    const MONDAY = candidate('2026-10-05T08:00:00Z', '2026-10-05T12:00:00Z', { category: 'mixed' })
    const MONDAY_FAVORABLE = candidate('2026-10-05T09:00:00Z', '2026-10-05T13:00:00Z')

    it.each([
      ['gl', 'Condicións do tramo domingo, 4/10/2026, 11:00 (UTC+02:00) – 15:00 (UTC+02:00)'],
      ['es', 'Condiciones del tramo domingo, 4/10/2026, 11:00 (UTC+02:00) – 15:00 (UTC+02:00)'],
    ] as const)('details only the first favourable %s window in one panel named after it', (locale, name) => {
      const summary = mountSummary(evaluated(ready([SUNDAY_MIXED, SUNDAY_LATER, SUNDAY_LAST])), locale)

      expect(pressed(summary)).toEqual(['false', 'true', 'false'])
      expect(summary.findAll('[data-candidate-panel]')).toHaveLength(1)
      expect(panel(summary).attributes('aria-label')).toBe(name)
      expect(panel(summary).findAll('[data-indicator]')).toHaveLength(4)
      expect(summary.find('details').exists()).toBe(false)
    })

    it('details the first window of a day without a favourable one', () => {
      const summary = mountSummary(evaluated(ready([SUNDAY_MIXED, SUNDAY_LAST])))

      expect(pressed(summary)).toEqual(['true', 'false'])
      expect(panel(summary).get('[data-principal]').text()).toContain('Vento de')
    })

    it('details a chosen row without a request or retry, keeping focus on it', async () => {
      const fetchSpy = vi.fn()
      vi.stubGlobal('fetch', fetchSpy)
      const summary = mountSummary(evaluated(ready([SUNDAY_MIXED, SUNDAY_LATER])))
      const first = summary.findAll('ol > li > button')[0]!
      ;(first.element as HTMLButtonElement).focus()

      await select(summary, 0)

      expect(pressed(summary)).toEqual(['true', 'false'])
      expect(panel(summary).find('[data-principal]').exists()).toBe(true)
      expect(document.activeElement).toBe(first.element)
      expect(fetchSpy).not.toHaveBeenCalled()
      expect(summary.emitted('retry')).toBeUndefined()
      vi.unstubAllGlobals()
    })

    it('selects with the timeline as well, keeping list and timeline in step', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY_MIXED, SUNDAY_LATER])))

      await summary.findAll('[data-timeline-bar]')[0]!.trigger('click')

      expect(pressed(summary)).toEqual(['true', 'false'])
      expect(summary.findAll('[data-timeline-bar]').map((bar) => bar.attributes('aria-checked'))).toEqual(['true', 'false'])
    })

    it('selects the initial window of a day when the day changes, also when returning to the earlier day', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY_MIXED, SUNDAY_LATER, MONDAY, MONDAY_FAVORABLE])))
      await select(summary, 0)

      await chooseDay(summary, '2026-10-05')
      expect(pressed(summary)).toEqual(['false', 'true'])
      await chooseDay(summary, '2026-10-04')

      expect(pressed(summary)).toEqual(['false', 'true'])
      expect(document.activeElement).toBe(dayPill(summary, '2026-10-04').element)
    })

    it('starts over for a replacement evaluation with the same starts and day', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY_MIXED, SUNDAY_LATER])))
      await select(summary, 0)

      await summary.setProps({ view: evaluated(ready([SUNDAY_MIXED, SUNDAY_LATER])) })

      expect(pressed(summary)).toEqual(['false', 'true'])
    })

    it('keeps the selection when the unchanged evaluation renders again', async () => {
      const view = evaluated(ready([SUNDAY_MIXED, SUNDAY_LATER]))
      const summary = mountSummary(view)
      await select(summary, 0)

      await summary.setProps({ view, locale: 'es' })

      expect(pressed(summary)).toEqual(['true', 'false'])
      expect(panel(summary).attributes('aria-label')).toContain('Condiciones del tramo domingo, 4/10/2026, 10:00')
    })

    it('shows no stale evidence while loading', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY_MIXED])))

      await summary.setProps({ view: { kind: 'loading', retrying: false } })
      expect(summary.find('[data-candidate-panel]').exists()).toBe(false)
      await summary.setProps({ view: evaluated(ready([SUNDAY_MIXED])) })

      expect(pressed(summary)).toEqual(['true'])
    })
  })
})
