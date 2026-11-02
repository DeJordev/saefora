import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Coordinate, LocationDurationHours, LocationEvaluationOutcome } from '../generated/types.gen'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import { requestLocationEvaluation, type LocationRequestOutcome } from '../app/locationexperience/location-request'

vi.mock('../app/locationexperience/location-request', () => ({ requestLocationEvaluation: vi.fn() }))

const A = { latitude: 42.8806, longitude: -8.5457 }
const B = { latitude: 43.3623, longitude: -8.4115 }
const DAYS = ['2026-10-21', '2026-10-22']
const FIRST_TIME = '2026-10-21T09:00:00Z'
const NEXT_TIME = '2026-10-21T13:00:00Z'
const LATER_TIME = '2026-10-21T16:00:00Z'
// The same instants as Madrid local times, written independently of the formatter.
const FIRST_SHOWN = '21/10/2026, 11:00 (UTC+02:00)'
const NEXT_SHOWN = '21/10/2026, 15:00 (UTC+02:00)'
const LATER_SHOWN = '21/10/2026, 18:00 (UTC+02:00)'
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 32_400, warnings: [] }
const NEXT_RUN = { ...RUN, referenceTime: '2026-10-21T12:00:00Z', runAgeSeconds: 3_600 }
const HISTORY_STATE = { owner: 'router', position: 3 }
const PATH = '/localizacions/'

let wrapper: VueWrapper | undefined
let writeText: ReturnType<typeof vi.fn>
let pending: Array<{
  coordinate: Coordinate
  hours: LocationDurationHours
  signal: AbortSignal
  settle: (outcome: LocationRequestOutcome) => void
}>

function evaluated(evaluation: LocationEvaluationOutcome, consultedAt: string, coordinate = A, hours: LocationDurationHours = 2): LocationRequestOutcome {
  return { kind: 'evaluated', response: { selected: coordinate, durationHours: hours, consultedAt, evaluation } }
}

function ready(dates = DAYS, consultedAt = FIRST_TIME, coordinate = A, hours: LocationDurationHours = 2, forecast = RUN): LocationRequestOutcome {
  return evaluated({
    status: 'ready', policyVersion: 'hiking-2026-10', forecast,
    point: { forecastCoordinate: coordinate, effectivePoints: [] },
    candidates: dates.map((date) => ({
      start: `${date}T10:00:00Z`, end: `${date}T${10 + hours}:00:00Z`, category: 'favorable',
      indicators: (['precipitation', 'wind', 'temperature', 'daylight'] as const).map((indicator) => ({ indicator, category: 'favorable', absences: [] })),
      snowAbsences: [], snowReadings: [], warnings: [],
    })),
  }, consultedAt, coordinate, hours)
}

const temporary = (consultedAt = NEXT_TIME, coordinate = A, hours: LocationDurationHours = 2) => evaluated({ status: 'temporary_failure' }, consultedAt, coordinate, hours)

const LATE = [
  ['success', ready(['2026-10-25'], NEXT_TIME, A, 2, NEXT_RUN)],
  ['refusal', { kind: 'refused', code: 'outside_galicia' }],
  ['failure', { kind: 'failed', cause: 'network' }],
] as const satisfies ReadonlyArray<readonly [string, LocationRequestOutcome]>

beforeEach(() => {
  pending = []
  // Deliberately ignores abort: the mounted owner must reject obsolete outcomes itself.
  vi.mocked(requestLocationEvaluation).mockImplementation((coordinate, signal, hours = 2) => new Promise((settle) => {
    pending.push({ coordinate, hours, signal, settle })
  }))
  writeText = vi.fn().mockResolvedValue(undefined)
  vi.spyOn(navigator, 'clipboard', 'get').mockReturnValue({ writeText } as unknown as Clipboard)
})

afterEach(() => {
  vi.useRealTimers()
  wrapper?.unmount()
  wrapper = undefined
  vi.clearAllMocks()
  vi.restoreAllMocks()
  history.replaceState(null, '', '/')
})

async function settle(index: number, outcome: LocationRequestOutcome) {
  pending[index]!.settle(outcome)
  await flushPromises()
}

/** Mounts at `hash` with router-owned state and settles each consultation the entry or confirmation starts. */
async function open(hash: string) {
  history.replaceState(HISTORY_STATE, '', `${PATH}${hash}`)
  wrapper = mount(LocationConsultation, { attachTo: document.body })
  await flushPromises()
  return wrapper
}

async function confirm(view: VueWrapper, point: Coordinate) {
  await view.get('#location-latitude').setValue(String(point.latitude))
  await view.get('#location-longitude').setValue(String(point.longitude))
  ;(view.get('button[type="submit"]').element as HTMLButtonElement).focus()
  await view.get('form').trigger('submit')
  await flushPromises()
}

async function duration(view: VueWrapper, hours: number) {
  const control = view.get('#location-duration')
  ;(control.element as HTMLSelectElement).focus()
  await control.setValue(String(hours))
  await flushPromises()
}

