import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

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
const NEW_TOKEN = 'C'.repeat(42) + '-'

const LOADED = 'Ruta cargada.'
const REPLACED = 'Amósase a versión actual da ruta, que pode diferir da que estaba en pantalla.'
const ROUTE_LOADING = 'Cargando a ruta.'
const ROUTE_ERROR = 'Non puidemos cargar a ruta. Téntao de novo.'
const UNAVAILABLE = 'Esta ruta non está dispoñible.'
const EVALUATION_LOADING = 'Consultando a predición.'
const EVALUATION_LOADED = 'Valoración lista.'
const TEMPORARY_FAILURE = 'Non puidemos valorar a predición agora. Téntao de novo.'
const INVALID = 'Non puidemos amosar a valoración. Téntao de novo.'

// Each call returns a promise the test settles explicitly.
function deferredRequests() {
  const settlements: Array<(result: EvaluationResult) => void> = []
  const rejections: Array<(reason: unknown) => void> = []
  mockedGetRouteEvaluation.mockImplementation(() => new Promise<EvaluationResult>((resolve, reject) => {
    settlements.push(resolve)
    rejections.push(reject)
  }) as ReturnType<typeof getRouteEvaluation>)
  return { settlements, rejections }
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

const READY = {
  status: 'ready',
  policyVersion: 'hiking-2026-09',
  forecast: { model: 'WRF', grid: '1km', referenceTime: '2026-10-04T00:00:00Z', runAgeSeconds: 3600, warnings: [] },
  points: [],
  candidates: [candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z')],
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

function mountDetail(props: { routeId: string, initial?: typeof STATIC, locale?: 'gl' | 'es' }) {
  wrapper = mount(RouteDetail, { props: { locale: 'gl', ...props }, attachTo: document.body })
  return wrapper
}

function routeStatus(detail: VueWrapper) {
  return detail.get('article > [role="status"]').text()
}

function summary(detail: VueWrapper) {
  return detail.find('section')
}

function summaryStatus(detail: VueWrapper) {
  return summary(detail).get('[role="status"]').text()
}

function evaluationRetry(detail: VueWrapper) {
  return summary(detail).get('button')
}

beforeEach(() => {
  mockedGetRouteEvaluation.mockReset()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

describe('RouteDetail evaluation opening', () => {
  it('keeps facts and offers evaluation retry for a no-run response carrying candidates', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ routeId: ROUTE_ID, initial: STATIC })

    settlements[0]!(success(response({ evaluation: {
      status: 'no_forecast', reason: 'no_promoted_run', candidates: READY.candidates,
    } })))
    await flushPromises()

    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(summaryStatus(detail)).toBe(INVALID)
    expect(summary(detail).find('li').exists()).toBe(false)
    expect(evaluationRetry(detail).text()).toBe('Reintentar')
  })

  it('keeps static facts while one consultation loads the evaluation, without moving focus', async () => {
    deferredRequests()

    const detail = mountDetail({ routeId: ROUTE_ID, initial: STATIC })
    await flushPromises()

    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(1)
    expect(mockedGetRouteEvaluation.mock.calls[0]![0]!.path).toEqual({ routeId: ROUTE_ID })
    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(routeStatus(detail)).toBe(LOADED)
    expect(summaryStatus(detail)).toBe(EVALUATION_LOADING)
    expect(document.activeElement).toBe(document.body)
  })

  it('shows facts and candidates from a shell consultation without a replacement notice', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ routeId: ROUTE_ID })
    expect(summary(detail).exists()).toBe(false)

    settlements[0]!(success(response()))
    await flushPromises()

    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(routeStatus(detail)).toBe(LOADED)
    expect(summaryStatus(detail)).toBe(EVALUATION_LOADED)
    expect(summary(detail).findAll('ol > li')).toHaveLength(1)
    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(1)
  })

  it('replaces static facts, token and evaluation together and announces the changed publication', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ routeId: ROUTE_ID, initial: STATIC })
    const replacement = { route: route({ name: { gl: 'Fervenza nova' } }), publicationToken: NEW_TOKEN }

    settlements[0]!(success(response(replacement)))
    await flushPromises()

    expect(detail.get('h1').text()).toBe('Fervenza nova')
    expect(routeStatus(detail)).toBe(REPLACED)
    expect(detail.get('article > [role="status"]').classes()).not.toContain('visually-hidden')
    expect(summaryStatus(detail)).toBe(EVALUATION_LOADED)
    expect(detail.emitted('shown')).toEqual([[replacement]])
    expect(detail.text()).not.toContain(NEW_TOKEN)
  })

  it('takes the response facts without a notice when the token is unchanged', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ routeId: ROUTE_ID, initial: STATIC })

    settlements[0]!(success(response({ route: route({ shortDescription: { gl: 'Texto actual.' } }) })))
    await flushPromises()

    expect(detail.get('[data-description]').text()).toBe('Texto actual.')
    expect(routeStatus(detail)).toBe(LOADED)
  })

  it.each([
    ['404', failure(404), UNAVAILABLE],
    ['400', failure(400), UNAVAILABLE],
    ['503', failure(503), ROUTE_ERROR],
    ['an invalid publication', success(response({ publicationToken: 'short' })), ROUTE_ERROR],
  ])('removes static facts and evaluation after %s', async (_, result, message) => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ routeId: ROUTE_ID, initial: STATIC })

    settlements[0]!(result)
    await flushPromises()

    expect(routeStatus(detail)).toBe(message)
    expect(detail.find('dl').exists()).toBe(false)
    expect(summary(detail).exists()).toBe(false)
    expect(detail.emitted('shown')).toEqual([[undefined]])
  })

  it('removes static facts after a transport rejection', async () => {
    const { rejections } = deferredRequests()
    const detail = mountDetail({ routeId: ROUTE_ID, initial: STATIC })

    rejections[0]!(new TypeError('network down'))
    await flushPromises()

    expect(routeStatus(detail)).toBe(ROUTE_ERROR)
    expect(detail.text()).not.toContain('Fervenza')
  })

  it('keeps only the response facts when its evaluation is malformed', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ routeId: ROUTE_ID, initial: STATIC })
    const malformed = { ...READY, candidates: [{ ...READY.candidates[0], category: 'stormy' }] }

    settlements[0]!(success(response({ route: route({ name: { gl: 'Nome actual' } }), evaluation: malformed })))
    await flushPromises()

    expect(detail.get('h1').text()).toBe('Nome actual')
    expect(summaryStatus(detail)).toBe(INVALID)
    expect(summary(detail).find('li').exists()).toBe(false)
    expect(evaluationRetry(detail).text()).toBe('Reintentar')
  })

  it('keeps the route facts with a temporary evaluation failure and its retry', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ routeId: ROUTE_ID })

    settlements[0]!(success(response({ evaluation: { status: 'temporary_failure' } })))
    await flushPromises()

    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(routeStatus(detail)).toBe(LOADED)
    expect(summaryStatus(detail)).toBe(TEMPORARY_FAILURE)
    expect(evaluationRetry(detail).text()).toBe('Reintentar')
    expect(document.activeElement).toBe(document.body)
  })
})

