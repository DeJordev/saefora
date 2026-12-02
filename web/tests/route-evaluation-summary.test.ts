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

function daySelect(summary: VueWrapper) {
  return summary.get('select')
}

async function chooseDay(summary: VueWrapper, date: string) {
  const select = daySelect(summary)
  ;(select.element as HTMLSelectElement).focus()
  await select.setValue(date)
}

// The visible line of each candidate row, without its condition evidence.
function items(summary: VueWrapper) {
  return summary.findAll('ol > li > p').map((item) => item.text())
}

function disclosures(summary: VueWrapper) {
  return summary.findAll('ol > li > details').map((details) => details.element as HTMLDetailsElement)
}

function openDisclosure(summary: VueWrapper, index: number) {
  summary.findAll('ol > li > details > summary')[index]!.element.click()
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

describe('RouteEvaluationSummary', () => {
  it.each([
    ['gl', 'Valoración meteorolóxica', 'Consultando a valoración meteorolóxica.'],
    ['es', 'Valoración meteorológica', 'Consultando la valoración meteorológica.'],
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

    expect(status(summary)).toBe('Valoración meteorolóxica cargada.')
    expect(items(summary)).toEqual([
      'domingo, 4/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00) Favorable',
      'domingo, 4/10/2026, 12:00 (UTC+02:00) – 16:00 (UTC+02:00) Mixta. Condición limitante principal: vento',
    ])
    const times = summary.findAll('ol > li > p')[0]!.findAll('time')
    expect(times.map((time) => time.attributes('datetime'))).toEqual(['2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z'])
  })

  it('shows the exact editorial duration and the rounded evaluated duration separately', () => {
    const summary = mountSummary(evaluated(ready([candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z')])))

    expect(summary.findAll('dt').map((term) => term.text())).toEqual([
      'Duración prevista', 'Duración valorada (redondeada á hora superior)',
    ])
    expect(summary.findAll('dd').map((value) => value.text())).toEqual(['3 h 40 min', '4 h'])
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

    expect(items(summary)[0]).toContain(`Desfavorable. Condición limitante principal: ${label}`)
  })

  it('explains an incomplete window as missing data, not bad weather, without inventing a limit', () => {
    const summary = mountSummary(evaluated(ready([
      candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z', { category: 'incomplete' }),
      candidate('2026-10-04T09:00:00Z', '2026-10-04T13:00:00Z'),
    ])))

    const [incomplete, favorable] = items(summary)
    expect(incomplete).toContain('Valoración incompleta: faltan datos necesarios e non se asigna categoría')
    expect(incomplete).not.toMatch(/Desfavorable|limitante/)
    expect(favorable).not.toContain('limitante')
  })

  it('states that no window is favorable while still listing every candidate', () => {
    const summary = mountSummary(evaluated(ready([
      candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z', { category: 'unfavorable', limitingCondition: limit('wind', 'unfavorable') }),
      candidate('2026-10-04T09:00:00Z', '2026-10-04T13:00:00Z', { category: 'incomplete' }),
    ])))

    expect(status(summary)).toBe('Ningunha xanela candidata ten unha valoración favorable; amósanse todas coa súa categoría.')
    expect(items(summary)).toHaveLength(2)
  })

  it('names the end date of a window that crosses local midnight', () => {
    const summary = mountSummary(evaluated(ready([candidate('2026-07-10T20:00:00Z', '2026-07-11T00:00:00Z')])))

    expect(items(summary)[0]).toBe('venres, 10/7/2026, 22:00 (UTC+02:00) – sábado, 11/7/2026, 02:00 (UTC+02:00) Favorable')
  })

  it('distinguishes windows starting at the repeated autumn hour by their offsets', () => {
    const summary = mountSummary(evaluated(ready([
      candidate('2026-10-25T00:00:00Z', '2026-10-25T04:00:00Z'),
      candidate('2026-10-25T01:00:00Z', '2026-10-25T05:00:00Z'),
    ])))

    expect(items(summary).map((item) => item.slice(0, 40))).toEqual([
      'domingo, 25/10/2026, 02:00 (UTC+02:00) –',
      'domingo, 25/10/2026, 02:00 (UTC+01:00) –',
    ])
  })

  it.each([
    [{ status: 'no_forecast', reason: 'no_promoted_run' }, 'Non hai ningunha execución da predición dispoñible, polo que non se ofrecen xanelas candidatas.'],
    [{ status: 'no_forecast', reason: 'no_horizon', ...EVIDENCE, candidates: [] }, 'A predición dispoñible xa non cobre ningunha hora futura, polo que non se ofrecen xanelas candidatas.'],
    [{ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...EVIDENCE, candidates: [] }, 'O horizonte da predición dispoñible non cobre a duración completa da ruta, polo que non se ofrecen xanelas candidatas.'],
  ] as const)('explains a no-candidate outcome without results or retry', (outcome, message) => {
    const summary = mountSummary(evaluated(outcome as RouteEvaluationOutcome))

    expect(status(summary)).toBe(message)
    expect(summary.find('ol').exists()).toBe(false)
    expect(summary.find('button').exists()).toBe(false)
  })

  it('accepts the 12-hour boundary as an evaluated duration', () => {
    const summary = mountSummary(evaluated(ready([candidate('2026-10-04T08:00:00Z', '2026-10-04T20:00:00Z')]), 12), 'gl', 720)

    expect(summary.findAll('dd').map((value) => value.text())).toEqual(['12 h', '12 h'])
    expect(items(summary)).toHaveLength(1)
  })

  it.each([
    ['gl', 'A valoración só cobre rutas de ata 12 h redondeadas; esta ruta non se valora nin se substitúe por unha xanela máis curta.'],
    ['es', 'La valoración solo cubre rutas de hasta 12 h redondeadas; esta ruta no se valora ni se sustituye por una ventana más corta.'],
  ] as const)('explains the %s unsupported duration with both durations and no window', (locale, message) => {
    const summary = mountSummary(evaluated({ status: 'unsupported_duration', maximumDurationHours: 12 }, 13), locale, 721)

    expect(status(summary)).toBe(message)
    expect(summary.findAll('dd').map((value) => value.text())).toEqual(['12 h 1 min', '13 h'])
    expect(summary.find('ol').exists()).toBe(false)
    expect(summary.find('button').exists()).toBe(false)
  })

  it.each([
    ['temporary failure', evaluated({ status: 'temporary_failure' }), 'Non foi posible valorar a predición neste momento. Téntao de novo.'],
    ['invalid evaluation', { kind: 'invalid' } as const, 'Non foi posible amosar a valoración. Téntao de novo.'],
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

    expect(status(summary)).toBe('Consultando a valoración meteorolóxica.')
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
      'domingo, 4/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00) Mixta. Condición limitante principal: viento',
      'domingo, 4/10/2026, 11:00 (UTC+02:00) – 15:00 (UTC+02:00) Valoración incompleta: faltan datos necesarios y no se asigna categoría',
    ])
    expect(summary.findAll('dt').map((term) => term.text())).toEqual([
      'Duración prevista', 'Duración valorada (redondeada a la hora superior)',
    ])
    expect(status(summary)).toBe('Ninguna ventana candidata tiene una valoración favorable; se muestran todas con su categoría.')
  })

  describe('day selection', () => {
    const MONDAY_MORNING = candidate('2026-10-05T07:00:00Z', '2026-10-05T11:00:00Z')
    const MONDAY_NOON = candidate('2026-10-05T10:00:00Z', '2026-10-05T14:00:00Z', { category: 'incomplete' })
    const SUNDAY = candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z', {
      category: 'unfavorable', limitingCondition: limit('wind', 'unfavorable'),
    })
    // Thursday after a gap of two days without candidates.
    const THURSDAY = candidate('2026-10-08T08:00:00Z', '2026-10-08T12:00:00Z')

    it('labels a native selector with only the available days and shows the first day initially', () => {
      const summary = mountSummary(evaluated(ready([THURSDAY, MONDAY_NOON, SUNDAY, MONDAY_MORNING])))

      expect(summary.get('label').text()).toBe('Día')
      expect(summary.get('label').attributes('for')).toBe(daySelect(summary).attributes('id'))
      expect(daySelect(summary).findAll('option').map((option) => [option.attributes('value'), option.text()])).toEqual([
        ['2026-10-04', 'domingo, 4/10/2026'],
        ['2026-10-05', 'luns, 5/10/2026'],
        ['2026-10-08', 'xoves, 8/10/2026'],
      ])
      expect((daySelect(summary).element as HTMLSelectElement).value).toBe('2026-10-04')
      expect(items(summary)).toEqual([
        'domingo, 4/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00) Desfavorable. Condición limitante principal: vento',
      ])
      expect(dayStatus(summary)).toBe('')
      expect(document.activeElement).toBe(document.body)
    })

    it('shows the selector even when only one day is available', () => {
      const summary = mountSummary(evaluated(ready([MONDAY_MORNING, MONDAY_NOON])))

      expect(daySelect(summary).findAll('option').map((option) => option.text())).toEqual(['luns, 5/10/2026'])
      expect(items(summary)).toHaveLength(2)
    })

    it('heads the shown windows with their day and marks each category by shape as well as text', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY, MONDAY_MORNING, MONDAY_NOON])))

      expect(summary.get('h3').text()).toBe('domingo, 4/10/2026')
      await chooseDay(summary, '2026-10-05')

      expect(summary.get('h3').text()).toBe('luns, 5/10/2026')
      expect(summary.findAll('ol > li > p svg').map((shape) => shape.attributes('data-shape'))).toEqual(['circle', 'dashed-outline'])
    })

    it('shows no day heading without candidate windows', () => {
      const summary = mountSummary(evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...EVIDENCE, candidates: [] }))

      expect(summary.find('h3').exists()).toBe(false)
    })

    it.each([
      ['gl', '2026-10-05', 'luns, 5/10/2026: 2 xanelas candidatas.', 2],
      ['gl', '2026-10-08', 'xoves, 8/10/2026: 1 xanela candidata.', 1],
      ['es', '2026-10-05', 'lunes, 5/10/2026: 2 ventanas candidatas.', 2],
      ['es', '2026-10-08', 'jueves, 8/10/2026: 1 ventana candidata.', 1],
    ] as const)('in %s, choosing %s shows its rows at once, keeps focus and announces the count', async (locale, date, announcement, count) => {
      const summary = mountSummary(evaluated(ready([SUNDAY, MONDAY_MORNING, MONDAY_NOON, THURSDAY])), locale)

      await chooseDay(summary, date)

      expect(items(summary)).toHaveLength(count)
      expect(summary.findAll('li time').map((time) => time.attributes('datetime'))[0]!.slice(0, 10)).toBe(date)
      expect(dayStatus(summary)).toBe(announcement)
      expect(document.activeElement).toBe(daySelect(summary).element)
      expect(summary.emitted('retry')).toBeUndefined()
    })

    it('keeps feedback about favorable windows true for the complete evaluation', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY, MONDAY_MORNING])))

      expect(items(summary)[0]).toContain('Desfavorable')
      expect(status(summary)).toBe('Valoración meteorolóxica cargada.')
    })

    it('retains a selected day that a replacement evaluation still offers, without a notice', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY, MONDAY_MORNING])))
      await chooseDay(summary, '2026-10-05')

      await summary.setProps({ view: evaluated(ready([SUNDAY, MONDAY_MORNING, MONDAY_NOON])) })

      expect((daySelect(summary).element as HTMLSelectElement).value).toBe('2026-10-05')
      expect(items(summary)).toHaveLength(2)
      expect(dayStatus(summary)).toBe('')
    })

    it.each([
      ['gl', 'O día seleccionado antes xa non ten xanelas candidatas. domingo, 4/10/2026: 1 xanela candidata.'],
      ['es', 'El día seleccionado antes ya no tiene ventanas candidatas. domingo, 4/10/2026: 1 ventana candidata.'],
    ] as const)('in %s, falls back to the first day and explains a disappeared selection', async (locale, announcement) => {
      const summary = mountSummary(evaluated(ready([SUNDAY, THURSDAY])), locale)
      await chooseDay(summary, '2026-10-08')

      await summary.setProps({ view: evaluated(ready([SUNDAY, MONDAY_MORNING])) })

      expect((daySelect(summary).element as HTMLSelectElement).value).toBe('2026-10-04')
      expect(items(summary)).toHaveLength(1)
      expect(dayStatus(summary)).toBe(announcement)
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

      expect(summary.find('select').exists()).toBe(false)
      expect(summary.find('li').exists()).toBe(false)
      expect(dayStatus(summary)).toBe('')

      await summary.setProps({ view: evaluated(ready([SUNDAY, MONDAY_NOON])) })

      expect((daySelect(summary).element as HTMLSelectElement).value).toBe('2026-10-05')
      expect(items(summary)[0]).toContain('Valoración incompleta')
      expect(dayStatus(summary)).toBe('')
    })

    it('gives the first ready evaluation after loading no disappearance notice', async () => {
      const summary = mountSummary({ kind: 'loading', retrying: false })

      await summary.setProps({ view: evaluated(ready([MONDAY_MORNING, THURSDAY])) })

      expect((daySelect(summary).element as HTMLSelectElement).value).toBe('2026-10-05')
      expect(dayStatus(summary)).toBe('')
      expect(document.activeElement).toBe(document.body)
    })
  })
  describe('candidate conditions', () => {
    const SUNDAY_MIXED = candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z', {
      category: 'mixed', limitingCondition: limit('wind', 'mixed'),
    })
    const SUNDAY_LATER = candidate('2026-10-04T09:00:00Z', '2026-10-04T13:00:00Z')
    const MONDAY = candidate('2026-10-05T08:00:00Z', '2026-10-05T12:00:00Z')

    it.each([
      ['gl', 'Ver condicións da xanela domingo, 4/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00)'],
      ['es', 'Ver condiciones de la ventana domingo, 4/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00)'],
    ] as const)('gives each %s row a closed disclosure named after its window, keeping the category outside', (locale, name) => {
      const summary = mountSummary(evaluated(ready([SUNDAY_MIXED, SUNDAY_LATER])), locale)

      expect(disclosures(summary).map((details) => details.open)).toEqual([false, false])
      expect(summary.findAll('ol > li > details > summary')[0]!.attributes('aria-label')).toBe(name)
      expect(items(summary)[0]).toContain('Mixta. Condición limitante principal:')
    })

    it('keeps several disclosures open at once without a request or retry', () => {
      const fetchSpy = vi.fn()
      vi.stubGlobal('fetch', fetchSpy)
      const summary = mountSummary(evaluated(ready([SUNDAY_MIXED, SUNDAY_LATER])))

      openDisclosure(summary, 0)
      openDisclosure(summary, 1)

      expect(disclosures(summary).map((details) => details.open)).toEqual([true, true])
      expect(fetchSpy).not.toHaveBeenCalled()
      expect(summary.emitted('retry')).toBeUndefined()
      vi.unstubAllGlobals()
    })

    it('closes every disclosure when the day changes, also when returning to the earlier day', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY_MIXED, MONDAY])))
      openDisclosure(summary, 0)

      await chooseDay(summary, '2026-10-05')
      expect(disclosures(summary).map((details) => details.open)).toEqual([false])
      openDisclosure(summary, 0)
      await chooseDay(summary, '2026-10-04')

      expect(disclosures(summary).map((details) => details.open)).toEqual([false])
      expect(document.activeElement).toBe(daySelect(summary).element)
    })

    it('closes every disclosure for a replacement evaluation with the same starts and day', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY_MIXED, SUNDAY_LATER])))
      openDisclosure(summary, 1)

      await summary.setProps({ view: evaluated(ready([SUNDAY_MIXED, SUNDAY_LATER])) })

      expect(disclosures(summary).map((details) => details.open)).toEqual([false, false])
    })

    it('keeps open disclosures when the unchanged evaluation renders again', async () => {
      const view = evaluated(ready([SUNDAY_MIXED, SUNDAY_LATER]))
      const summary = mountSummary(view)
      openDisclosure(summary, 1)

      await summary.setProps({ view, locale: 'es' })

      expect(disclosures(summary).map((details) => details.open)).toEqual([false, true])
    })

    it('shows no stale evidence while loading and starts the next evaluation closed', async () => {
      const summary = mountSummary(evaluated(ready([SUNDAY_MIXED])))
      openDisclosure(summary, 0)

      await summary.setProps({ view: { kind: 'loading', retrying: false } })
      expect(summary.find('details').exists()).toBe(false)
      await summary.setProps({ view: evaluated(ready([SUNDAY_MIXED])) })

      expect(disclosures(summary).map((details) => details.open)).toEqual([false])
    })
  })
})