async function activate(view: VueWrapper, control: '[data-refresh]' | '[data-retry]') {
  const button = view.get(control)
  ;(button.element as HTMLButtonElement).focus()
  await button.trigger('click')
  await flushPromises()
}

async function copy(view: VueWrapper) {
  await view.get('[data-share] button').trigger('click')
  await flushPromises()
}

const once = (type: 'popstate' | 'hashchange') => new Promise<void>((resolve) => {
  addEventListener(type, () => resolve(), { once: true })
})

async function back() {
  const events = [once('popstate'), once('hashchange')]
  history.back()
  await Promise.all(events)
  await flushPromises()
}

const address = () => `${location.pathname}${location.search}${location.hash}`
const context = (view: VueWrapper) => view.find('[data-consultation-context]')
const shownDay = (view: VueWrapper) => (view.find('#location-day').exists() ? (view.get('#location-day').element as HTMLSelectElement).value : undefined)
const snapshot = (view: VueWrapper) => ({ html: view.html(), url: location.href, state: history.state, focus: document.activeElement })
const requests = () => pending.map(({ coordinate, hours }) => [coordinate, hours])

interface Transition {
  name: string
  /** The entry the page opens before confirming A. */
  initial: string
  act: (view: VueWrapper) => Promise<void>
  /** Every request: B's entry if any, A, A's refresh, then the transition's own or, without one, A confirmed again. */
  expected: Array<[Coordinate, number]>
}

const TRANSITIONS: Transition[] = [
  { name: 'point replacement', initial: '', act: (view) => confirm(view, B), expected: [[A, 2], [A, 2], [B, 2]] },
  { name: '2/4/2 duration change', initial: '', act: async (view) => { await duration(view, 4); await duration(view, 2) },
    expected: [[A, 2], [A, 2], [A, 4], [A, 2]] },
  { name: 'traversal to another point', initial: '#lat=43.3623&lon=-8.4115&durationHours=2', act: back,
    expected: [[B, 2], [A, 2], [A, 2], [B, 2]] },
  { name: 'traversal to a plain entry', initial: '', act: back, expected: [[A, 2], [A, 2], [A, 2]] },
]

// AC 7/13/14/15: a refresh superseded by a transition settles nothing and leaves no baseline behind.
describe.each(TRANSITIONS)('refresh superseded by $name', ({ initial, act, expected }) => {
  it.each(LATE)('ignores its late %s and never restores the discarded result', async (_, outcome) => {
    const view = await open(initial)
    if (initial !== '') await settle(0, ready([DAYS[0]!], FIRST_TIME, B))
    await confirm(view, A)
    await settle(pending.length - 1, ready())
    await view.get('#location-day').setValue(DAYS[1])
    await activate(view, '[data-refresh]')
    const refresh = pending.length - 1
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(`${location.origin}${PATH}#lat=42.8806&lon=-8.5457&durationHours=2&date=${DAYS[1]}`)

    await act(view)
    expect(pending[refresh]!.signal.aborted).toBe(true)
    expect(context(view).exists()).toBe(false)
    expect(view.find('[data-previous-result]').exists()).toBe(false)
    const shown = snapshot(view)
    const push = vi.spyOn(history, 'pushState')
    const replace = vi.spyOn(history, 'replaceState')
    await settle(refresh, outcome)

    expect(snapshot(view)).toEqual(shown)
    expect(push).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
    expect(writeText).toHaveBeenCalledTimes(1)
    if (pending.length === refresh + 1) await confirm(view, A)
    const latest = pending[pending.length - 1]!
    await settle(pending.length - 1, temporary(LATER_TIME, latest.coordinate, latest.hours))

    expect(requests()).toEqual(expected)
    expect(view.find('[data-previous-result]').exists()).toBe(false)
    expect(context(view).text()).toContain(LATER_SHOWN)
    expect(context(view).text()).not.toContain(FIRST_SHOWN)
    expect(shownDay(view)).toBeUndefined()
    expect(view.find('[data-refresh]').exists()).toBe(false)
    expect(view.find('[data-retry]').exists()).toBe(true)
  })
})

describe('refresh pending at unmount', () => {
  it.each(LATE)('ignores its late %s without repairing the URL, copying or reporting', async (_, outcome) => {
    const view = await open('#lat=42.8806&lon=-8.5457&durationHours=2&date=2026-10-22')
    await settle(0, ready())
    await activate(view, '[data-refresh]')
    const warn = vi.spyOn(console, 'warn')
    const error = vi.spyOn(console, 'error')
    view.unmount()
    wrapper = undefined
    const url = location.href
    const focus = document.activeElement
    const replace = vi.spyOn(history, 'replaceState')

    await settle(1, outcome)

    expect(pending[1]!.signal.aborted).toBe(true)
    expect(location.href).toBe(url)
    expect(replace).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(focus)
    expect(document.querySelector('[data-share]')).toBeNull()
    expect(writeText).not.toHaveBeenCalled()
    expect(warn).not.toHaveBeenCalled()
    expect(error).not.toHaveBeenCalled()
  })
})

