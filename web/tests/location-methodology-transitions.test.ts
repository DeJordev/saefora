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

function window(start: string, hours: number): Fields {
  const end = new Date(Date.parse(start) + hours * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => ({ indicator, category: 'favorable', absences: [] }))
  return { start, end, category: 'favorable', indicators, snowAbsences: [], snowReadings: [], warnings: [] }
}

// Two local days, so a day-only selection has somewhere to go.
const STARTS = ['2026-10-21T10:00:00Z', '2026-10-22T10:00:00Z']
const ready = (policyVersion = 'hiking-v1', hours = 2): Fields => ({
  status: 'ready', policyVersion, forecast: RUN, point: POINT,
  candidates: STARTS.map((start) => window(start, hours)),
})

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

async function refuse(index: number) {
  pending[index]!.settle({ kind: 'refused', code: 'outside_galicia' })
  await flushPromises()
}

async function fail(index: number) {
  pending[index]!.settle({ kind: 'failed', cause: 'network' })
  await flushPromises()
}

const methodology = (view: VueWrapper) => view.find('[data-methodology]')
const policyDetails = (view: VueWrapper) => view.get<HTMLDetailsElement>('[data-methodology] details').element

// Opens the policy disclosure and leaves focus on its summary.
async function openPolicy(view: VueWrapper): Promise<HTMLElement> {
  const details = policyDetails(view)
  const summary = details.querySelector('summary')!
  summary.focus()
  details.open = true
  await flushPromises()
  return summary
}

function snapshot(view: VueWrapper) {
  return {
    section: methodology(view).html(), open: policyDetails(view).open,
    status: view.get('[data-consultation-status]').text(), focus: document.activeElement,
  }
}

describe('Location methodology across transitions', () => {
  it('keeps the same open disclosure through a day-only selection and its return', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, ready())
    const summary = await openPolicy(view)
    const details = policyDetails(view)
    const select = view.get<HTMLSelectElement>('#location-day')

    for (const date of ['2026-10-22', '2026-10-21']) {
      await select.setValue(date)
      expect(policyDetails(view)).toBe(details)
      expect(details.open).toBe(true)
    }
    expect(view.get('[data-methodology-identity]').text()).toBe('Esta valoración aplicou a política hiking-v1.')
    expect(document.activeElement).toBe(summary)
    expect(pending).toHaveLength(1)
  })

  it('removes it while another duration loads and starts the next accepted result closed', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, ready())
    await openPolicy(view)

    await chooseDuration(view, 4)
    expect(methodology(view).exists()).toBe(false)
    await settle(1, ready('hiking-v1', 4))

    expect(policyDetails(view).open).toBe(false)
    expect(pending.map((call) => call.durationHours)).toEqual([2, 4])
  })

  it('removes it while another point loads and starts the next accepted result closed', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, ready())
    await openPolicy(view)

    await confirm(view, B)
    expect(methodology(view).exists()).toBe(false)
    await settle(1, ready())

    expect(policyDetails(view).open).toBe(false)
    expect(pending.map((call) => call.coordinate)).toEqual([A, B])
  })

  it('replaces a known policy with an unknown one without carrying the known limits', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, ready())
    await openPolicy(view)

    await chooseDuration(view, 4)
    await settle(1, ready('hiking-2026-10', 4))

    expect(view.get('[data-methodology-identity]').text())
      .toBe('Esta valoración aplicou a política hiking-2026-10. Os seus criterios non están dispoñibles nesta páxina.')
    expect(methodology(view).find('details').exists()).toBe(false)
    expect(methodology(view).find('table').exists()).toBe(false)
  })
})

describe('Location methodology after obsolete settlements', () => {
  it('keeps identity, table, open state and focus when earlier points succeed, are refused or fail late', async () => {
    const view = mountConsultation()
    await confirm(view)
    await confirm(view, B)
    await confirm(view)
    await confirm(view, B)
    await settle(3, ready())
    const summary = await openPolicy(view)
    const shown = snapshot(view)

    await settle(2, ready('hiking-2026-10'))
    await refuse(1)
    await fail(0)

    expect(snapshot(view)).toEqual(shown)
    expect(shown.open).toBe(true)
    expect(shown.focus).toBe(summary)
  })

  it('keeps them when superseded durations settle after the newer one', async () => {
    const view = mountConsultation()
    await confirm(view)
    await chooseDuration(view, 4)
    await chooseDuration(view, 6)
    await settle(2, ready('hiking-v1', 6))
    const summary = await openPolicy(view)
    const shown = snapshot(view)

    await settle(1, ready('hiking-2026-10', 4))
    await fail(0)

    expect(snapshot(view)).toEqual(shown)
    expect(shown.focus).toBe(summary)
    expect(shown.status).toBe('Valoración cargada: 2 xanelas candidatas en total.')
  })

  it('keeps an accepted policy through a rejected confirmation', async () => {
    const view = mountConsultation()
    await confirm(view)
    await settle(0, ready())
    await openPolicy(view)
    const section = methodology(view).html()

    await view.get('#location-longitude').setValue('oeste')
    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()

    expect(methodology(view).html()).toBe(section)
    expect(policyDetails(view).open).toBe(true)
    expect(pending).toHaveLength(1)
  })

  it('changes and reports nothing when a consultation settles after unmount', async () => {
    const warn = vi.spyOn(console, 'warn')
    const error = vi.spyOn(console, 'error')
    const view = mountConsultation()
    await confirm(view)
    await settle(0, ready())
    await openPolicy(view)
    await chooseDuration(view, 4)

    view.unmount()
    wrapper = undefined
    await settle(1, ready('hiking-v1', 4))

    expect(document.body.querySelector('[data-methodology]')).toBeNull()
    expect(warn).not.toHaveBeenCalled()
    expect(error).not.toHaveBeenCalled()
  })
})