describe('RouteDetail evaluation retry', () => {
  async function temporaryFailure() {
    const requests = deferredRequests()
    const detail = mountDetail({ routeId: ROUTE_ID, initial: STATIC })
    requests.settlements[0]!(success(response({ evaluation: { status: 'temporary_failure' } })))
    await flushPromises()
    const button = evaluationRetry(detail)
    ;(button.element as HTMLButtonElement).focus()
    await button.trigger('click')
    return { detail, button, ...requests }
  }

  it('reissues one joint consultation while keeping facts and the focused control', async () => {
    const { detail, button } = await temporaryFailure()
    await button.trigger('click')

    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(2)
    expect(mockedGetRouteEvaluation.mock.calls[1]![0]!.signal).toBeInstanceOf(AbortSignal)
    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(routeStatus(detail)).toBe(LOADED)
    expect(summaryStatus(detail)).toBe(EVALUATION_LOADING)
    expect(detail.text()).not.toContain(TEMPORARY_FAILURE)
    expect(document.activeElement).toBe(evaluationRetry(detail).element)
  })

  it('focuses the evaluation heading after a successful retry that still owns focus', async () => {
    const { detail, settlements } = await temporaryFailure()

    settlements[1]!(success(response()))
    await flushPromises()

    expect(summaryStatus(detail)).toBe(EVALUATION_LOADED)
    expect(document.activeElement).toBe(summary(detail).get('h2').element)
    expect(summary(detail).get('[data-candidate-panel]').exists()).toBe(true)
  })

  it('announces a publication replaced by the retry response', async () => {
    const { detail, settlements } = await temporaryFailure()

    settlements[1]!(success(response({ route: route({ name: { gl: 'Fervenza nova' } }), publicationToken: NEW_TOKEN })))
    await flushPromises()

    expect(detail.get('h1').text()).toBe('Fervenza nova')
    expect(routeStatus(detail)).toBe(REPLACED)
    expect(detail.get('article > [role="status"]').classes()).not.toContain('visually-hidden')
  })

  it('keeps focus on the control when the evaluation fails temporarily again', async () => {
    const { detail, settlements } = await temporaryFailure()

    settlements[1]!(success(response({ evaluation: { status: 'temporary_failure' } })))
    await flushPromises()

    expect(summaryStatus(detail)).toBe(TEMPORARY_FAILURE)
    expect(document.activeElement).toBe(evaluationRetry(detail).element)
  })

  it('does not take focus back when the visitor moved away during the retry', async () => {
    const { detail, settlements } = await temporaryFailure()
    const link = detail.get('a').element as HTMLAnchorElement
    link.focus()

    settlements[1]!(success(response()))
    await flushPromises()

    expect(document.activeElement).toBe(link)
  })

  it('focuses the unavailable message when the retry finds the route withdrawn', async () => {
    const { detail, settlements } = await temporaryFailure()

    settlements[1]!(failure(404))
    await flushPromises()

    expect(routeStatus(detail)).toBe(UNAVAILABLE)
    expect(detail.text()).not.toContain('Fervenza')
    expect(document.activeElement).toBe(detail.get('article > [role="status"]').element)
  })

  it('moves focus to the route retry when the whole retry fails', async () => {
    const { detail, settlements } = await temporaryFailure()

    settlements[1]!(failure(503))
    await flushPromises()

    expect(routeStatus(detail)).toBe(ROUTE_ERROR)
    expect(summary(detail).exists()).toBe(false)
    expect(document.activeElement).toBe(detail.get('article > button').element)
  })

  it('aborts a pending retry on a route change and ignores its late success', async () => {
    const { detail, settlements } = await temporaryFailure()
    const retrySignal = mockedGetRouteEvaluation.mock.calls[1]![0]!.signal!

    await detail.setProps({ routeId: OTHER_ID, initial: undefined })
    settlements[1]!(success(response()))
    await flushPromises()

    expect(retrySignal.aborted).toBe(true)
    expect(routeStatus(detail)).toBe(ROUTE_LOADING)
    expect(detail.text()).not.toContain('Fervenza')
    expect(document.activeElement).toBe(document.body)
  })

  it('ignores a pending retry rejection after a route change', async () => {
    const { detail, rejections } = await temporaryFailure()

    await detail.setProps({ routeId: OTHER_ID, initial: undefined })
    rejections[1]!(new DOMException('aborted', 'AbortError'))
    await flushPromises()

    expect(routeStatus(detail)).toBe(ROUTE_LOADING)
  })

  it('drops stale focus work when the route changes during the post-retry render', async () => {
    const { detail, settlements } = await temporaryFailure()

    settlements[1]!(success(response()))
    await Promise.resolve()
    await Promise.resolve()
    await detail.setProps({ routeId: OTHER_ID, initial: undefined })
    await flushPromises()
    await nextTick()

    expect(routeStatus(detail)).toBe(ROUTE_LOADING)
    expect(summary(detail).exists()).toBe(false)
  })

  it('aborts a pending retry on unmount and stays inert', async () => {
    const { detail, settlements } = await temporaryFailure()
    const retrySignal = mockedGetRouteEvaluation.mock.calls[1]![0]!.signal!

    detail.unmount()
    wrapper = undefined
    settlements[1]!(success(response()))
    await flushPromises()

    expect(retrySignal.aborted).toBe(true)
  })
})

