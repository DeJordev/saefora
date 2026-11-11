import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Coordinate, GeographicNameCandidate, ResolvedGeographicName } from '../generated/types.gen'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import { requestLocationEvaluation, type LocationRequestOutcome } from '../app/locationexperience/location-request'
import { requestGeographicNameResolution, type NameResolutionOutcome, type NameSelection } from '../app/locationexperience/name-resolution-request'
import { requestGeographicNameSearch, type NameSearchOutcome } from '../app/locationexperience/name-search-request'
import { resolutionMessages } from '../app/locationexperience/resolution-messages'

vi.mock('../app/locationexperience/location-request', () => ({ requestLocationEvaluation: vi.fn() }))
vi.mock('../app/locationexperience/name-search-request', async (importOriginal) => ({
  ...await importOriginal<typeof import('../app/locationexperience/name-search-request')>(),
  requestGeographicNameSearch: vi.fn(),
}))
vi.mock('../app/locationexperience/name-resolution-request', async (importOriginal) => ({
  ...await importOriginal<typeof import('../app/locationexperience/name-resolution-request')>(),
  requestGeographicNameResolution: vi.fn(),
}))

const A = { latitude: 42.8806, longitude: -8.5457 }
const B = { latitude: 43.3623, longitude: -8.4115 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 32_400, warnings: [] }
const A_LINK = '#lat=42.8806&lon=-8.5457&durationHours=2'

const PINDO: GeographicNameCandidate = {
  source: 'ngbe', id: '000123', name: 'Monte Pindo', kind: { code: 'ngbe', ngbeCode: '4.1.2' },
  municipality: 'Carnota', coordinate: { latitude: 42.1, longitude: -9.1 },
}
const PINDO_POINT = { latitude: 42.8923, longitude: -9.1372 }
const PINDAS: GeographicNameCandidate = {
  source: 'ngbe', id: '000456', name: 'Pindas', kind: { code: 'ngbe', ngbeCode: '4.1.2' },
  municipality: 'Carnota', coordinate: { latitude: 42.2, longitude: -9.2 },
}
const PINDAS_POINT = { latitude: 42.9011, longitude: -9.1555 }

const resolved = (candidate: GeographicNameCandidate, coordinate: Coordinate): NameResolutionOutcome => ({
  kind: 'resolved',
  name: { ...candidate, coordinate } as ResolvedGeographicName,
})

// Obsolete settlements a superseded resolution may still deliver.
const LATE: Array<[string, NameResolutionOutcome]> = [
  ['success', resolved(PINDO, PINDO_POINT)],
  ['temporary failure', { kind: 'failed', cause: 'network' }],
  ['refusal', { kind: 'refused', code: 'result_unavailable' }],
]

let wrapper: VueWrapper | undefined
let weather: Array<{ coordinate: Coordinate, settle: (outcome: LocationRequestOutcome) => void }>
let searches: Array<{ settle: (outcome: NameSearchOutcome) => void }>
let resolutions: Array<{ selection: NameSelection, signal: AbortSignal, settle: (outcome: NameResolutionOutcome) => void }>

function ready(coordinate: Coordinate): LocationRequestOutcome {
  return { kind: 'evaluated', response: { selected: coordinate, durationHours: 2, consultedAt: '2026-10-21T09:00:00Z', evaluation: {
    status: 'ready', policyVersion: 'hiking-2026-10', forecast: RUN,
    point: { forecastCoordinate: coordinate, effectivePoints: [] },
    candidates: [{
      start: '2026-10-21T10:00:00Z', end: '2026-10-21T12:00:00Z', category: 'favorable',
      indicators: (['precipitation', 'wind', 'temperature', 'daylight'] as const).map((indicator) => ({ indicator, category: 'favorable', absences: [] })),
      snowAbsences: [], snowReadings: [], warnings: [],
    }],
  } } }
}

beforeEach(() => {
  weather = []
  searches = []
  resolutions = []
  vi.mocked(requestLocationEvaluation).mockImplementation((coordinate) => new Promise((settle) => {
    weather.push({ coordinate, settle })
  }))
  vi.mocked(requestGeographicNameSearch).mockImplementation(() => new Promise((settle) => {
    searches.push({ settle })
  }))
  // Deliberately ignores abort: only the page's own authority can reject an obsolete settlement.
  vi.mocked(requestGeographicNameResolution).mockImplementation((selection, signal) => new Promise((settle) => {
    resolutions.push({ selection, signal, settle })
  }))
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.clearAllMocks()
  vi.restoreAllMocks()
  history.replaceState(null, '', '/')
})

