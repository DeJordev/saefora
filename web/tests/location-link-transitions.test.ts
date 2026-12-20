import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Coordinate, LocationDurationHours } from '../generated/types.gen'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import { requestLocationEvaluation, type LocationRequestOutcome } from '../app/locationexperience/location-request'

vi.mock('../app/locationexperience/location-request', () => ({ requestLocationEvaluation: vi.fn() }))

const A = { latitude: 42.8806, longitude: -8.5457 }
const B = { latitude: 43.3623, longitude: -8.4115 }
const DAYS = ['2026-10-21', '2026-10-22']
const shareButton = '[data-share] button'
const state = { owner: 'router', position: 3 }
let wrapper: VueWrapper | undefined
let writeText: ReturnType<typeof vi.fn>
let pending: Array<{
  coordinate: Coordinate
  hours: LocationDurationHours
  signal: AbortSignal
  settle: (outcome: LocationRequestOutcome) => void
}>

function ready(coordinate = A, hours: LocationDurationHours = 2, dates = DAYS): LocationRequestOutcome {
  return {
    kind: 'evaluated',
    response: {
      selected: coordinate, durationHours: hours, consultedAt: '2026-10-21T09:00:00Z',
      evaluation: {
        status: 'ready', policyVersion: 'hiking-2026-10',
        forecast: { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 0, warnings: [] },
        point: { forecastCoordinate: coordinate, effectivePoints: [] },
        candidates: dates.map((date) => ({
          start: `${date}T10:00:00Z`, end: `${date}T${10 + hours}:00:00Z`, category: 'favorable',
          indicators: (['precipitation', 'wind', 'temperature', 'daylight'] as const).map((indicator) => ({
            indicator, category: 'favorable', absences: [],
          })),
          snowAbsences: [], snowReadings: [], warnings: [],
        })),
      },
    },
  }
}

const OUTCOMES = [
  ['success', ready(A, 2, ['2026-10-25'])],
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
  wrapper?.unmount()
  wrapper = undefined
  vi.clearAllMocks()
  vi.restoreAllMocks()
  history.replaceState(null, '', '/')
})

async function open(locale: 'gl' | 'es' = 'gl') {
  const path = locale === 'gl' ? '/localizacions/' : '/es/localizaciones/'
  history.replaceState(state, '', `${path}?ref=menu#lat=42.8806&lon=-8.5457&durationHours=bad&date=2026-10-22&other=a%20b`)
  wrapper = mount(LocationConsultation, { attachTo: document.body, props: { locale } })
  await flushPromises()
  return wrapper
}

async function settle(index: number, outcome: LocationRequestOutcome) {
  pending[index]!.settle(outcome)
  await flushPromises()
}

async function confirm(view: VueWrapper, point = B) {
  await view.get('#location-latitude').setValue(String(point.latitude))
  await view.get('#location-longitude').setValue(String(point.longitude))
  ;(view.get('[data-coordinate-form] button[type="submit"]').element as HTMLButtonElement).focus()
  await view.get('[data-coordinate-form]').trigger('submit')
  await flushPromises()
}

async function duration(view: VueWrapper, hours: number) {
  const control = view.get('#location-duration')
  ;(control.element as HTMLSelectElement).focus()
  await control.setValue(String(hours))
  await flushPromises()
}

async function copy(view: VueWrapper) {
  const control = view.get(shareButton)
  ;(control.element as HTMLButtonElement).focus()
  await control.trigger('click')
  await flushPromises()
}

function snapshot(view: VueWrapper) {
  return { html: view.html(), url: location.href, state: history.state, focus: document.activeElement }
}

function day(view: VueWrapper) {
  return view.get('#location-day button[aria-pressed="true"]').attributes('data-day-date')
}

function expected(point = A, hours = 2, date?: string, locale = 'gl') {
  const path = locale === 'gl' ? '/localizacions/' : '/es/localizaciones/'
  return `${location.origin}${path}#lat=${point.latitude}&lon=${point.longitude}&durationHours=${hours}${date ? `&date=${date}` : ''}`
}

// AC 6/11/14/15: exercise real mounted link/day/copy composition at its request boundary.
describe.each(['point', 'duration'] as const)('linked consultation after %s replacement', (replacement) => {
  it.each(OUTCOMES)('keeps current link/day/copy authority after late %s', async (_, outcome) => {
    const view = await open()
    if (replacement === 'point') {
      await confirm(view)
    } else {
      await duration(view, 4)
      await duration(view, 2)
    }
    const latest = pending.length - 1
    const target = replacement === 'point' ? B : A
    const loading = snapshot(view)
    expect(view.find('#location-day').exists()).toBe(false)
    for (const old of pending.slice(0, latest)) expect(old.signal.aborted).toBe(true)
    await settle(0, outcome)
    expect(snapshot(view)).toEqual(loading)
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(expected(target))

    await settle(latest, ready(target))
    expect(day(view)).toBe(replacement === 'point' ? DAYS[0] : DAYS[1])
    await view.get(`#location-day button[data-day-date="${DAYS[0]}"]`).trigger('click')
    await copy(view)
    const shown = snapshot(view)
    if (replacement === 'duration') await settle(1, outcome)
    expect(snapshot(view)).toEqual(shown)
    expect(writeText).toHaveBeenLastCalledWith(expected(target, 2, DAYS[0]))
    expect(pending.map(({ coordinate, hours }) => [coordinate, hours])).toEqual(
      replacement === 'point' ? [[A, 2], [B, 2]] : [[A, 2], [A, 4], [A, 2]],
    )
  })
})

