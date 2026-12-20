import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Coordinate, LocationEvaluationResponse } from '../generated/types.gen'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import { requestLocationEvaluation, type LocationRequestOutcome } from '../app/locationexperience/location-request'

vi.mock('../app/locationexperience/location-request', () => ({ requestLocationEvaluation: vi.fn() }))

const A = { latitude: 42.8806, longitude: -8.5457 }
const B = { latitude: 43.3623, longitude: -8.4115 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 40_320, warnings: [] }
const POINT = { forecastCoordinate: { latitude: 42.88, longitude: -8.55 }, effectivePoints: [] }

type Fields = Record<string, unknown>

function window(start: string, hours: number, category: string): Fields {
  const end = new Date(Date.parse(start) + hours * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => ({ indicator, category, absences: [] }))
  return { start, end, category, indicators, snowAbsences: [], snowReadings: [], warnings: [] }
}

// Every evaluation repeats the same starts, so only rendering again can close a disclosure.
const STARTS = ['2026-10-21T10:00:00Z', '2026-10-21T12:00:00Z']
const ready = (hours = 2, category = 'favorable'): Fields => ({
  status: 'ready', policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT,
  candidates: STARTS.map((start) => window(start, hours, category)),
})
const EMPTY = { status: 'ready', policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT, candidates: [] }
const SHORT_HORIZON = { status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT, candidates: [] }

let pending: Array<{ coordinate: Coordinate, durationHours: number, settle: (outcome: LocationRequestOutcome) => void }>
let wrapper: VueWrapper | undefined

beforeEach(() => {
  pending = []
  // Unlike the real helper, this boundary settles the supplied outcome even after abort,
  // so only the consultation owner can reject obsolete work.
  vi.mocked(requestLocationEvaluation).mockImplementation((coordinate, _signal, durationHours) => new Promise((resolve) => {
    pending.push({ coordinate, durationHours, settle: resolve })
  }))
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.clearAllMocks()
  vi.restoreAllMocks()
})

function mountConsultation(): VueWrapper {
  wrapper = mount(LocationConsultation, { props: { locale: 'gl' }, attachTo: document.body })
  return wrapper
}

async function confirm(view: VueWrapper, point = A) {
  await view.get('#location-latitude').setValue(String(point.latitude))
  await view.get('#location-longitude').setValue(String(point.longitude))
  await view.get('[data-coordinate-form]').trigger('submit')
  await flushPromises()
}

async function chooseDuration(view: VueWrapper, hours: number) {
  await view.get('#location-duration').setValue(String(hours))
  await flushPromises()
}

// Answers the indexed request for its own point and duration.
async function settle(index: number, evaluation: Fields) {
  const { coordinate: selected, durationHours, settle: resolve } = pending[index]!
  const response = { selected, durationHours, consultedAt: '2026-10-21T09:12:00Z', evaluation } as LocationEvaluationResponse
  resolve({ kind: 'evaluated', response })
  await flushPromises()
}

async function fail(index: number) {
  pending[index]!.settle({ kind: 'failed', cause: 'network' })
  await flushPromises()
}

const rowButtons = (view: VueWrapper) => view.findAll<HTMLButtonElement>('#candidates-heading ~ [data-candidate-master-detail] ol > li > button')
const selection = (view: VueWrapper) => rowButtons(view).map((button) => button.attributes('aria-pressed') === 'true')
// The rendered view reflects the list, its selection and the detailed evidence.
const listHtml = (view: VueWrapper) => view.find('#candidates-heading ~ [data-candidate-master-detail]').html()

// Selects the second window, away from the initial one, and leaves focus on its row.
async function selectSecond(view: VueWrapper): Promise<HTMLElement> {
  const button = rowButtons(view)[1]!
  button.element.focus()
  await button.trigger('click')
  await flushPromises()
  return button.element
}

function snapshot(view: VueWrapper) {
  return {
    list: listHtml(view), status: view.get('[data-consultation-status]').text(),
    retry: view.find('[data-retry]').exists(), focus: document.activeElement,
  }
}

