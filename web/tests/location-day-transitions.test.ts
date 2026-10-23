import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { LocationEvaluationResponse } from '../generated/types.gen'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import { requestLocationEvaluation, type LocationRequestOutcome } from '../app/locationexperience/location-request'

vi.mock('../app/locationexperience/location-request', () => ({ requestLocationEvaluation: vi.fn() }))

const A = { latitude: 42.8806, longitude: -8.5457 }
const B = { latitude: 43.3623, longitude: -8.4115 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 40_320, warnings: [] }
const POINT = { forecastCoordinate: { latitude: 42.88, longitude: -8.55 }, effectivePoints: [] }

type Fields = Record<string, unknown>

function window(start: string, hours = 2): Fields {
  const end = new Date(Date.parse(start) + hours * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => ({ indicator, category: 'favorable', absences: [] }))
  return { start, end, category: 'favorable', indicators, snowAbsences: [], snowReadings: [], warnings: [] }
}

function evaluated(evaluation: Fields, selected = A, durationHours = 2): LocationRequestOutcome {
  const response = { selected, durationHours, consultedAt: '2026-10-21T09:12:00Z', evaluation } as LocationEvaluationResponse
  return { kind: 'evaluated', response }
}

const ready = (starts: string[], hours = 2): Fields => ({
  status: 'ready', policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT, candidates: starts.map((start) => window(start, hours)),
})
const SHORT_HORIZON = { status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT, candidates: [] }

// Both points share no candidate day, so a stale settlement would show its own dates.
const A_DAYS = ['2026-10-21T10:00:00Z', '2026-10-22T08:00:00Z', '2026-10-23T08:00:00Z']
const B_DAYS = ['2026-10-24T08:00:00Z', '2026-10-25T09:00:00Z']

let pending: Array<{ coordinate: unknown, durationHours: unknown, signal: AbortSignal, settle: (outcome: LocationRequestOutcome) => void }>
let wrapper: VueWrapper | undefined

beforeEach(() => {
  pending = []
  // Unlike the real helper, this boundary settles the supplied outcome even after abort,
  // so only the consultation owner and the day component can reject obsolete work.
  vi.mocked(requestLocationEvaluation).mockImplementation((coordinate, signal, durationHours) => new Promise((resolve) => {
    pending.push({ coordinate, durationHours, signal, settle: resolve })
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
  await view.get('form').trigger('submit')
  await flushPromises()
}

async function settle(index: number, outcome: LocationRequestOutcome) {
  pending[index]!.settle(outcome)
  await flushPromises()
}

async function chooseDay(view: VueWrapper, date: string) {
  const select = view.get<HTMLSelectElement>('#location-day')
  select.element.focus()
  await select.setValue(date)
  await flushPromises()
}

async function chooseDuration(view: VueWrapper, hours: number) {
  await view.get('#location-duration').setValue(String(hours))
  await flushPromises()
}

const status = (view: VueWrapper) => view.get('[role="status"]').text()
const dayStatus = (view: VueWrapper) => view.get('[data-day-status]').text()
const heading = (view: VueWrapper) => view.get('#candidates-heading').text()
const rows = (view: VueWrapper) => view.findAll('ol li time:first-child').map((time) => time.attributes('datetime'))
const options = (view: VueWrapper) => view.findAll('#location-day option').map((option) => option.attributes('value'))
const selectedDay = (view: VueWrapper) => view.get<HTMLSelectElement>('#location-day').element.value

function snapshot(view: VueWrapper) {
  return {
    selected: selectedDay(view), options: options(view), rows: rows(view), heading: heading(view),
    status: status(view), dayStatus: dayStatus(view), focus: document.activeElement,
  }
}

describe('Location day across duration changes', () => {
  it('keeps the day from 2 to 4 hours and falls back with an explanation at 6', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, evaluated(ready(A_DAYS)))
    await chooseDay(view, '2026-10-22')

    await chooseDuration(view, 4)
    await settle(1, evaluated(ready(A_DAYS, 4), A, 4))
    expect(selectedDay(view)).toBe('2026-10-22')
    expect(rows(view)).toEqual(['2026-10-22T08:00:00Z'])
    expect(dayStatus(view)).toBe('')

    await chooseDuration(view, 6)
    await settle(2, evaluated(ready(['2026-10-21T10:00:00Z'], 6), A, 6))
    expect(pending.map((call) => call.durationHours)).toEqual([2, 4, 6])
    expect(options(view)).toEqual(['2026-10-21'])
    expect(rows(view)).toEqual(['2026-10-21T10:00:00Z'])
    expect(dayStatus(view)).toBe('O día seleccionado antes xa non ten xanelas candidatas. mércores, 21/10/2026: 1 xanela candidata.')
  })

  it('offers no day for a short horizon and recovers the kept day afterwards', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, evaluated(ready(A_DAYS)))
    await chooseDay(view, '2026-10-23')

    await chooseDuration(view, 6)
    await settle(1, evaluated(SHORT_HORIZON, A, 6))
    expect(view.find('#location-day').exists()).toBe(false)
    expect(view.findAll('ol li')).toHaveLength(0)
    expect(dayStatus(view)).toBe('')

    await chooseDuration(view, 2)
    await settle(2, evaluated(ready(A_DAYS)))
    expect(selectedDay(view)).toBe('2026-10-23')
    expect(rows(view)).toEqual(['2026-10-23T08:00:00Z'])
    expect(dayStatus(view)).toBe('')
  })

  it('ignores a superseded duration settling after the newer one', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, evaluated(ready(A_DAYS)))
    await chooseDay(view, '2026-10-22')

    await chooseDuration(view, 4)
    await chooseDuration(view, 6)
    await settle(2, evaluated(ready(['2026-10-22T08:00:00Z'], 6), A, 6))
    await chooseDay(view, '2026-10-22')
    const shown = snapshot(view)
    await settle(1, evaluated(ready(['2026-10-21T10:00:00Z', '2026-10-23T08:00:00Z'], 4), A, 4))

    expect(snapshot(view)).toEqual(shown)
    expect(shown.heading).toBe('Xanelas candidatas de 6 horas')
    expect(shown.focus).toBe(view.get('#location-day').element)
  })
})