describe('linked point superseded after settlement', () => {
  it.each(OUTCOMES)('cannot restore A from late %s after B is displayed and copied', async (_, outcome) => {
    const view = await open('es')
    await confirm(view)
    await settle(1, ready(B))
    await view.get(`#location-day button[data-day-date="${DAYS[1]}"]`).trigger('click')
    await copy(view)
    const shown = snapshot(view)
    await settle(0, outcome)
    expect(snapshot(view)).toEqual(shown)
    expect(day(view)).toBe(DAYS[1])
    expect(view.get('[data-link-status]').text()).toBe('')
    expect(writeText).toHaveBeenLastCalledWith(expected(B, 2, DAYS[1], 'es'))
  })

  it.each(OUTCOMES)('ignores late %s after unmount without repairing the URL or reporting UI', async (_, outcome) => {
    const view = await open()
    const warn = vi.spyOn(console, 'warn')
    const error = vi.spyOn(console, 'error')
    view.unmount()
    wrapper = undefined
    const url = location.href
    const focus = document.activeElement
    const replace = vi.spyOn(history, 'replaceState')
    await settle(0, outcome)
    expect(pending[0]!.signal.aborted).toBe(true)
    expect(location.href).toBe(url)
    expect(replace).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(focus)
    expect(document.querySelector('[data-share]')).toBeNull()
    expect(writeText).not.toHaveBeenCalled()
    expect(warn).not.toHaveBeenCalled()
    expect(error).not.toHaveBeenCalled()
  })
})

describe('pending linked day and copying', () => {
  it.each([
    ['network', { kind: 'failed', cause: 'network' }],
    ['temporary', { kind: 'evaluated', response: {
      selected: A, durationHours: 2, consultedAt: '2026-10-21T09:00:00Z', evaluation: { status: 'temporary_failure' },
    } }],
    ['busy', { kind: 'refused', code: 'busy' }],
  ] as const satisfies ReadonlyArray<readonly [string, LocationRequestOutcome]>)('keeps the date across %s failure and resolves only the accepted retry', async (_, outcome) => {
    const view = await open()
    const url = location.href
    await settle(0, outcome)
    expect(location.href).toBe(url)
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(expected())
    await view.get('[data-retry]').trigger('click')
    expect(view.find('#location-day').exists()).toBe(false)
    expect(location.href).toBe(url)
    await settle(1, ready())
    expect(day(view)).toBe(DAYS[1])
    const count = pending.length
    const replace = vi.spyOn(history, 'replaceState')
    const push = vi.spyOn(history, 'pushState')
    await view.get(`#location-day button[data-day-date="${DAYS[0]}"]`).trigger('click')
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(expected(A, 2, DAYS[0]))
    expect(pending).toHaveLength(count)
    expect(replace).toHaveBeenCalledTimes(1)
    expect(location.hash).toBe(`#lat=42.8806&lon=-8.5457&durationHours=2&date=${DAYS[0]}&other=a%20b`)
    expect(history.state).toEqual(state)
    expect(push).not.toHaveBeenCalled()
  })

  it('removes an unavailable date only on accepted empty data and does not resurrect it on a new result', async () => {
    const view = await open()
    await settle(0, { kind: 'evaluated', response: {
      selected: A, durationHours: 2, consultedAt: '2026-10-21T09:00:00Z', evaluation: { status: 'no_forecast', reason: 'no_usable_run' },
    } })
    expect(location.hash).toBe('#lat=42.8806&lon=-8.5457&durationHours=2&other=a%20b')
    expect(history.state).toEqual(state)
    expect(view.get('[data-link-status]').text()).toContain('non ten xanelas')
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(expected())
    await confirm(view, A)
    await settle(1, ready())
    expect(day(view)).toBe(DAYS[0])
    expect(view.get('[data-link-status]').text()).toBe('')
  })

  it.each(['success', 'rejection'] as const)('revokes a pending copy on displayed-day replacement before late %s', async (outcome) => {
    const view = await open()
    await settle(0, ready())
    let resolve!: () => void
    let reject!: (error: Error) => void
    writeText.mockImplementationOnce(() => new Promise<void>((yes, no) => { resolve = yes; reject = no }))
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(expected(A, 2, DAYS[1]))
    await view.get(`#location-day button[data-day-date="${DAYS[0]}"]`).trigger('click')
    const shown = snapshot(view)
    if (outcome === 'success') resolve()
    else reject(new Error('private clipboard failure'))
    await flushPromises()
    expect(snapshot(view)).toEqual(shown)
    expect(view.get('[data-share-status]').text()).toBe('')
    expect(view.find('#location-share-url').exists()).toBe(false)
    expect(pending).toHaveLength(1)
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(expected(A, 2, DAYS[0]))
  })
})