describe('RouteDetail candidate day selection', () => {
  const SUNDAY = candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z')
  const MONDAY = candidate('2026-10-05T08:00:00Z', '2026-10-05T12:00:00Z')
  const TUESDAY = candidate('2026-10-06T08:00:00Z', '2026-10-06T12:00:00Z')
  const OTHER_STATIC = { route: route({ id: OTHER_ID }), publicationToken: TOKEN }

  function readyWith(candidates: CandidateWindow[]) {
    return { ...READY, candidates }
  }

  function selectedDate(detail: VueWrapper) {
    return summary(detail).get('[data-day-pill][aria-pressed="true"]').attributes('data-day-date')
  }

  function dayStatus(detail: VueWrapper) {
    return summary(detail).get('[data-day-status]').text()
  }

  async function openWithMondaySelected() {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ routeId: ROUTE_ID, initial: STATIC })
    settlements[0]!(success(response({ evaluation: readyWith([SUNDAY, MONDAY]) })))
    await flushPromises()
    const pill = summary(detail).get('[data-day-pill][data-day-date="2026-10-05"]')
    ;(pill.element as HTMLButtonElement).focus()
    await pill.trigger('click')
    return { detail, settlements }
  }

  it('filters the shown evaluation without another consultation', async () => {
    const { detail } = await openWithMondaySelected()

    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(1)
    expect(summaryStatus(detail)).toBe(EVALUATION_LOADED)
    expect(summary(detail).findAll('li time')[0]!.attributes('datetime')).toBe('2026-10-05T08:00:00Z')
    expect(document.activeElement).toBe(summary(detail).get('[data-day-pill][data-day-date="2026-10-05"]').element)
  })

  it('keeps the selected day across a same-route replacement with a changed token and transient loading', async () => {
    const { detail, settlements } = await openWithMondaySelected()

    await detail.setProps({ initial: { route: route(), publicationToken: NEW_TOKEN } })
    expect(summary(detail).find('[data-day-selector]').exists()).toBe(false)
    expect(summary(detail).find('li').exists()).toBe(false)

    settlements[1]!(success(response({ publicationToken: NEW_TOKEN, evaluation: readyWith([SUNDAY, MONDAY, TUESDAY]) })))
    await flushPromises()

    expect(selectedDate(detail)).toBe('2026-10-05')
    expect(dayStatus(detail)).toBe('')
  })

  it('falls back to the first day when a same-route replacement no longer offers the selection', async () => {
    const { detail, settlements } = await openWithMondaySelected()

    await detail.setProps({ initial: { route: route(), publicationToken: NEW_TOKEN } })
    settlements[1]!(success(response({ publicationToken: NEW_TOKEN, evaluation: readyWith([SUNDAY, TUESDAY]) })))
    await flushPromises()

    expect(selectedDate(detail)).toBe('2026-10-04')
    expect(dayStatus(detail)).toBe(
      'O día seleccionado antes xa non ten tramos dispoñibles. domingo, 4/10/2026: 1 tramo.',
    )
  })

  it('starts a new route on its first day without carrying the previous selection', async () => {
    const { detail, settlements } = await openWithMondaySelected()

    await detail.setProps({ routeId: OTHER_ID, initial: OTHER_STATIC })
    settlements[1]!(success(response({ route: route({ id: OTHER_ID }), evaluation: readyWith([SUNDAY, MONDAY]) })))
    await flushPromises()

    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(selectedDate(detail)).toBe('2026-10-04')
    expect(dayStatus(detail)).toBe('')
  })

  it('ignores a late response for the previous route after a route change', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ routeId: ROUTE_ID, initial: STATIC })

    await detail.setProps({ routeId: OTHER_ID, initial: OTHER_STATIC })
    settlements[0]!(success(response({ evaluation: readyWith([MONDAY]) })))
    settlements[1]!(success(response({ route: route({ id: OTHER_ID }), evaluation: readyWith([SUNDAY, MONDAY]) })))
    await flushPromises()

    expect(selectedDate(detail)).toBe('2026-10-04')
    expect(dayStatus(detail)).toBe('')
  })
})

