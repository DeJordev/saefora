import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import RouteDetail from '../app/routeexperience/RouteDetail.vue'
import { getRouteEvaluation } from '../generated'
import type { CandidateWindow, ConditionIndicator, RouteDetail as PublicRoute } from '../generated/types.gen'

vi.mock('../generated', () => ({
  getRouteEvaluation: vi.fn(),
}))

const mockedGetRouteEvaluation = vi.mocked(getRouteEvaluation)

type EvaluationResult = Awaited<ReturnType<typeof getRouteEvaluation>>

const ROUTE_ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'
const OTHER_ID = '7e9d1c3b-5a2f-4e6d-8c0b-1a3f5e7d9b22'
const TOKEN = 'A'.repeat(42) + '_'

const APPLIED = 'Esta valoración aplicou a política hiking-v1.'
const DOCUMENTED = 'Esta consulta non ten dispoñible ningunha política de valoración aplicada. Descríbese a política documentada hiking-v1, sen afirmar que se usase nesta consulta.'
const UNKNOWN = 'Esta valoración aplicou a política hiking-v9. Os seus criterios non están dispoñibles nesta páxina.'
const NO_RUN = 'Esta consulta non ten ningunha execución da predición.'

// Each call returns a promise the test settles explicitly.
function deferredRequests() {
  const settlements: Array<(result: EvaluationResult) => void> = []
  mockedGetRouteEvaluation.mockImplementation(() => new Promise<EvaluationResult>((resolve) => {
    settlements.push(resolve)
  }) as ReturnType<typeof getRouteEvaluation>)
  return settlements
}

