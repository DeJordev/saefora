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
const NEW_TOKEN = 'C'.repeat(42) + '-'

const LOADED = 'Ruta cargada.'
const REPLACED = 'Amósase a versión actual da ruta, que pode diferir da que estaba en pantalla.'
const UNAVAILABLE = 'Esta ruta non está dispoñible.'
const EVALUATION_LOADED = 'Valoración lista.'
const TEMPORARY_FAILURE = 'Non puidemos valorar a predición agora. Téntao de novo.'
const REFRESH = 'Actualizar predición'
const UPDATING = 'Actualizando a predición. Mentres tanto amósase a anterior.'
const UPDATED = 'Predición actualizada.'
const FAILED = 'Non puidemos actualizar a predición. Mantense a anterior coas súas datas. Téntao de novo.'
const FIRST_CONSULTATION = 'domingo, 4/10/2026, 09:12 (UTC+02:00)'
const SECOND_CONSULTATION = 'domingo, 4/10/2026, 10:30 (UTC+02:00)'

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

const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-04T00:00:00Z', runAgeSeconds: 3600, warnings: [] }
const NEW_RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-04T06:00:00Z', runAgeSeconds: 16_200, warnings: [] }
const EVIDENCE = { policyVersion: 'hiking-2026-09', forecast: RUN, points: [] }
const FIRST_DAY = candidate('2026-10-04T08:00:00Z', '2026-10-04T12:00:00Z')
const SECOND_DAY = candidate('2026-10-05T08:00:00Z', '2026-10-05T12:00:00Z')
const READY = { status: 'ready', ...EVIDENCE, candidates: [FIRST_DAY, SECOND_DAY] }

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

const REFRESHED = { consultedAt: '2026-10-04T08:30:00Z', evaluation: { ...READY, forecast: NEW_RUN } }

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

function routeStatus(detail: VueWrapper) {
  return detail.get('article > [role="status"]').text()
}

function summary(detail: VueWrapper) {
  return detail.get('section[aria-labelledby="route-evaluation-title"]')
}

function forecastContext(detail: VueWrapper) {
  return detail.find('section[aria-labelledby="route-forecast-context-title"]')
}

function contextStatus(detail: VueWrapper) {
  return forecastContext(detail).get('[role="status"]').text()
}

function control(detail: VueWrapper) {
  return forecastContext(detail).get('button')
}

function consultedAt(detail: VueWrapper) {
  return forecastContext(detail).get('dd').text()
}

function referenceTime(detail: VueWrapper) {
  return forecastContext(detail).findAll('time').at(1)?.text()
}

function rows(detail: VueWrapper) {
  // Compact rows omit the date, so the start instant tells days apart.
  return summary(detail).findAll('ol > li > button').map((row) => `${row.get('time').attributes('datetime')} ${row.text()}`)
}

function selection(detail: VueWrapper) {
  return summary(detail).findAll('ol > li > button').map((row) => row.attributes('aria-pressed') === 'true')
}

function selectedDay(detail: VueWrapper) {
  return summary(detail).get('[data-day-pill][aria-pressed="true"]').attributes('data-day-date')
}

// Opens a detail whose first consultation has settled with `first`.
async function opened(first: EvaluationResult = success(response())) {
  const requests = deferredRequests()
  const detail = mountDetail()
  requests.settlements[0]!(first)
  await flushPromises()
  return { detail, ...requests }
}

// Activates refresh from its focused control.
async function refresh(detail: VueWrapper) {
  const button = control(detail)
  ;(button.element as HTMLButtonElement).focus()
  await button.trigger('click')
}

function signal(call: number) {
  return mockedGetRouteEvaluation.mock.calls[call]![0]!.signal as AbortSignal
}

beforeEach(() => {
  mockedGetRouteEvaluation.mockReset()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.useRealTimers()
})

