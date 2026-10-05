import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import RouteDetail from '../app/routeexperience/RouteDetail.vue'
import type { DateRecognition } from '../app/routeexperience/navigation-query'
import { getRouteEvaluation } from '../generated'
import type { CandidateWindow, ConditionIndicator, RouteDetail as PublicRoute } from '../generated/types.gen'

vi.mock('../generated', () => ({
  getRouteEvaluation: vi.fn(),
}))

const mockedGetRouteEvaluation = vi.mocked(getRouteEvaluation)

type EvaluationResult = Awaited<ReturnType<typeof getRouteEvaluation>>

const ROUTE_ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'
const TOKEN = 'A'.repeat(42) + '_'

function deferredRequests() {
  const settlements: Array<(result: EvaluationResult) => void> = []
  mockedGetRouteEvaluation.mockImplementation(() => new Promise<EvaluationResult>((resolve) => {
    settlements.push(resolve)
  }) as ReturnType<typeof getRouteEvaluation>)
  return settlements
}

function route(): PublicRoute {
  return {
    id: ROUTE_ID,
    name: { gl: 'Fervenza do Toxa', es: 'Cascada del Toxa' },
    shortDescription: { gl: 'Camiño entre carballos.', es: 'Camino entre robles.' },
    distanceMeters: 12345,
    ascentMeters: 846,
    intendedDurationMinutes: 220,
    rights: { author: 'A', source: 'S', rightsBasis: 'license', publicAttribution: 'CC BY 4.0' },
    accessReviewedOn: '2026-09-05',
    evaluationPoints: [{ order: 1, latitude: 42.69, longitude: -8.21 }],
    track: { type: 'LineString', coordinates: [[-8.21, 42.69], [-8.2, 42.7]] },
  }
}

function indicator(name: ConditionIndicator['indicator']): ConditionIndicator {
  return { indicator: name, category: 'favorable', worstKnown: 'favorable', absences: [] }
}

function candidate(start: string, end: string): CandidateWindow {
  return {
    start,
    end,
    category: 'favorable',
    indicators: [indicator('precipitation'), indicator('wind'), indicator('temperature'), indicator('daylight')],
    snowAbsences: [],
    snowReadings: [],
    warnings: [],
  }
}

const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-04T00:00:00Z', runAgeSeconds: 3600, warnings: [] }
const EVIDENCE = { policyVersion: 'hiking-2026-09', forecast: RUN, points: [] }
const FIRST_DAY = candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z')
// 22:00 UTC on 4 October is midnight of 5 October in Europe/Madrid.
const SECOND_DAY = candidate('2026-10-04T22:00:00Z', '2026-10-05T02:00:00Z')
const READY = { status: 'ready', ...EVIDENCE, candidates: [FIRST_DAY, SECOND_DAY] }
const NO_HORIZON = { status: 'no_forecast', reason: 'no_horizon', ...EVIDENCE, candidates: [] }

function evaluated(evaluation: unknown = READY, consultedAt = '2026-10-04T07:12:00Z'): EvaluationResult {
  const body = { route: route(), publicationToken: TOKEN, consultedAt, evaluationDurationHours: 4, evaluation }
  return { data: body, error: undefined, response: new Response(null, { status: 200 }) } as EvaluationResult
}

const text = {
  gl: {
    invalidFirstDay: 'O día indicado na ligazón non é válido; amósase o primeiro día dispoñible.',
    invalidNoDays: 'O día indicado na ligazón non é válido.',
    unavailableFirstDay: 'O día indicado na ligazón non ten xanelas candidatas; amósase o primeiro día dispoñible.',
    unavailableNoDays: 'Non se pode amosar o día indicado na ligazón porque non hai xanelas candidatas.',
    firstDayShown: 'domingo, 4/10/2026: 1 xanela candidata.',
  },
  es: {
    invalidFirstDay: 'El día indicado en el enlace no es válido; se muestra el primer día disponible.',
    invalidNoDays: 'El día indicado en el enlace no es válido.',
    unavailableFirstDay: 'El día indicado en el enlace no tiene ventanas candidatas; se muestra el primer día disponible.',
    unavailableNoDays: 'No se puede mostrar el día indicado en el enlace porque no hay ventanas candidatas.',
  },
} as const