function route(overrides: Partial<PublicRoute> = {}): PublicRoute {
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
    ...overrides,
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
const NEW_RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-04T06:00:00Z', runAgeSeconds: 16_200, warnings: [] }
const READY = {
  status: 'ready', policyVersion: 'hiking-v1', forecast: RUN, points: [],
  candidates: [candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z'), candidate('2026-10-05T08:00:00Z', '2026-10-05T12:00:00Z')],
}

function response(overrides: Record<string, unknown> = {}) {
  return {
    route: route(),
    publicationToken: TOKEN,
    consultedAt: '2026-10-04T07:12:00Z',
    evaluationDurationHours: 4,
    evaluation: READY,
    ...overrides,
  }
}

function success(body: unknown): EvaluationResult {
  return { data: body, error: undefined, response: new Response(null, { status: 200 }) } as EvaluationResult
}

function failure(status: number): EvaluationResult {
  return {
    data: undefined,
    error: { code: 'error', message: 'internal detail' },
    response: new Response(null, { status }),
  } as unknown as EvaluationResult
}

const STATIC = { route: route(), publicationToken: TOKEN }

let wrapper: VueWrapper | undefined

function mountDetail(props: { routeId: string, initial?: typeof STATIC } = { routeId: ROUTE_ID, initial: STATIC }) {
  wrapper = mount(RouteDetail, { props: { locale: 'gl', ...props }, attachTo: document.body })
  return wrapper
}

// The detail's own methodology disclosure, a direct child of the article.
function methodology(detail: VueWrapper) {
  return detail.find('article > details')
}

function methodologyElement(detail: VueWrapper) {
  return methodology(detail).element as HTMLDetailsElement
}

function methodologySummary(detail: VueWrapper) {
  return methodology(detail).get('summary').element as HTMLElement
}

function identity(detail: VueWrapper) {
  return methodology(detail).get('p').text()
}

// Relative order of forecast sections and their methodology disclosure.
function order(detail: VueWrapper) {
  return detail.findAll('article > section[aria-labelledby^="route-"], article > details')
    .map((element) => element.attributes('aria-labelledby') ?? element.element.tagName.toLowerCase())
}

function refreshControl(detail: VueWrapper) {
  return detail.get('section[aria-labelledby="route-forecast-context-title"] button')
}

// Opens the methodology by activating its summary as a person does.
async function openMethodology(detail: VueWrapper) {
  methodologySummary(detail).focus()
  methodologySummary(detail).click()
  await flushPromises()
}

async function opened(first: EvaluationResult = success(response())) {
  const settlements = deferredRequests()
  const detail = mountDetail()
  settlements[0]!(first)
  await flushPromises()
  return { detail, settlements }
}

async function refresh(detail: VueWrapper) {
  ;(refreshControl(detail).element as HTMLButtonElement).focus()
  await refreshControl(detail).trigger('click')
}

beforeEach(() => {
  mockedGetRouteEvaluation.mockReset()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

describe('RouteDetail methodology', () => {
  it('explains the documented policy beside static facts before the opening consultation settles', async () => {
    deferredRequests()
    const detail = mountDetail()
    await flushPromises()

    expect(order(detail)).toEqual(['route-evaluation-title', 'details'])
    expect(methodologyElement(detail).open).toBe(false)
    expect(identity(detail)).toBe(DOCUMENTED)
    expect(methodology(detail).text()).toContain(NO_RUN)
  })

  it('follows the forecast context and explains the applied policy and shown run', async () => {
    const { detail } = await opened()

    expect(order(detail)).toEqual(['route-evaluation-title', 'route-forecast-context-title', 'details'])
    expect(methodologyElement(detail).open).toBe(false)
    expect(identity(detail)).toBe(APPLIED)
    expect(methodology(detail).get('time').attributes('datetime')).toBe('2026-10-04T00:00:00Z')
    expect(methodology(detail).find('table').exists()).toBe(true)
  })

  it('opens without a request and keeps focus on its summary', async () => {
    const { detail } = await opened()

    await openMethodology(detail)

    expect(methodologyElement(detail).open).toBe(true)
    expect(document.activeElement).toBe(methodologySummary(detail))
    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(1)
  })

  it('stays open when another candidate day is selected', async () => {
    const { detail } = await opened()
    await openMethodology(detail)

    await detail.get('section[aria-labelledby="route-evaluation-title"] select').setValue('2026-10-05')

    expect(methodologyElement(detail).open).toBe(true)
  })

  it('keeps the shown explanation and expansion while a refresh is pending and after it fails', async () => {
    const { detail, settlements } = await opened()
    await refresh(detail)
    await openMethodology(detail)

    expect(methodologyElement(detail).open).toBe(true)
    expect(identity(detail)).toBe(APPLIED)

    settlements[1]!(failure(503))
    await flushPromises()

    expect(methodologyElement(detail).open).toBe(true)
    expect(identity(detail)).toBe(APPLIED)
    expect(methodology(detail).get('time').attributes('datetime')).toBe('2026-10-04T00:00:00Z')
    expect(document.activeElement).toBe(methodologySummary(detail))
  })

  it.each([
    ['a new run', response({ consultedAt: '2026-10-04T08:30:00Z', evaluation: { ...READY, forecast: NEW_RUN } })],
    ['an identical answer', response()],
  ])('closes for a successful refresh with %s without moving focus', async (_, body) => {
    const { detail, settlements } = await opened()
    await refresh(detail)
    await openMethodology(detail)
    const focused = methodologySummary(detail)

    settlements[1]!(success(body))
    await flushPromises()

    expect(methodologyElement(detail).open).toBe(false)
    expect(methodologySummary(detail)).toBe(focused)
    expect(document.activeElement).toBe(focused)
    expect(methodology(detail).get('time').attributes('datetime')).toBe(body.evaluation.forecast.referenceTime)
  })

  it('closes when the opening evaluation is accepted after it was opened during loading', async () => {
    const settlements = deferredRequests()
    const detail = mountDetail()
    await flushPromises()
    await openMethodology(detail)

    settlements[0]!(success(response()))
    await flushPromises()

    expect(methodologyElement(detail).open).toBe(false)
    expect(identity(detail)).toBe(APPLIED)
  })

  it.each([
    ['a malformed evaluation', response({ evaluation: { ...READY, policyVersion: '' } })],
    ['a temporary failure', response({ evaluation: { status: 'temporary_failure' } })],
    ['no promoted run', response({ evaluation: { status: 'no_forecast', reason: 'no_promoted_run' } })],
    ['an unsupported duration', response({
      route: route({ intendedDurationMinutes: 721 }),
      evaluationDurationHours: 13,
      evaluation: { status: 'unsupported_duration', maximumDurationHours: 12 },
    })],
  ])('describes the documented policy without a run for %s', async (_, body) => {
    const { detail } = await opened(success(body))

    expect(methodologyElement(detail).open).toBe(false)
    expect(identity(detail)).toBe(DOCUMENTED)
    expect(methodology(detail).text()).toContain(NO_RUN)
    expect(methodology(detail).find('time').exists()).toBe(false)
  })

  it('withholds hiking-v1 criteria from an unknown applied version', async () => {
    const { detail } = await opened(success(response({ evaluation: { ...READY, policyVersion: 'hiking-v9' } })))

    expect(identity(detail)).toBe(UNKNOWN)
    expect(methodology(detail).find('table').exists()).toBe(false)
    expect(methodology(detail).text()).not.toContain('hiking-v1')
  })

  it('removes the explanation with the route facts', async () => {
    const { detail, settlements } = await opened()
    await openMethodology(detail)
    await refresh(detail)

    settlements[1]!(failure(404))
    await flushPromises()

    expect(methodology(detail).exists()).toBe(false)
  })

  it('starts closed for another route and after a remount', async () => {
    const { detail, settlements } = await opened()
    await openMethodology(detail)

    await detail.setProps({ routeId: OTHER_ID, initial: { route: route({ id: OTHER_ID }), publicationToken: TOKEN } })
    await flushPromises()

    expect(settlements).toHaveLength(2)
    expect(methodologyElement(detail).open).toBe(false)
    expect(identity(detail)).toBe(DOCUMENTED)

    detail.unmount()
    const remounted = (await opened()).detail
    expect(methodologyElement(remounted).open).toBe(false)
  })
})