/** Opens the page beside an accepted result for A, so obsolete work could disturb existing weather. */
async function displayed(locale: 'gl' | 'es' = 'gl') {
  history.replaceState(null, '', `/localizacions/${A_LINK}`)
  wrapper = mount(LocationConsultation, { props: { locale }, attachTo: document.body })
  await flushPromises()
  weather[0]!.settle(ready(A))
  await flushPromises()
  return wrapper
}

async function search(view: VueWrapper, results: GeographicNameCandidate[]) {
  await view.get('[data-search-form] input').setValue('Pindo')
  await view.get('[data-search-form]').trigger('submit')
  searches.at(-1)!.settle({ kind: 'found', response: { results, mayBeIncomplete: false } })
  await flushPromises()
}

async function pick(view: VueWrapper, index: number) {
  await view.findAll('[data-search-results] input[type="radio"]')[index]!.setValue(true)
  await flushPromises()
}

async function settleResolution(index: number, outcome: NameResolutionOutcome) {
  resolutions[index]!.settle(outcome)
  await flushPromises()
}

async function confirm(view: VueWrapper) {
  await view.get('[data-coordinate-form]').trigger('submit')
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

const fields = (view: VueWrapper) => ['#location-latitude', '#location-longitude'].map((id) => (view.get(id).element as HTMLInputElement).value)

/** Everything the page presents except search, with the address it shows: name review, drafts, weather and focus. */
function pageState(view: VueWrapper) {
  const page = view.element.cloneNode(true) as HTMLElement
  page.querySelector('section[aria-labelledby="location-search-heading"]')!.remove()
  return { html: page.outerHTML, fields: fields(view), url: location.href, focus: document.activeElement }
}

const nameWithdrawn = (view: VueWrapper) => {
  expect(view.find('[data-resolution-review]').exists()).toBe(false)
  expect(view.find('[data-resolution-retry]').exists()).toBe(false)
  expect(view.get('[data-resolution-status]').text()).toBe('')
}

describe('an obsolete resolution after another choice', () => {
  it.each(LATE)('ignores a late %s once another name is chosen', async (_, outcome) => {
    const view = await displayed()
    await search(view, [PINDO, PINDAS])
    await pick(view, 0)
    await pick(view, 1)
    expect(resolutions.map(({ selection }) => selection.id)).toEqual(['000123', '000456'])
    expect(resolutions[0]!.signal.aborted).toBe(true)
    const before = pageState(view)

    await settleResolution(0, outcome)

    expect(pageState(view)).toEqual(before)
    expect(view.get('[data-resolution-status]').text()).toBe(resolutionMessages.gl.status.loading)

    await settleResolution(1, resolved(PINDAS, PINDAS_POINT))
    expect(fields(view)).toEqual(['42.9011', '-9.1555'])
    expect(view.get('[data-resolution-review]').text()).toContain('Pindas')
    expect(weather).toHaveLength(1)
  })
})

describe('an obsolete resolution after a search change', () => {
  const changes: Array<[string, (view: VueWrapper) => Promise<void>]> = [
    ['a search text edit', async (view) => {
      await view.get('[data-search-form] input').setValue('Pindas')
    }],
    ['a new search', async (view) => {
      await view.get('[data-search-form]').trigger('submit')
    }],
    ['a search retry', async (view) => {
      await view.get('[data-search-form]').trigger('submit')
      searches.at(-1)!.settle({ kind: 'failed', cause: 'network' })
      await flushPromises()
      await view.get('[data-search-retry]').trigger('click')
    }],
  ]

  it.each(changes)('withdraws a pending name on %s and ignores its late success', async (_, change) => {
    const view = await displayed()
    await search(view, [PINDO])
    await pick(view, 0)

    await change(view)
    expect(resolutions[0]!.signal.aborted).toBe(true)
    nameWithdrawn(view)
    const before = pageState(view)

    await settleResolution(0, resolved(PINDO, PINDO_POINT))

    expect(pageState(view)).toEqual(before)
    expect(fields(view)).toEqual(['42.8806', '-8.5457'])
  })

  it('keeps prepared coordinates when a new search withdraws the name', async () => {
    const view = await displayed()
    await search(view, [PINDO])
    await pick(view, 0)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))

    await view.get('[data-search-form]').trigger('submit')

    nameWithdrawn(view)
    expect(fields(view)).toEqual(['42.8923', '-9.1372'])
    expect(weather).toHaveLength(1)
  })
})

