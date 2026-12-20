import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Locale } from '../app/i18n/messages'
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

const OTHER = { latitude: 43.1, longitude: -8.2 }

function evaluated(evaluation: Fields, durationHours = 2, selected = SELECTED): Response {
  const body = { selected, durationHours, consultedAt: '2026-10-21T09:12:00Z', evaluation }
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
async function open(address: string, locale?: Locale) {
  history.replaceState(HISTORY_STATE, '', address)
  const view = wrapper = mount(LocationConsultation, { attachTo: document.body, props: locale === undefined ? {} : { locale } })
  await flushPromises()
  return { view, pushState: vi.spyOn(history, 'pushState'), replaceState: vi.spyOn(history, 'replaceState') }
}

async function confirm(view: VueWrapper, latitude = '42,8806', longitude = '-8,5457') {
  await view.get('#location-latitude').setValue(latitude)
  await view.get('#location-longitude').setValue(longitude)
  await view.get('[data-coordinate-form]').trigger('submit')
  await flushPromises()
}

const address = () => `${location.pathname}${location.search}${location.hash}`
const shownDay = (view: VueWrapper) => view.get('#location-day button[aria-pressed="true"]').attributes('data-day-date')
const dayStatus = (view: VueWrapper) => view.get('[data-day-status]').text()

describe('writing a confirmed location selection into the address', () => {
  it('pushes one entry per valid confirmation without a date, also when it repeats the current point', async () => {
    fetchSpy.mockImplementation(async () => evaluated(TWO_DAYS))
    const { view, pushState, replaceState } = await open('/localizacions/?ref=menu#utm=a%20b')

    await confirm(view)
    expect(address()).toBe('/localizacions/?ref=menu#lat=42.8806&lon=-8.5457&durationHours=2&utm=a%20b')
    expect(history.state).toEqual(HISTORY_STATE)

    await view.get('#location-day button[data-day-date="2026-10-22"]').trigger('click')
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
    await view.get('[data-coordinate-form]').trigger('submit')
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

    await view.get('#location-day button[data-day-date="2026-10-22"]').trigger('click')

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
    await view.get('#location-day button[data-day-date="2026-10-22"]').trigger('click')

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
    await view.get('#location-day button[data-day-date="2026-10-22"]').trigger('click')

    await view.get('#location-duration').setValue('6')
    await flushPromises()

    expect(shownDay(view)).toBe('2026-10-21')
    expect(dayStatus(view)).toContain('O día seleccionado antes xa non ten tramos dispoñibles.')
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
    await view.get('#location-day button[data-day-date="2026-10-22"]').trigger('click')

    await view.get('#location-duration').setValue('6')
    await flushPromises()

    expect(view.find('#location-day').exists()).toBe(false)
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=6')
    expect(fetchSpy).toHaveBeenCalledTimes(2)
  })
})

const once = (type: 'popstate' | 'hashchange') => new Promise<void>((resolve) => {
  addEventListener(type, () => resolve(), { once: true })
})

/** Traverses history, waiting for its popstate and, when the fragment changes, its companion hashchange. */
async function traverse(step: 'back' | 'forward', hashChanges = true) {
  const events = hashChanges ? [once('popstate'), once('hashchange')] : [once('popstate')]
  history[step]()
  await Promise.all(events)
  await flushPromises()
}

const drafts = (view: VueWrapper) => [view.get<HTMLInputElement>('#location-latitude').element.value, view.get<HTMLInputElement>('#location-longitude').element.value]
const duration = (view: VueWrapper) => view.get<HTMLSelectElement>('#location-duration').element.value
const requested = async (call: number) => JSON.parse(await fetchSpy.mock.calls[call]![0].text())

describe('restoring address entries', () => {
  it('restores each traversed point once, discarding drafts and the previous result, without writing history', async () => {
    fetchSpy.mockImplementation(async () => evaluated(TWO_DAYS))
    const { view, pushState, replaceState } = await open('/localizacions/')
    await confirm(view)
    await view.get('#location-duration').setValue('4')
    await confirm(view, '43,1', '-8,2')
    await view.get('#location-latitude').setValue('44')

    await traverse('back')

    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=4')
    expect(drafts(view)).toEqual(['42.8806', '-8.5457'])
    expect(duration(view)).toBe('4')
    expect(fetchSpy).toHaveBeenCalledTimes(4)
    expect(await requested(3)).toEqual({ ...SELECTED, durationHours: 4 })

    await traverse('forward')

    expect(drafts(view)).toEqual(['43.1', '-8.2'])
    expect(duration(view)).toBe('4')
    expect(fetchSpy).toHaveBeenCalledTimes(5)
    expect(await requested(4)).toEqual({ latitude: 43.1, longitude: -8.2, durationHours: 4 })
    expect(pushState).toHaveBeenCalledTimes(2)
    expect(replaceState).toHaveBeenCalledTimes(1)
  })

  it('consults again when traversing between two entries with the same address', async () => {
    fetchSpy.mockImplementation(async () => evaluated(TWO_DAYS))
    const { view } = await open('/localizacions/')
    await confirm(view)
    await confirm(view)

    await traverse('back', false)

    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=2')
    expect(fetchSpy).toHaveBeenCalledTimes(3)
  })

  it('handles an external fragment change once, ignoring its companion and stale events', async () => {
    fetchSpy.mockImplementation(async () => evaluated(TWO_DAYS))
    const { view } = await open('/localizacions/')
    const oldURL = location.href

    // A browser fragment navigation: the entry changes, then popstate and its companion hashchange follow.
    history.pushState(HISTORY_STATE, '', '/localizacions/#lat=42.8806&lon=-8.5457&durationHours=6')
    dispatchEvent(new PopStateEvent('popstate', { state: HISTORY_STATE }))
    dispatchEvent(new HashChangeEvent('hashchange', { oldURL, newURL: location.href }))
    dispatchEvent(new HashChangeEvent('hashchange', { oldURL: location.href, newURL: oldURL }))
    await flushPromises()

    expect(drafts(view)).toEqual(['42.8806', '-8.5457'])
    expect(duration(view)).toBe('6')
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it('clears the consultation on a plain entry, so late outcomes and copy feedback cannot repopulate it', async () => {
    let copied!: () => void
    vi.spyOn(navigator, 'clipboard', 'get').mockReturnValue({
      writeText: () => new Promise<void>((resolve) => { copied = resolve }),
    } as unknown as Clipboard)
    const pending = controlledRequests()
    const { view, replaceState } = await open('/localizacions/')
    await confirm(view)
    pending[0]!.settle(evaluated({ status: 'temporary_failure' }))
    await flushPromises()
    await view.get('[data-retry]').trigger('click')
    await view.get('[data-share] button').trigger('click')
    await view.get('#location-duration').setValue('6')
    await view.get('#location-latitude').setValue('44')

    await traverse('back')
    pending[2]!.settle(evaluated(TWO_DAYS, 6))
    copied()
    await flushPromises()

    expect(address()).toBe('/localizacions/')
    expect(drafts(view)).toEqual(['', ''])
    expect(duration(view)).toBe('2')
    expect(view.get('[data-consultation-status]').text()).toBe('')
    expect(view.get('[data-link-status]').text()).toBe('')
    expect(view.get('[data-share-status]').text()).toBe('')
    expect(view.find('[data-confirmed-point]').exists()).toBe(false)
    expect(view.find('[data-retry]').exists()).toBe(false)
    expect(view.find('#location-day').exists()).toBe(false)
    expect(fetchSpy).toHaveBeenCalledTimes(3)
    expect(replaceState).toHaveBeenCalledTimes(1)
  })

  it('restores an explicit duration without a point and repairs a malformed entry with its notice', async () => {
    fetchSpy.mockImplementation(async () => evaluated(TWO_DAYS))
    const { view, pushState } = await open('/localizacions/')
    history.pushState(HISTORY_STATE, '', '/localizacions/#durationHours=6&utm=x')
    history.pushState(HISTORY_STATE, '', '/localizacions/#lat=99&lon=-8.5&durationHours=4')
    await confirm(view)
    pushState.mockClear()
    const replaceState = vi.spyOn(history, 'replaceState')

    await traverse('back')

    expect(address()).toBe('/localizacions/#durationHours=4')
    expect(view.get('[data-link-status]').text()).toContain('coordenadas incompletas ou non válidas')
    expect(drafts(view)).toEqual(['', ''])
    expect(duration(view)).toBe('4')
    expect(view.find('[data-confirmed-point]').exists()).toBe(false)
    expect(replaceState).toHaveBeenCalledTimes(1)

    await traverse('back')

    expect(address()).toBe('/localizacions/#durationHours=6&utm=x')
    expect(view.get('[data-link-status]').text()).toBe('')
    expect(duration(view)).toBe('6')
    expect(replaceState).toHaveBeenCalledTimes(1)
    expect(pushState).not.toHaveBeenCalled()
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it('lets the restored day win over the remembered day of the same point', async () => {
    fetchSpy.mockImplementation(async () => evaluated(TWO_DAYS))
    const { view } = await open('/localizacions/')
    history.pushState(HISTORY_STATE, '', '/localizacions/#lat=42.8806&lon=-8.5457&durationHours=2')
    history.pushState(HISTORY_STATE, '', '/localizacions/#lat=42.8806&lon=-8.5457&durationHours=2&date=2026-10-22')

    await traverse('back')
    expect(shownDay(view)).toBe('2026-10-21')
    await traverse('forward')
    expect(shownDay(view)).toBe('2026-10-22')
    await traverse('back')

    expect(shownDay(view)).toBe('2026-10-21')
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=2')
    expect(fetchSpy).toHaveBeenCalledTimes(3)
  })

  it('falls back to the first day with an explanation when a restored date is no longer offered', async () => {
    fetchSpy
      .mockResolvedValueOnce(evaluated(TWO_DAYS))
      .mockResolvedValueOnce(evaluated(TWO_DAYS))
      .mockResolvedValueOnce(evaluated(ready(2, '2026-10-21T10:00:00Z')))
    const { view } = await open('/localizacions/')
    await confirm(view)
    await view.get('#location-day button[data-day-date="2026-10-22"]').trigger('click')
    await confirm(view, '43,1', '-8,2')

    await traverse('back')

    expect(shownDay(view)).toBe('2026-10-21')
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=2')
    expect(view.get('[data-link-status]').text()).toContain('non ten xanelas candidatas')
  })

  it('ignores traversals to another locale page and stops listening once unmounted', async () => {
    fetchSpy.mockImplementation(async () => evaluated(TWO_DAYS))
    const { view } = await open('/localizacions/')
    history.pushState(HISTORY_STATE, '', '/es/localizaciones/#lat=42.8806&lon=-8.5457&durationHours=2')
    history.pushState(HISTORY_STATE, '', '/localizacions/#lat=43.1&lon=-8.2&durationHours=2')

    await traverse('back')
    expect(fetchSpy).not.toHaveBeenCalled()
    expect(drafts(view)).toEqual(['', ''])

    view.unmount()
    wrapper = undefined
    await traverse('forward')
    expect(fetchSpy).not.toHaveBeenCalled()
  })
})

const LATE_OUTCOMES: Array<[string, () => Response]> = [
  ['success', () => evaluated(ready(2, '2026-10-25T10:00:00Z'), 2, OTHER)],
  ['refusal', () => new Response(JSON.stringify({ code: 'outside_galicia' }), { status: 422, headers: { 'Content-Type': 'application/json' } })],
  ['failure', () => new Response('nope', { status: 500 })],
]

describe('work left behind by a traversal', () => {
  it.each(LATE_OUTCOMES)('ignores a late %s of the abandoned point, leaving the restored selection, address and focus', async (_, late) => {
    const pending = controlledRequests()
    const { view, replaceState } = await open('/localizacions/')
    await confirm(view)
    pending[0]!.settle(evaluated(TWO_DAYS))
    await confirm(view, '43,1', '-8,2')
    const focused = view.get<HTMLInputElement>('#location-longitude').element
    focused.focus()

    await traverse('back')
    pending[1]!.settle(late())
    await flushPromises()
    expect(view.get('[data-consultation-status]').text()).not.toMatch(/Galicia|Téntao/)
    expect(view.find('#location-day').exists()).toBe(false)
    pending[2]!.settle(evaluated(TWO_DAYS))
    await flushPromises()

    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=2')
    expect(drafts(view)).toEqual(['42.8806', '-8.5457'])
    expect(shownDay(view)).toBe('2026-10-21')
    expect(view.find('[data-retry]').exists()).toBe(false)
    expect(document.activeElement).toBe(focused)
    expect(fetchSpy).toHaveBeenCalledTimes(3)
    expect(replaceState).not.toHaveBeenCalled()
  })

  it('lets no pending linked-day resolution repair the entry reached afterwards', async () => {
    const pending = controlledRequests()
    const { view, replaceState } = await open('/localizacions/')
    history.pushState(HISTORY_STATE, '', '/localizacions/#lat=42.8806&lon=-8.5457&durationHours=2&date=2026-10-22')
    history.pushState(HISTORY_STATE, '', '/localizacions/#lat=43.1&lon=-8.2&durationHours=2')

    await traverse('back')
    await traverse('forward')
    pending[0]!.settle(evaluated(ready(2, '2026-10-21T10:00:00Z')))
    await flushPromises()
    expect(view.find('#location-day').exists()).toBe(false)
    pending[1]!.settle(evaluated(TWO_DAYS, 2, OTHER))
    await flushPromises()

    expect(address()).toBe('/localizacions/#lat=43.1&lon=-8.2&durationHours=2')
    expect(view.get('[data-link-status]').text()).toBe('')
    expect(shownDay(view)).toBe('2026-10-21')
    expect(replaceState).not.toHaveBeenCalled()
    expect(fetchSpy).toHaveBeenCalledTimes(2)
  })

  it('drops pending copy feedback when a traversal restores another point', async () => {
    let refuse!: () => void
    vi.spyOn(navigator, 'clipboard', 'get').mockReturnValue({
      writeText: () => new Promise<void>((_, reject) => { refuse = () => reject(new Error('denied')) }),
    } as unknown as Clipboard)
    fetchSpy.mockImplementation(async () => evaluated(TWO_DAYS))
    const { view } = await open('/localizacions/')
    await confirm(view)
    await confirm(view, '43,1', '-8,2')
    await view.get('[data-share] button').trigger('click')

    await traverse('back')
    refuse()
    await flushPromises()

    expect(view.get('[data-share-status]').text()).toBe('')
    expect(drafts(view)).toEqual(['42.8806', '-8.5457'])
    expect(fetchSpy).toHaveBeenCalledTimes(3)
  })

  it('shows the availability current at the traversal, not the one the entry had when written', async () => {
    fetchSpy
      .mockResolvedValueOnce(evaluated(TWO_DAYS))
      .mockResolvedValueOnce(evaluated(TWO_DAYS))
      .mockResolvedValueOnce(evaluated({ ...ready(2, '2026-10-22T10:00:00Z', '2026-10-23T10:00:00Z'), forecast: { ...RUN, referenceTime: '2026-10-22T00:00:00Z' } }))
    const { view, pushState, replaceState } = await open('/localizacions/')
    await confirm(view)
    await confirm(view, '43,1', '-8,2')

    await traverse('back')

    const days = view.findAll('#location-day button').map((option) => option.attributes('data-day-date'))
    expect(days).toEqual(['2026-10-22', '2026-10-23'])
    expect(shownDay(view)).toBe('2026-10-22')
    expect(view.get('[data-link-status]').text()).toBe('')
    expect(fetchSpy).toHaveBeenCalledTimes(3)
    expect(pushState).toHaveBeenCalledTimes(2)
    expect(replaceState).not.toHaveBeenCalled()
  })

  it('restores Spanish entries, explaining a repaired one in Spanish', async () => {
    fetchSpy.mockImplementation(async () => evaluated(TWO_DAYS))
    const { view, replaceState } = await open('/es/localizaciones/', 'es')
    history.pushState(HISTORY_STATE, '', '/es/localizaciones/#lon=-8.5457&durationHours=4')
    history.pushState(HISTORY_STATE, '', '/es/localizaciones/#lat=42.8806&lon=-8.5457&durationHours=6')
    await confirm(view, '43,1', '-8,2')

    await traverse('back')
    expect(drafts(view)).toEqual(['42.8806', '-8.5457'])
    expect(duration(view)).toBe('6')
    expect(fetchSpy).toHaveBeenCalledTimes(2)

    await traverse('back')
    expect(address()).toBe('/es/localizaciones/#durationHours=4')
    expect(view.get('[data-link-status]').text()).toBe('El enlace tenía unas coordenadas incompletas o no válidas, así que no se ha consultado ningún punto y se han quitado del enlace.')
    expect(view.find('[data-confirmed-point]').exists()).toBe(false)
    expect(replaceState).toHaveBeenCalledTimes(1)
    expect(fetchSpy).toHaveBeenCalledTimes(2)
  })
})