let wrapper: VueWrapper | undefined

function mountDetail(linkedDate: DateRecognition, locale: 'gl' | 'es' = 'gl') {
  const settlements = deferredRequests()
  wrapper = mount(RouteDetail, {
    props: { locale, routeId: ROUTE_ID, initial: { route: route(), publicationToken: TOKEN }, linkedDate },
    attachTo: document.body,
  })
  return { detail: wrapper, settlements }
}

function summary(detail: VueWrapper) {
  return detail.get('section[aria-labelledby="route-evaluation-title"]')
}

function selectedDay(detail: VueWrapper) {
  return (summary(detail).get('select').element as HTMLSelectElement).value
}

function dayStatus(detail: VueWrapper) {
  return summary(detail).get('[data-day-status]').text()
}

function days(detail: VueWrapper) {
  return (detail.emitted('day') ?? []).map(([date]) => date)
}

async function refresh(detail: VueWrapper) {
  await detail.get('section[aria-labelledby="route-forecast-context-title"] button').trigger('click')
}

beforeEach(() => {
  mockedGetRouteEvaluation.mockReset()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

describe('RouteDetail linked day', () => {
  it('selects a linked Europe/Madrid day once the evaluation has it, without an explanation', async () => {
    const { detail, settlements } = mountDetail({ date: '2026-10-05', rejected: false })
    settlements[0]!(evaluated())
    await flushPromises()

    expect(selectedDay(detail)).toBe('2026-10-05')
    expect(dayStatus(detail)).toBe('')
    expect(days(detail)).toEqual(['2026-10-05'])
  })

  it('reports the first available day as the shown day without a link', async () => {
    const { detail, settlements } = mountDetail({ date: undefined, rejected: false })
    settlements[0]!(evaluated())
    await flushPromises()

    expect(selectedDay(detail)).toBe('2026-10-04')
    expect(dayStatus(detail)).toBe('')
    expect(days(detail)).toEqual(['2026-10-04'])
  })

  it('reports no day before the evaluation is recognized', async () => {
    const { detail } = mountDetail({ date: '2026-10-05', rejected: false })
    await flushPromises()

    expect(days(detail)).toEqual([])
  })

  it.each(['gl', 'es'] as const)('explains an expired %s linked day and shows the first available day', async (locale) => {
    const { detail, settlements } = mountDetail({ date: '2026-10-01', rejected: false }, locale)
    settlements[0]!(evaluated())
    await flushPromises()

    expect(selectedDay(detail)).toBe('2026-10-04')
    expect(dayStatus(detail)).toContain(text[locale].unavailableFirstDay)
    expect(days(detail)).toEqual(['2026-10-04'])
  })

  it.each(['gl', 'es'] as const)('explains a malformed %s linked day and shows the first available day', async (locale) => {
    const { detail, settlements } = mountDetail({ date: undefined, rejected: true }, locale)
    settlements[0]!(evaluated())
    await flushPromises()

    expect(selectedDay(detail)).toBe('2026-10-04')
    expect(dayStatus(detail)).toContain(text[locale].invalidFirstDay)
    expect(days(detail)).toEqual(['2026-10-04'])
  })

  it('appends the shown day to the Galician fallback explanation', async () => {
    const { detail, settlements } = mountDetail({ date: '2026-10-01', rejected: false })
    settlements[0]!(evaluated())
    await flushPromises()

    expect(dayStatus(detail)).toBe(`${text.gl.unavailableFirstDay} ${text.gl.firstDayShown}`)
  })

  it.each(['gl', 'es'] as const)('keeps a valid %s linked day without candidates and explains it', async (locale) => {
    const { detail, settlements } = mountDetail({ date: '2026-10-05', rejected: false }, locale)
    settlements[0]!(evaluated(NO_HORIZON))
    await flushPromises()

    expect(summary(detail).find('select').exists()).toBe(false)
    expect(dayStatus(detail)).toBe(text[locale].unavailableNoDays)
    expect(days(detail)).toEqual(['2026-10-05'])
  })

  it.each(['gl', 'es'] as const)('drops a malformed %s linked day without candidates and announces it', async (locale) => {
    const { detail, settlements } = mountDetail({ date: undefined, rejected: true }, locale)
    settlements[0]!(evaluated(NO_HORIZON))
    await flushPromises()

    expect(dayStatus(detail)).toBe(text[locale].invalidNoDays)
    expect(days(detail)).toEqual([undefined])
  })

  it('recovers the retained linked day when a later refresh of the same route has it', async () => {
    const { detail, settlements } = mountDetail({ date: '2026-10-05', rejected: false })
    settlements[0]!(evaluated(NO_HORIZON))
    await flushPromises()

    await refresh(detail)
    settlements[1]!(evaluated(READY, '2026-10-04T08:30:00Z'))
    await flushPromises()

    expect(selectedDay(detail)).toBe('2026-10-05')
    expect(days(detail)).toEqual(['2026-10-05'])
  })

  it('waits through a temporary failure and applies the linked day after the retry', async () => {
    const { detail, settlements } = mountDetail({ date: '2026-10-05', rejected: false })
    settlements[0]!(evaluated({ status: 'temporary_failure' }))
    await flushPromises()

    expect(dayStatus(detail)).toBe('')
    expect(days(detail)).toEqual([])

    await summary(detail).get('button').trigger('click')
    settlements[1]!(evaluated())
    await flushPromises()

    expect(selectedDay(detail)).toBe('2026-10-05')
    expect(days(detail)).toEqual(['2026-10-05'])
  })
})

describe('RouteDetail day changes', () => {
  it('reports a chosen day without another consultation', async () => {
    const { detail, settlements } = mountDetail({ date: undefined, rejected: false })
    settlements[0]!(evaluated())
    await flushPromises()

    await summary(detail).get('select').setValue('2026-10-05')
    await flushPromises()

    expect(days(detail)).toEqual(['2026-10-04', '2026-10-05'])
    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(1)
  })

  it.each(['gl', 'es'] as const)('explains a retained %s day when refresh removes every candidate and recovers it later', async (locale) => {
    const { detail, settlements } = mountDetail({ date: '2026-10-05', rejected: false }, locale)
    settlements[0]!(evaluated())
    await flushPromises()

    await refresh(detail)
    await flushPromises()
    expect(selectedDay(detail)).toBe('2026-10-05')
    expect(dayStatus(detail)).toBe('')

    settlements[1]!(evaluated(NO_HORIZON, '2026-10-04T08:30:00Z'))
    await flushPromises()
    expect(summary(detail).find('select').exists()).toBe(false)
    expect(dayStatus(detail)).toBe(text[locale].unavailableNoDays)
    expect(days(detail)).toEqual(['2026-10-05'])

    await refresh(detail)
    settlements[2]!(evaluated({ status: 'temporary_failure' }))
    await flushPromises()
    expect(dayStatus(detail)).toBe(text[locale].unavailableNoDays)
    expect(days(detail)).toEqual(['2026-10-05'])

    await refresh(detail)
    settlements[3]!(evaluated(READY, '2026-10-04T09:30:00Z'))
    await flushPromises()
    expect(selectedDay(detail)).toBe('2026-10-05')
    expect(dayStatus(detail)).toBe('')
    expect(days(detail)).toEqual(['2026-10-05'])
  })

  it('keeps the shown day while a refresh is pending and reports the reconciled day on success', async () => {
    const { detail, settlements } = mountDetail({ date: '2026-10-05', rejected: false })
    settlements[0]!(evaluated())
    await flushPromises()

    await refresh(detail)
    await flushPromises()
    expect(days(detail)).toEqual(['2026-10-05'])

    settlements[1]!(evaluated({ ...READY, candidates: [FIRST_DAY] }, '2026-10-04T08:30:00Z'))
    await flushPromises()

    expect(selectedDay(detail)).toBe('2026-10-04')
    expect(days(detail)).toEqual(['2026-10-05', '2026-10-04'])
  })
})