const NO_HORIZON: LocationEvaluationOutcome = {
  status: 'no_forecast', reason: 'no_horizon', policyVersion: 'hiking-2026-10', forecast: NEXT_RUN,
  point: { forecastCoordinate: A, effectivePoints: [] }, candidates: [],
}

// AC 11 under refresh: only an accepted replacement may remove an explicit date, by replacement.
describe('address writes settled by a refresh', () => {
  it.each([
    ['chosen day kept by a success', 'choice', ready(DAYS, NEXT_TIME, A, 2, NEXT_RUN), DAYS[1], 0, `&date=${DAYS[1]}`],
    ['chosen day lost by a success', 'choice', ready([DAYS[0]!], NEXT_TIME, A, 2, NEXT_RUN), DAYS[0], 1, ''],
    ['chosen day lost by an empty success', 'choice', evaluated(NO_HORIZON, NEXT_TIME), undefined, 1, ''],
    ['chosen day kept by a temporary failure', 'choice', temporary(), DAYS[1], 0, `&date=${DAYS[1]}`],
    ['chosen day kept by a network failure', 'choice', { kind: 'failed', cause: 'network' }, DAYS[1], 0, `&date=${DAYS[1]}`],
    ['linked day lost by a success', 'link', ready([DAYS[0]!], NEXT_TIME, A, 2, NEXT_RUN), DAYS[0], 1, ''],
    ['linked day kept by a busy refusal', 'link', { kind: 'refused', code: 'busy' }, DAYS[1], 0, `&date=${DAYS[1]}`],
    ['automatic day lost by a success', 'automatic', ready(['2026-10-23'], NEXT_TIME, A, 2, NEXT_RUN), '2026-10-23', 0, ''],
  ] as const satisfies ReadonlyArray<readonly [string, string, LocationRequestOutcome, string | undefined, number, string]>)(
    'with the %s',
    async (_, origin, outcome, day, replacements, date) => {
      const link = '#lat=42.8806&lon=-8.5457&durationHours=2&ref=a%20b'
      const view = await open(origin === 'link' ? `${link}&date=${DAYS[1]}` : link)
      await settle(0, ready())
      if (origin === 'choice') await view.get('#location-day').setValue(DAYS[1])
      expect(shownDay(view)).toBe(origin === 'automatic' ? DAYS[0] : DAYS[1])
      const push = vi.spyOn(history, 'pushState')
      const replace = vi.spyOn(history, 'replaceState')

      await activate(view, '[data-refresh]')
      expect(replace).not.toHaveBeenCalled()
      await settle(1, outcome)

      expect(pending).toHaveLength(2)
      expect(shownDay(view)).toBe(day)
      expect(push).not.toHaveBeenCalled()
      expect(replace).toHaveBeenCalledTimes(replacements)
      expect(address()).toBe(origin === 'link'
        ? `${PATH}#lat=42.8806&lon=-8.5457&durationHours=2&ref=a%20b${date}`
        : `${PATH}#lat=42.8806&lon=-8.5457&durationHours=2${date}&ref=a%20b`)
      expect(history.state).toEqual(HISTORY_STATE)
    },
  )

  it('shares the retained day while pending and only the current day after the replacement', async () => {
    const view = await open('#lat=42.8806&lon=-8.5457&durationHours=2')
    await settle(0, ready())
    await view.get('#location-day').setValue(DAYS[1])
    await activate(view, '[data-refresh]')
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(`${location.origin}${PATH}#lat=42.8806&lon=-8.5457&durationHours=2&date=${DAYS[1]}`)

    await settle(1, evaluated(NO_HORIZON, NEXT_TIME))
    expect(context(view).text()).toContain(NEXT_SHOWN)
    await copy(view)

    expect(writeText).toHaveBeenLastCalledWith(`${location.origin}${PATH}#lat=42.8806&lon=-8.5457&durationHours=2`)
    expect(pending).toHaveLength(2)
  })
})

describe('refresh without polling', () => {
  it('starts nothing while time passes and exactly one request per admitted activation', async () => {
    const view = await open('#lat=42.8806&lon=-8.5457&durationHours=2')
    await settle(0, ready())
    vi.useFakeTimers({ toFake: ['setTimeout', 'setInterval', 'Date'] })
    vi.advanceTimersByTime(24 * 3_600_000)
    expect(pending).toHaveLength(1)

    await activate(view, '[data-refresh]')
    await activate(view, '[data-refresh]')
    expect(pending).toHaveLength(2)
    await settle(1, temporary())
    vi.advanceTimersByTime(24 * 3_600_000)
    expect(pending).toHaveLength(2)
    expect(context(view).text()).toContain(FIRST_SHOWN)

    await activate(view, '[data-retry]')
    await activate(view, '[data-retry]')
    vi.advanceTimersByTime(24 * 3_600_000)
    expect(pending).toHaveLength(3)
    await settle(2, ready(DAYS, LATER_TIME, A, 2, NEXT_RUN))
    vi.advanceTimersByTime(24 * 3_600_000)

    expect(pending).toHaveLength(3)
    expect(context(view).text()).toContain(LATER_SHOWN)
    expect(requests()).toEqual([[A, 2], [A, 2], [A, 2]])
  })
})
