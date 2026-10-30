import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'

const SELECTED = { latitude: 42.8806, longitude: -8.5457 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 40_320, warnings: [] }
const POINT = { forecastCoordinate: { latitude: 42.88, longitude: -8.55 }, effectivePoints: [] }
const HISTORY_STATE = { owner: 'router', position: 3 }

type Fields = Record<string, unknown>

function window(start: string, hours = 2): Fields {
  const end = new Date(Date.parse(start) + hours * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => ({ indicator, category: 'favorable', absences: [] }))
  return { start, end, category: 'favorable', indicators, snowAbsences: [], snowReadings: [], warnings: [] }
}

function ready(hours: number, ...starts: string[]): Fields {
  return { status: 'ready', policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT, candidates: starts.map((start) => window(start, hours)) }
}

const TWO_DAYS = ready(2, '2026-10-21T10:00:00Z', '2026-10-22T10:00:00Z')

function evaluated(evaluation: Fields, durationHours = 2): Response {
  const body = { selected: SELECTED, durationHours, consultedAt: '2026-10-21T09:12:00Z', evaluation }
  return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

let fetchSpy: ReturnType<typeof vi.fn<(request: Request) => Promise<Response>>>
let wrapper: VueWrapper | undefined

beforeEach(() => {
  fetchSpy = vi.fn()
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  history.replaceState(null, '', '/')
})

// Hands each request to the test, which settles it later.
function controlledRequests() {
  const pending: Array<{ settle: (response: Response) => void }> = []
  fetchSpy.mockImplementation(() => new Promise((resolve) => {
    pending.push({ settle: resolve })
  }))
  return pending
}

/** Mounts the consultation at `address` with router-owned state, then watches history writes made afterwards. */
async function open(address: string) {
  history.replaceState(HISTORY_STATE, '', address)
  const view = wrapper = mount(LocationConsultation, { attachTo: document.body })
  await flushPromises()
  return { view, pushState: vi.spyOn(history, 'pushState'), replaceState: vi.spyOn(history, 'replaceState') }
}

async function confirm(view: VueWrapper, latitude = '42,8806', longitude = '-8,5457') {
  await view.get('#location-latitude').setValue(latitude)
  await view.get('#location-longitude').setValue(longitude)
  await view.get('form').trigger('submit')
  await flushPromises()
}

const address = () => `${location.pathname}${location.search}${location.hash}`
const shownDay = (view: VueWrapper) => (view.get('#location-day').element as HTMLSelectElement).value
const dayStatus = (view: VueWrapper) => view.get('[data-day-status]').text()

describe('writing a confirmed location selection into the address', () => {
  it('pushes one entry per valid confirmation without a date, also when it repeats the current point', async () => {
    fetchSpy.mockImplementation(async () => evaluated(TWO_DAYS))
    const { view, pushState, replaceState } = await open('/localizacions/?ref=menu#utm=a%20b')

    await confirm(view)
    expect(address()).toBe('/localizacions/?ref=menu#lat=42.8806&lon=-8.5457&durationHours=2&utm=a%20b')
    expect(history.state).toEqual(HISTORY_STATE)

    await view.get('#location-day').setValue('2026-10-22')
    await confirm(view)

    expect(pushState).toHaveBeenCalledTimes(2)
    expect(address()).toBe('/localizacions/?ref=menu#lat=42.8806&lon=-8.5457&durationHours=2&utm=a%20b')
    expect(replaceState).toHaveBeenCalledTimes(1)
    expect(fetchSpy).toHaveBeenCalledTimes(2)
  })

  it('writes nothing for draft edits, an invalid confirmation or a duration chosen before any confirmation', async () => {
    const { view, pushState, replaceState } = await open('/localizacions/')

    await view.get('#location-latitude').setValue('42,88')
    await view.get('#location-duration').setValue('4')
    await view.get('form').trigger('submit')
    await flushPromises()

    expect(pushState).not.toHaveBeenCalled()
    expect(replaceState).not.toHaveBeenCalled()
    expect(fetchSpy).not.toHaveBeenCalled()
    expect(address()).toBe('/localizacions/')
  })

  it('replaces the entry when the duration of a confirmed point changes, consulting once and ignoring drafts', async () => {
    fetchSpy.mockImplementation(async () => evaluated(TWO_DAYS))
    const { view, pushState, replaceState } = await open('/es/localizaciones/')
    await confirm(view)

    await view.get('#location-latitude').setValue('43,1')
    await view.get('#location-duration').setValue('6')
    await flushPromises()

    expect(pushState).toHaveBeenCalledTimes(1)
    expect(replaceState).toHaveBeenCalledTimes(1)
    expect(address()).toBe('/es/localizaciones/#lat=42.8806&lon=-8.5457&durationHours=6')
    expect(history.state).toEqual(HISTORY_STATE)
    expect(fetchSpy).toHaveBeenCalledTimes(2)
    expect(JSON.parse(await fetchSpy.mock.calls[1]![0].text())).toEqual({ ...SELECTED, durationHours: 6 })
  })

  it('replaces the entry with a chosen day without consulting, never writing the automatic first day', async () => {
    fetchSpy.mockImplementation(async () => evaluated(TWO_DAYS))
    const { view, pushState, replaceState } = await open('/localizacions/')
    await confirm(view)

    expect(shownDay(view)).toBe('2026-10-21')
    expect(replaceState).not.toHaveBeenCalled()

    await view.get('#location-day').setValue('2026-10-22')

    expect(replaceState).toHaveBeenCalledTimes(1)
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=2&date=2026-10-22')
    expect(pushState).toHaveBeenCalledTimes(1)
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it('writes nothing when copying the link or retrying a failure', async () => {
    vi.spyOn(navigator, 'clipboard', 'get').mockReturnValue({ writeText: vi.fn().mockResolvedValue(undefined) } as unknown as Clipboard)
    fetchSpy.mockResolvedValueOnce(evaluated({ status: 'temporary_failure' })).mockResolvedValueOnce(evaluated(TWO_DAYS))
    const { view, pushState, replaceState } = await open('/localizacions/')
    await confirm(view)

    await view.get('[data-retry]').trigger('click')
    await flushPromises()
    await view.get('[data-share] button').trigger('click')
    await flushPromises()

    expect(fetchSpy).toHaveBeenCalledTimes(2)
    expect(pushState).toHaveBeenCalledTimes(1)
    expect(replaceState).not.toHaveBeenCalled()
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=2')
  })
})

describe('an explicit day across a duration change', () => {
  it('stays in the address through loading and a temporary failure, then is kept when still available', async () => {
    const pending = controlledRequests()
    const { view } = await open('/localizacions/')
    await confirm(view)
    pending[0]!.settle(evaluated(TWO_DAYS))
    await flushPromises()
    await view.get('#location-day').setValue('2026-10-22')

    await view.get('#location-duration').setValue('4')
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22')
    pending[1]!.settle(evaluated({ status: 'temporary_failure' }, 4))
    await flushPromises()
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22')

    await view.get('[data-retry]').trigger('click')
    pending[2]!.settle(evaluated(ready(4, '2026-10-21T10:00:00Z', '2026-10-22T10:00:00Z'), 4))
    await flushPromises()

    expect(shownDay(view)).toBe('2026-10-22')
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22')
    expect(fetchSpy).toHaveBeenCalledTimes(3)
  })

  it('is removed with an explanation when the accepted evaluation no longer offers it', async () => {
    fetchSpy
      .mockResolvedValueOnce(evaluated(TWO_DAYS))
      .mockResolvedValueOnce(evaluated(ready(6, '2026-10-21T10:00:00Z'), 6))
    const { view, replaceState } = await open('/localizacions/')
    await confirm(view)
    await view.get('#location-day').setValue('2026-10-22')

    await view.get('#location-duration').setValue('6')
    await flushPromises()

    expect(shownDay(view)).toBe('2026-10-21')
    expect(dayStatus(view)).toContain('O día seleccionado antes xa non ten xanelas candidatas.')
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=6')
    expect(replaceState).toHaveBeenCalledTimes(3)
    expect(fetchSpy).toHaveBeenCalledTimes(2)
  })

  it('is removed when the accepted evaluation has no candidate windows', async () => {
    fetchSpy
      .mockResolvedValueOnce(evaluated(TWO_DAYS))
      .mockResolvedValueOnce(evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT, candidates: [] }, 6))
    const { view } = await open('/localizacions/')
    await confirm(view)
    await view.get('#location-day').setValue('2026-10-22')

    await view.get('#location-duration').setValue('6')
    await flushPromises()

    expect(view.find('#location-day').exists()).toBe(false)
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=6')
    expect(fetchSpy).toHaveBeenCalledTimes(2)
  })
})