describe('RouteDetail manual refresh', () => {
  it('consults only on opening and explicit refresh, without polling', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'setInterval'] })
    const { detail } = await opened()

    vi.advanceTimersByTime(7_200_000)
    await flushPromises()

    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(1)
    expect(vi.getTimerCount()).toBe(0)
    expect(control(detail).text()).toBe(REFRESH)
    expect(consultedAt(detail)).toBe(FIRST_CONSULTATION)
    expect(document.activeElement).toBe(document.body)
  })

  it('keeps the whole earlier result operable while one refresh is pending', async () => {
    const { detail } = await opened()
    await summary(detail).get('[data-day-pill][data-day-date="2026-10-05"]').trigger('click')
    const before = rows(detail)

    await refresh(detail)
    await control(detail).trigger('click')
    await control(detail).trigger('dblclick')
    await summary(detail).get('[data-day-pill][data-day-date="2026-10-04"]').trigger('click')
    summary(detail).get('ol > li > button').element.click()
    await flushPromises()

    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(2)
    expect(contextStatus(detail)).toBe(UPDATING)
    expect(control(detail).attributes('aria-disabled')).toBe('true')
    expect(document.activeElement).toBe(control(detail).element)
    expect(consultedAt(detail)).toBe(FIRST_CONSULTATION)
    expect(routeStatus(detail)).toBe(LOADED)
    expect(summary(detail).get('[role="status"]').text()).toBe(EVALUATION_LOADED)
    expect(rows(detail)).not.toEqual(before)
    expect(selectedDay(detail)).toBe('2026-10-04')
    expect(selection(detail)[0]).toBe(true)
  })

  it('replaces the whole pair and run, keeps the selected day and starts the selection over', async () => {
    const { detail, settlements } = await opened()
    await summary(detail).get('[data-day-pill][data-day-date="2026-10-05"]').trigger('click')
    summary(detail).get('ol > li > button').element.click()
    await refresh(detail)

    settlements[1]!(success(response({ ...REFRESHED, publicationToken: NEW_TOKEN })))
    await flushPromises()

    expect(consultedAt(detail)).toBe(SECOND_CONSULTATION)
    expect(referenceTime(detail)).toBe('domingo, 4/10/2026, 08:00 (UTC+02:00)')
    expect(routeStatus(detail)).toBe(REPLACED)
    expect(contextStatus(detail)).toBe(UPDATED)
    expect(control(detail).text()).toBe(REFRESH)
    expect(control(detail).attributes('aria-disabled')).toBeUndefined()
    expect(document.activeElement).toBe(control(detail).element)
    expect(selectedDay(detail)).toBe('2026-10-05')
    expect(selection(detail)).toEqual([true])
  })

  it('applies an identical answer as a new consultation without a replacement notice', async () => {
    const { detail, settlements } = await opened()
    summary(detail).get('ol > li > button').element.click()
    await refresh(detail)

    settlements[1]!(success(response()))
    await flushPromises()

    expect(routeStatus(detail)).toBe(LOADED)
    expect(consultedAt(detail)).toBe(FIRST_CONSULTATION)
    expect(contextStatus(detail)).toBe(UPDATED)
    expect(selection(detail)).toEqual([true])
  })

  it('announces the fallback day when the refreshed result no longer has the selected day', async () => {
    const { detail, settlements } = await opened()
    await summary(detail).get('[data-day-pill][data-day-date="2026-10-05"]').trigger('click')
    await refresh(detail)

    settlements[1]!(success(response({ ...REFRESHED, evaluation: { ...READY, candidates: [FIRST_DAY] } })))
    await flushPromises()

    expect(selectedDay(detail)).toBe('2026-10-04')
    expect(summary(detail).get('[data-day-status]').text())
      .toContain('O día seleccionado antes xa non ten tramos dispoñibles.')
    expect(routeStatus(detail)).toBe(LOADED)
  })

  it.each([
    ['no horizon', { status: 'no_forecast', reason: 'no_horizon', ...EVIDENCE, candidates: [] }, true],
    ['no promoted run', { status: 'no_forecast', reason: 'no_promoted_run' }, false],
  ])('removes earlier candidates when the refreshed outcome is %s', async (_, evaluation, hasRun) => {
    const { detail, settlements } = await opened()
    await refresh(detail)

    settlements[1]!(success(response({ consultedAt: '2026-10-04T08:30:00Z', evaluation })))
    await flushPromises()

    expect(summary(detail).find('ol').exists()).toBe(false)
    expect(consultedAt(detail)).toBe(SECOND_CONSULTATION)
    expect(forecastContext(detail).text().includes('Esta consulta non usou ningunha predición')).toBe(!hasRun)
    expect(contextStatus(detail)).toBe(UPDATED)
  })

  it('replaces an unsupported-duration result with an unsupported-duration result', async () => {
    const long = { route: route({ intendedDurationMinutes: 721 }), evaluationDurationHours: 13 }
    const unsupported = { status: 'unsupported_duration', maximumDurationHours: 12 }
    const { detail, settlements } = await opened(success(response({ ...long, evaluation: unsupported })))
    expect(consultedAt(detail)).toBe(FIRST_CONSULTATION)

    await refresh(detail)
    settlements[1]!(success(response({ ...long, consultedAt: '2026-10-04T08:30:00Z', evaluation: unsupported })))
    await flushPromises()

    expect(consultedAt(detail)).toBe(SECOND_CONSULTATION)
    expect(contextStatus(detail)).toBe(UPDATED)
  })

  const temporary = { evaluation: { status: 'temporary_failure' }, consultedAt: '2026-10-04T08:30:00Z' }
  const failures: Array<[string, (requests: Awaited<ReturnType<typeof opened>>) => void]> = [
    ['a network rejection', ({ rejections }) => rejections[1]!(new TypeError('offline'))],
    ['an HTTP error', ({ settlements }) => settlements[1]!(failure(503))],
    ['an invalid publication', ({ settlements }) => settlements[1]!(success(response({ publicationToken: 'short' })))],
    ['unexpected run in a no-run outcome', ({ settlements }) => settlements[1]!(success(response({
      evaluation: { status: 'no_forecast', reason: 'no_promoted_run', forecast: {} },
    })))],
    ['invalid run metadata', ({ settlements }) => settlements[1]!(success(response({
      ...REFRESHED, evaluation: { ...READY, forecast: { ...NEW_RUN, model: '' } },
    })))],
    ['an invalid consultation instant', ({ settlements }) => settlements[1]!(success(response({ consultedAt: 'now' })))],
    ['a temporary failure', ({ settlements }) => settlements[1]!(success(response(temporary)))],
    ['a temporary failure of a new publication', ({ settlements }) => settlements[1]!(success(response({
      ...temporary, route: route({ name: { gl: 'Fervenza nova' } }), publicationToken: NEW_TOKEN,
    })))],
  ]

  it.each(failures)('retains the whole earlier result after %s and recovers on retry', async (_, fail) => {
    const requests = await opened()
    const { detail, settlements } = requests
    await summary(detail).get('[data-day-pill][data-day-date="2026-10-05"]').trigger('click')
    const before = rows(detail)
    const shownBefore = detail.emitted('shown')!.length
    await refresh(detail)
    const button = control(detail).element

    fail(requests)
    await flushPromises()

    expect(contextStatus(detail)).toBe(FAILED)
    expect(control(detail).text()).toBe('Reintentar')
    expect(control(detail).element).toBe(button)
    expect(document.activeElement).toBe(button)
    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(routeStatus(detail)).toBe(LOADED)
    expect(consultedAt(detail)).toBe(FIRST_CONSULTATION)
    expect(referenceTime(detail)).toBe('domingo, 4/10/2026, 02:00 (UTC+02:00)')
    expect(rows(detail)).toEqual(before)
    expect(summary(detail).text()).not.toContain(TEMPORARY_FAILURE)
    expect(detail.emitted('shown')).toHaveLength(shownBefore)

    await control(detail).trigger('click')
    expect(contextStatus(detail)).toBe(UPDATING)
    settlements[2]!(success(response({ ...REFRESHED, publicationToken: NEW_TOKEN })))
    await flushPromises()

    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(3)
    expect(consultedAt(detail)).toBe(SECOND_CONSULTATION)
    expect(routeStatus(detail)).toBe(REPLACED)
    expect(contextStatus(detail)).toBe(UPDATED)
    expect(document.activeElement).toBe(button)
  })

  it.each([404, 400])('clears the pair after a %s answer and focuses the unavailable message', async (status) => {
    const { detail, settlements } = await opened()
    await refresh(detail)

    settlements[1]!(failure(status))
    await flushPromises()

    expect(routeStatus(detail)).toBe(UNAVAILABLE)
    expect(detail.find('section').exists()).toBe(false)
    expect(detail.text()).not.toContain('Fervenza do Toxa')
    expect(document.activeElement).toBe(detail.get('article > [role="status"]').element)
    expect(detail.emitted('shown')!.at(-1)).toEqual([undefined])
  })

  it('does not take focus to the unavailable message after focus moved elsewhere', async () => {
    const { detail, settlements } = await opened()
    await refresh(detail)
    const catalogueLink = detail.get<HTMLAnchorElement>('a[href="/rutas/"]').element
    catalogueLink.focus()

    settlements[1]!(failure(404))
    await flushPromises()

    expect(routeStatus(detail)).toBe(UNAVAILABLE)
    expect(document.activeElement).toBe(catalogueLink)
  })

  it('moves focus to the unavailable message when withdrawal removes the historical entry', async () => {
    const { detail, settlements } = await opened()
    await refresh(detail)
    detail.get<HTMLAnchorElement>('a[href="/observacions/"]').element.focus()

    settlements[1]!(failure(404))
    await flushPromises()

    expect(routeStatus(detail)).toBe(UNAVAILABLE)
    expect(document.activeElement).toBe(detail.get('article > [role="status"]').element)
  })

  it('aborts a pending refresh on route change and ignores its late answers', async () => {
    const { detail, settlements } = await opened()
    await refresh(detail)

    await detail.setProps({ routeId: OTHER_ID, initial: undefined })
    expect(signal(1).aborted).toBe(true)
    settlements[1]!(success(response({ ...REFRESHED, publicationToken: NEW_TOKEN })))
    await flushPromises()

    expect(forecastContext(detail).exists()).toBe(false)
    expect(detail.text()).not.toContain('Fervenza do Toxa')
    expect(mockedGetRouteEvaluation.mock.calls[2]![0]!.path).toEqual({ routeId: OTHER_ID })
    expect(document.activeElement).toBe(document.body)
  })

  it('ignores a late rejection or unavailable answer after a route change', async () => {
    const { detail, settlements, rejections } = await opened()
    await refresh(detail)
    await detail.setProps({ routeId: OTHER_ID, initial: undefined })
    settlements[2]!(success(response({ route: route({ id: OTHER_ID, name: { gl: 'Outra ruta' } }) })))
    await flushPromises()

    rejections[1]!(new TypeError('late'))
    settlements[1]!(failure(404))
    await flushPromises()

    expect(detail.get('h1').text()).toBe('Outra ruta')
    expect(control(detail).text()).toBe(REFRESH)
    expect(contextStatus(detail)).toBe('')
  })

  it('aborts a pending refresh on unmount', async () => {
    const { detail } = await opened()
    await refresh(detail)

    detail.unmount()
    wrapper = undefined

    expect(signal(1).aborted).toBe(true)
  })

  it('shows the consultation of an opening temporary failure and keeps its own retry', async () => {
    const { detail, settlements } = await opened(success(response({ evaluation: { status: 'temporary_failure' } })))

    expect(consultedAt(detail)).toBe(FIRST_CONSULTATION)
    expect(forecastContext(detail).find('button').exists()).toBe(false)
    await summary(detail).get('button').trigger('click')
    settlements[1]!(success(response(REFRESHED)))
    await flushPromises()

    expect(consultedAt(detail)).toBe(SECOND_CONSULTATION)
    expect(control(detail).text()).toBe(REFRESH)
    expect(contextStatus(detail)).toBe('')
  })

  it('keeps route facts and a safe retry on opening with unexpected run evidence', async () => {
    const { detail } = await opened(success(response({
      evaluation: { status: 'no_forecast', reason: 'no_promoted_run', forecast: {} },
    })))

    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(forecastContext(detail).exists()).toBe(false)
    expect(summary(detail).get('button').text()).toBe('Reintentar')
  })

  it('offers no refresh without a recognized evaluation', async () => {
    const { detail } = await opened(success(response({ consultedAt: 'now' })))

    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(forecastContext(detail).exists()).toBe(false)
    expect(summary(detail).get('button').text()).toBe('Reintentar')
  })
})