describe('Location day across point changes', () => {
  it('keeps B when A settles after it, without moving focus', async () => {
    const view = mountConsultation()
    await confirm(view)
    await confirm(view, B)
    await settle(1, evaluated(ready(B_DAYS), B))
    await chooseDay(view, '2026-10-25')
    const shown = snapshot(view)

    await settle(0, evaluated(ready(A_DAYS)))

    expect(snapshot(view)).toEqual(shown)
    expect(shown.options).toEqual(['2026-10-24', '2026-10-25'])
    expect(shown.focus).toBe(view.get('#location-day').element)
  })

  it('keeps the last A when the first A and B settle after it', async () => {
    const view = mountConsultation()
    await confirm(view)
    await confirm(view, B)
    await confirm(view)
    await settle(2, evaluated(ready(A_DAYS)))
    await chooseDay(view, '2026-10-23')
    const shown = snapshot(view)

    await settle(1, evaluated(ready(B_DAYS), B))
    await settle(0, evaluated(ready(['2026-10-21T10:00:00Z'])))

    expect(snapshot(view)).toEqual(shown)
    expect(shown.rows).toEqual(['2026-10-23T08:00:00Z'])
  })

  it('starts a new point at its first day and never shows the earlier rows while it loads', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, evaluated(ready(A_DAYS)))
    await chooseDay(view, '2026-10-23')

    await confirm(view, B)
    expect(view.find('#location-day').exists()).toBe(false)
    expect(view.findAll('ol li')).toHaveLength(0)

    await settle(1, evaluated(ready(B_DAYS), B))
    expect(selectedDay(view)).toBe('2026-10-24')
    expect(dayStatus(view)).toBe('')
  })
})

describe('Location day across consultations of the same point', () => {
  it('keeps the day through a failure and its retry', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, evaluated(ready(A_DAYS)))
    await chooseDay(view, '2026-10-22')

    await chooseDuration(view, 4)
    await settle(1, { kind: 'failed', cause: 'network' })
    expect(view.find('#location-day').exists()).toBe(false)

    await view.get('[data-retry]').trigger('click')
    await settle(2, evaluated(ready(A_DAYS, 4), A, 4))
    expect(pending.map((call) => [call.coordinate, call.durationHours])).toEqual([[A, 2], [A, 4], [A, 4]])
    expect(selectedDay(view)).toBe('2026-10-22')
    expect(dayStatus(view)).toBe('')
  })

  it('keeps the day when the same point is confirmed again while it loads', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, evaluated(ready(A_DAYS)))
    await chooseDay(view, '2026-10-22')

    await chooseDuration(view, 4)
    await view.get('#location-latitude').setValue('42.88060')
    await view.get('form').trigger('submit')
    await flushPromises()
    await settle(2, evaluated(ready(A_DAYS, 4), A, 4))
    await settle(1, evaluated(ready(['2026-10-21T10:00:00Z'], 4), A, 4))

    expect(selectedDay(view)).toBe('2026-10-22')
    expect(options(view)).toEqual(['2026-10-21', '2026-10-22', '2026-10-23'])
  })

  it('keeps the loading consultation and its day when a draft is submitted invalid', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, evaluated(ready(A_DAYS)))
    await chooseDay(view, '2026-10-22')

    await chooseDuration(view, 4)
    await view.get('#location-longitude').setValue('oeste')
    await view.get('form').trigger('submit')
    await flushPromises()
    await settle(1, evaluated(ready(A_DAYS, 4), A, 4))

    expect(pending).toHaveLength(2)
    expect(selectedDay(view)).toBe('2026-10-22')
    expect(rows(view)).toEqual(['2026-10-22T08:00:00Z'])
  })
})

describe('Location day after unmount', () => {
  it('revokes the pending consultation, so its late settlement changes and reports nothing', async () => {
    const warn = vi.spyOn(console, 'warn')
    const error = vi.spyOn(console, 'error')
    const view = mountConsultation()
    await confirm(view)

    view.unmount()
    wrapper = undefined
    expect(pending[0]!.signal.aborted).toBe(true)
    await settle(0, evaluated(ready(A_DAYS)))

    expect(document.body.querySelector('#location-day')).toBeNull()
    expect(warn).not.toHaveBeenCalled()
    expect(error).not.toHaveBeenCalled()
  })
})