describe('an obsolete resolution after manual coordinates', () => {
  it.each(LATE)('ignores a late %s after a manual edit', async (_, outcome) => {
    const view = await displayed()
    await search(view, [PINDO])
    await pick(view, 0)
    await view.get('#location-longitude').setValue('-8.1')
    const before = pageState(view)

    await settleResolution(0, outcome)

    expect(pageState(view)).toEqual(before)
    expect(fields(view)).toEqual(['42.8806', '-8.1'])
    nameWithdrawn(view)
  })

  it.each(LATE)('ignores a late %s after a valid manual confirmation', async (_, outcome) => {
    const view = await displayed()
    await search(view, [PINDO])
    await pick(view, 0)
    await view.get('#location-latitude').setValue(String(B.latitude))
    await view.get('#location-longitude').setValue(String(B.longitude))
    await confirm(view)
    weather[1]!.settle(ready(B))
    await flushPromises()
    const before = pageState(view)

    await settleResolution(0, outcome)

    expect(pageState(view)).toEqual(before)
    expect(weather.map(({ coordinate }) => coordinate)).toEqual([A, B])
    expect(view.get('[data-provenance-selected]').text()).toContain('43.3623')
  })
})

describe('an obsolete resolution after leaving the page state', () => {
  it.each(LATE)('ignores a late %s after traversal restores the earlier entry', async (_, outcome) => {
    const view = await displayed()
    await view.get('#location-latitude').setValue(String(B.latitude))
    await view.get('#location-longitude').setValue(String(B.longitude))
    await confirm(view)
    await search(view, [PINDO])
    await pick(view, 0)

    await back()
    expect(resolutions[0]!.signal.aborted).toBe(true)
    expect(fields(view)).toEqual(['42.8806', '-8.5457'])
    nameWithdrawn(view)
    const before = pageState(view)

    await settleResolution(0, outcome)

    expect(pageState(view)).toEqual(before)
  })

  it('withdraws a prepared name on traversal without reconstructing it', async () => {
    const view = await displayed()
    await view.get('#location-latitude').setValue(String(B.latitude))
    await view.get('#location-longitude').setValue(String(B.longitude))
    await confirm(view)
    await search(view, [PINDO])
    await pick(view, 0)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))

    await back()

    nameWithdrawn(view)
    expect(fields(view)).toEqual(['42.8806', '-8.5457'])
    expect(location.href).not.toContain('Pindo')
  })

  it.each(LATE)('ignores a late %s after a locale change', async (_, outcome) => {
    const view = await displayed()
    await search(view, [PINDO])
    await pick(view, 0)

    await view.setProps({ locale: 'es' })
    expect(resolutions[0]!.signal.aborted).toBe(true)
    nameWithdrawn(view)
    const before = pageState(view)

    await settleResolution(0, outcome)

    expect(pageState(view)).toEqual(before)
  })

  it('clears a prepared name on a locale change, keeping drafts and weather', async () => {
    const view = await displayed()
    await search(view, [PINDO])
    await pick(view, 0)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))

    await view.setProps({ locale: 'es' })

    nameWithdrawn(view)
    expect(fields(view)).toEqual(['42.8923', '-9.1372'])
    expect(view.get('[data-provenance-selected]').text()).toContain('42.8806')
  })

  it.each(LATE)('ignores a late %s after unmount', async (_, outcome) => {
    const view = await displayed()
    await search(view, [PINDO])
    await pick(view, 0)
    const errors = vi.spyOn(console, 'error')
    const warnings = vi.spyOn(console, 'warn')

    view.unmount()
    wrapper = undefined
    expect(resolutions[0]!.signal.aborted).toBe(true)
    await settleResolution(0, outcome)

    expect(errors).not.toHaveBeenCalled()
    expect(warnings).not.toHaveBeenCalled()
    expect(weather).toHaveLength(1)
    expect(location.hash).toBe(A_LINK)
  })
})