describe('RouteDetail candidate conditions', () => {
  const SUNDAY = candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z')
  const SUNDAY_LATER = candidate('2026-10-04T09:00:00Z', '2026-10-04T13:00:00Z')

  function selection(detail: VueWrapper) {
    return summary(detail).findAll('ol > li > button').map((row) => row.attributes('aria-pressed') === 'true')
  }

  async function selectLater() {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ routeId: ROUTE_ID, initial: STATIC })
    settlements[0]!(success(response({ evaluation: { ...READY, candidates: [SUNDAY, SUNDAY_LATER] } })))
    await flushPromises()
    const control = summary(detail).findAll('ol > li > button')[1]!.element as HTMLElement
    control.focus()
    control.click()
    await flushPromises()
    return { detail, settlements, control }
  }

  it('details another window without consulting again or moving focus', async () => {
    const { detail, control } = await selectLater()

    expect(selection(detail)).toEqual([false, true])
    expect(summary(detail).findAll('[data-candidate-panel]')).toHaveLength(1)
    expect(document.activeElement).toBe(control)
    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(1)
    expect(summaryStatus(detail)).toBe(EVALUATION_LOADED)
  })

  it('starts the selection over for a same-route replacement with the same windows', async () => {
    const { detail, settlements } = await selectLater()

    await detail.setProps({ initial: { route: route(), publicationToken: NEW_TOKEN } })
    expect(summary(detail).find('[data-candidate-panel]').exists()).toBe(false)
    settlements[1]!(success(response({ publicationToken: NEW_TOKEN, evaluation: { ...READY, candidates: [SUNDAY, SUNDAY_LATER] } })))
    await flushPromises()

    expect(selection(detail)).toEqual([true, false])
  })

  it('starts a new route with its initial window', async () => {
    const { detail, settlements } = await selectLater()

    await detail.setProps({ routeId: OTHER_ID, initial: { route: route({ id: OTHER_ID }), publicationToken: TOKEN } })
    settlements[1]!(success(response({ route: route({ id: OTHER_ID }), evaluation: { ...READY, candidates: [SUNDAY, SUNDAY_LATER] } })))
    await flushPromises()

    expect(selection(detail)).toEqual([true, false])
    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(2)
  })
})