describe('Location condition selection across transitions', () => {
  it('starts over for 2, 4 and 2 hours again, with nothing shown while each duration loads', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, ready())

    for (const [index, hours] of [[1, 4], [2, 2]] as const) {
      await selectSecond(view)
      await chooseDuration(view, hours)
      expect(rowButtons(view)).toHaveLength(0)
      await settle(index, ready(hours))
      expect(selection(view)).toEqual([true, false])
    }
    expect(pending.map((call) => call.durationHours)).toEqual([2, 4, 2])
  })

  it('starts over for point B and for point A again, with nothing shown while each point loads', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, ready())

    for (const [index, point] of [[1, B], [2, A]] as const) {
      await selectSecond(view)
      await confirm(view, point)
      expect(rowButtons(view)).toHaveLength(0)
      await settle(index, ready())
      expect(selection(view)).toEqual([true, false])
    }
    expect(pending.map((call) => call.coordinate)).toEqual([A, B, A])
  })

  it('starts over for another day and its return, keeping focus on the day selector', async () => {
    const view = mountConsultation()
    await confirm(view)
    const nextDay = ['2026-10-22T10:00:00Z', '2026-10-22T12:00:00Z']
    await settle(0, { ...ready(), candidates: [...STARTS, ...nextDay].map((start) => window(start, 2, 'favorable')) })
    for (const date of ['2026-10-22', '2026-10-21']) {
      const pill = view.get<HTMLButtonElement>(`#location-day button[data-day-date="${date}"]`)
      await selectSecond(view)
      pill.element.focus()
      await pill.trigger('click')
      expect(selection(view)).toEqual([true, false])
      expect(document.activeElement).toBe(pill.element)
    }
    expect(pending).toHaveLength(1)
  })

  it.each([
    ['no candidates', (index: number) => settle(index, EMPTY)],
    ['a short horizon', (index: number) => settle(index, SHORT_HORIZON)],
    ['a failure', fail],
  ])('removes them for %s and starts the next accepted result over', async (_outcome, conclude) => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, ready())
    await selectSecond(view)

    await chooseDuration(view, 4)
    await conclude(1)
    expect(rowButtons(view)).toHaveLength(0)

    await chooseDuration(view, 2)
    await settle(2, ready())
    expect(selection(view)).toEqual([true, false])
  })

  it('starts a retried result over, keeping focus on retry', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, ready())
    await selectSecond(view)
    await chooseDuration(view, 4)
    await fail(1)

    const retry = view.get<HTMLButtonElement>('[data-retry]')
    retry.element.focus()
    await retry.trigger('click')
    await settle(2, ready(4))

    expect(selection(view)).toEqual([true, false])
    expect(document.activeElement).toBe(retry.element)
  })
})

describe('Location condition selection after obsolete settlements', () => {
  it('keep their evidence, selection, status and focus when an earlier point succeeds or fails late', async () => {
    const view = mountConsultation()
    await confirm(view)
    await confirm(view, B)
    await confirm(view)
    await settle(2, ready())
    const row = await selectSecond(view)
    const shown = snapshot(view)

    await settle(1, ready(2, 'unfavorable'))
    await fail(0)

    expect(snapshot(view)).toEqual(shown)
    expect(selection(view)).toEqual([false, true])
    expect(shown.focus).toBe(row)
    expect(shown.retry).toBe(false)
  })

  it('keep them when a superseded duration succeeds or fails after the newer one', async () => {
    const view = mountConsultation()
    await confirm(view)
    await chooseDuration(view, 4)
    await chooseDuration(view, 6)
    await settle(2, ready(6))
    await selectSecond(view)
    const shown = snapshot(view)

    await settle(1, ready(4, 'unfavorable'))
    await fail(0)

    expect(snapshot(view)).toEqual(shown)
    expect(shown.status).toBe('Valoración cargada: 2 xanelas candidatas en total.')
  })

  it('keep them through valid draft edits and a rejected confirmation', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, ready())
    await selectSecond(view)
    const list = listHtml(view)

    await view.get('#location-latitude').setValue(String(B.latitude))
    await view.get('#location-longitude').setValue(String(B.longitude))
    expect(listHtml(view)).toBe(list)
    await view.get('#location-longitude').setValue('oeste')
    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()

    expect(listHtml(view)).toBe(list)
    expect(selection(view)).toEqual([false, true])
    expect(pending).toHaveLength(1)
  })

  it('change and report nothing after unmount', async () => {
    const warn = vi.spyOn(console, 'warn')
    const error = vi.spyOn(console, 'error')
    const view = mountConsultation()
    await confirm(view)
    await settle(0, ready())
    await selectSecond(view)
    await chooseDuration(view, 4)

    view.unmount()
    wrapper = undefined
    await settle(1, ready(4))

    expect(document.body.querySelector('[data-candidate-panel]')).toBeNull()
    expect(warn).not.toHaveBeenCalled()
    expect(error).not.toHaveBeenCalled()
  })
})
