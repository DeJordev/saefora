import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Coordinate, GeographicNameCandidate, ResolvedGeographicName } from '../generated/types.gen'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import { requestLocationEvaluation, type LocationRequestOutcome } from '../app/locationexperience/location-request'
import { locationMessages } from '../app/locationexperience/messages'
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
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 32_400, warnings: [] }
const A_LINK = '#lat=42.8806&lon=-8.5457&durationHours=2'

// The search candidate's point is not the resolved one: only the resolution may fill the fields.
const PINDO: GeographicNameCandidate = {
  source: 'ngbe', id: '000123', name: 'Monte Pindo', kind: { code: 'ngbe', ngbeCode: '4.1.2' },
  municipality: 'Carnota', coordinate: { latitude: 42.1, longitude: -9.1 },
}
const PINDO_POINT = { latitude: 42.8923, longitude: -9.1372 }
const PINDAS: GeographicNameCandidate = {
  source: 'ngbe', id: '000456', name: 'Pindas', kind: { code: 'ngbe', ngbeCode: '4.1.2' },
  municipality: 'Carnota', coordinate: { latitude: 42.2, longitude: -9.2 },
}
const MARTINO_CEE: GeographicNameCandidate = {
  source: 'cartociudad_population', id: '0150201', name: 'San Martiño', kind: { code: 'population' }, municipality: 'Cee',
}
const MARTINO_OURENSE: GeographicNameCandidate = {
  source: 'cartociudad_population', id: '0320907', name: 'San Martiño', kind: { code: 'population' }, municipality: 'Ourense',
}
const MARTINO_POINT = { latitude: 42.3361, longitude: -7.8638 }

const resolved = (candidate: GeographicNameCandidate, coordinate: Coordinate): NameResolutionOutcome => ({
  kind: 'resolved',
  name: { ...candidate, coordinate } as ResolvedGeographicName,
})

let wrapper: VueWrapper | undefined
let weather: Array<{ coordinate: Coordinate, durationHours: number, settle: (outcome: LocationRequestOutcome) => void }>
let searches: Array<{ settle: (outcome: NameSearchOutcome) => void }>
let resolutions: Array<{ selection: NameSelection, signal: AbortSignal, settle: (outcome: NameResolutionOutcome) => void }>

function ready(consultedAt: string, coordinate: Coordinate): LocationRequestOutcome {
  return { kind: 'evaluated', response: { selected: coordinate, durationHours: 2, consultedAt, evaluation: {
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
  vi.mocked(requestLocationEvaluation).mockImplementation((coordinate, _signal, durationHours = 2) => new Promise((settle) => {
    weather.push({ coordinate, durationHours, settle })
  }))
  vi.mocked(requestGeographicNameSearch).mockImplementation(() => new Promise((settle) => {
    searches.push({ settle })
  }))
  // Deliberately ignores abort: the page must reject obsolete resolutions itself.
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

async function open(hash = '', locale: 'gl' | 'es' = 'gl') {
  history.replaceState(null, '', `/localizacions/${hash}`)
  wrapper = mount(LocationConsultation, { props: { locale }, attachTo: document.body })
  await flushPromises()
  return wrapper
}

/** Searches, answers with `results` and chooses the result at `index`. */
async function choose(view: VueWrapper, results: GeographicNameCandidate[], index: number) {
  await view.get('[data-search-form] input').setValue('San Martiño')
  await view.get('[data-search-form]').trigger('submit')
  searches.at(-1)!.settle({ kind: 'found', response: { results, mayBeIncomplete: false } })
  await flushPromises()
  await view.findAll('[data-search-results] input[type="radio"]')[index]!.setValue(true)
  await flushPromises()
}

async function settleResolution(index: number, outcome: NameResolutionOutcome) {
  resolutions[index]!.settle(outcome)
  await flushPromises()
}

async function typeCoordinate(view: VueWrapper, latitude: string, longitude: string) {
  await view.get('#location-latitude').setValue(latitude)
  await view.get('#location-longitude').setValue(longitude)
}

async function confirm(view: VueWrapper) {
  await view.get('[data-coordinate-form]').trigger('submit')
  await flushPromises()
}

const fields = (view: VueWrapper) => ['#location-latitude', '#location-longitude'].map((id) => (view.get(id).element as HTMLInputElement).value)
const resolutionStatus = (view: VueWrapper) => view.get('[data-resolution-status]').text()
const review = (view: VueWrapper) => view.find('[data-resolution-review]')

describe('choosing a geographic name', () => {
  it('resolves the exact NGBE choice and prepares its point, never the candidate point, without weather', async () => {
    const view = await open()
    await choose(view, [PINDO, PINDAS], 0)

    expect(resolutions.map(({ selection }) => selection)).toEqual([{ source: 'ngbe', id: '000123' }])
    expect(resolutionStatus(view)).toBe(resolutionMessages.gl.status.loading)
    expect(fields(view)).toEqual(['', ''])
    const focused = document.activeElement

    await settleResolution(0, resolved(PINDO, PINDO_POINT))

    expect(fields(view)).toEqual(['42.8923', '-9.1372'])
    expect(review(view).text()).toContain('Monte Pindo')
    expect(review(view).text()).toContain('Carnota')
    expect(review(view).text()).toContain(resolutionMessages.gl.representative)
    expect(requestLocationEvaluation).not.toHaveBeenCalled()
    expect(location.hash).toBe('')
    expect(document.activeElement).toBe(focused)
  })

  it('distinguishes same-name populations by the chosen municipality', async () => {
    const view = await open('', 'es')
    await choose(view, [MARTINO_CEE, MARTINO_OURENSE], 1)

    expect(resolutions.map(({ selection }) => selection)).toEqual([{ source: 'cartociudad_population', id: '0320907' }])
    await settleResolution(0, resolved(MARTINO_OURENSE, MARTINO_POINT))

    expect(fields(view)).toEqual(['42.3361', '-7.8638'])
    expect(review(view).text()).toContain('Ourense')
    expect(review(view).text()).not.toContain('Cee')
    expect(resolutionStatus(view)).toBe(resolutionMessages.es.status.resolved)
  })

  it('shows no municipality the resolution does not supply', async () => {
    const view = await open()
    await choose(view, [MARTINO_CEE], 0)
    await settleResolution(0, resolved({ ...MARTINO_CEE, municipality: undefined }, MARTINO_POINT))

    expect(review(view).text()).not.toContain(resolutionMessages.gl.municipality)
    expect(review(view).text()).not.toContain('Cee')
  })

  it('confirms the prepared point through the ordinary consultation and its provenance', async () => {
    const view = await open()
    await view.get('#location-duration').setValue('4')
    await choose(view, [PINDO], 0)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))

    await confirm(view)

    expect(weather.map(({ coordinate, durationHours }) => [coordinate, durationHours])).toEqual([[PINDO_POINT, 4]])
    expect(location.hash).toBe('#lat=42.8923&lon=-9.1372&durationHours=4')
    expect(location.hash).not.toContain('Pindo')
    weather[0]!.settle(ready('2026-10-21T09:00:00Z', PINDO_POINT))
    await flushPromises()
    expect(view.get('[data-provenance-selected]').text()).toContain('42.8923')
    expect(review(view).text()).toContain('Monte Pindo')
  })

  it('presents a refusal of an exterior prepared point as the ordinary consultation does', async () => {
    const view = await open()
    await choose(view, [PINDO], 0)
    await settleResolution(0, resolved(PINDO, { latitude: 40.4168, longitude: -3.7038 }))
    await confirm(view)
    weather[0]!.settle({ kind: 'refused', code: 'outside_galicia' })
    await flushPromises()

    expect(weather.map(({ coordinate }) => coordinate)).toEqual([{ latitude: 40.4168, longitude: -3.7038 }])
    expect(view.get('[data-consultation-status]').text()).toBe(locationMessages.gl.consultation.status.outside_galicia)
  })

  it('clears obsolete field errors when a point is prepared', async () => {
    const view = await open()
    await typeCoordinate(view, 'x', '')
    await confirm(view)
    expect(view.find('#location-latitude-error').exists()).toBe(true)

    await choose(view, [PINDO], 0)
    expect(view.find('#location-latitude-error').exists()).toBe(true)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))

    expect(view.find('#location-latitude-error').exists()).toBe(false)
    expect(view.find('#location-longitude-error').exists()).toBe(false)
    expect(view.get('[data-consultation-status]').text()).toBe('')
  })
})

describe('drafts around a pending or failed resolution', () => {
  it('keeps drafts while resolving and after a failure, and retries the same choice', async () => {
    const view = await open()
    await typeCoordinate(view, '42.5', '-8.1')
    await choose(view, [PINDO], 0)
    expect(fields(view)).toEqual(['42.5', '-8.1'])

    await settleResolution(0, { kind: 'failed', cause: 'network' })
    expect(fields(view)).toEqual(['42.5', '-8.1'])
    expect(resolutionStatus(view)).toBe(resolutionMessages.gl.status.network)

    await view.get('[data-resolution-retry]').trigger('click')
    expect(resolutions.map(({ selection }) => selection.id)).toEqual(['000123', '000123'])
    await settleResolution(1, resolved(PINDO, PINDO_POINT))
    expect(fields(view)).toEqual(['42.8923', '-9.1372'])
  })

  it('confirms the displayed drafts while resolving and ignores the late point', async () => {
    const view = await open()
    await typeCoordinate(view, '42.5', '-8.1')
    await choose(view, [PINDO], 0)

    await confirm(view)
    expect(resolutions[0]!.signal.aborted).toBe(true)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))

    expect(weather.map(({ coordinate }) => coordinate)).toEqual([{ latitude: 42.5, longitude: -8.1 }])
    expect(fields(view)).toEqual(['42.5', '-8.1'])
    expect(resolutionStatus(view)).toBe('')
  })

  it.each([
    ['the same value', '42.8923'],
    ['another value', '42.9'],
  ])('withdraws the name when a coordinate is edited to %s', async (_, latitude) => {
    const view = await open()
    await choose(view, [PINDO], 0)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))

    await view.get('#location-latitude').setValue(latitude)

    expect(review(view).exists()).toBe(false)
    expect(resolutionStatus(view)).toBe('')
    expect(fields(view)).toEqual([latitude, '-9.1372'])
    expect(requestLocationEvaluation).not.toHaveBeenCalled()
  })

  it('lets a manual edit win over a pending resolution', async () => {
    const view = await open()
    await choose(view, [PINDO], 0)
    await view.get('#location-latitude').setValue('42.5')
    expect(resolutions[0]!.signal.aborted).toBe(true)

    await settleResolution(0, resolved(PINDO, PINDO_POINT))

    expect(fields(view)).toEqual(['42.5', ''])
    expect(review(view).exists()).toBe(false)
  })

  it('withdraws the name but keeps prepared coordinates when the search text changes', async () => {
    const view = await open()
    await choose(view, [PINDO], 0)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))

    await view.get('[data-search-form] input').setValue('Pindas')

    expect(review(view).exists()).toBe(false)
    expect(fields(view)).toEqual(['42.8923', '-9.1372'])
  })
})

describe('the confirmed point header name', () => {
  it('shows the name only for a confirmed name search, keeping it through later edits', async () => {
    const view = await open()
    await choose(view, [PINDO], 0)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))
    expect(view.find('[data-confirmed-name]').exists()).toBe(false)

    await confirm(view)
    expect(view.get('[data-confirmed-name]').text()).toBe('Monte Pindo')

    await view.get('#location-latitude').setValue('43,1')
    expect(view.get('[data-confirmed-name]').text()).toBe('Monte Pindo')

    await confirm(view)
    expect(view.find('[data-confirmed-name]').exists()).toBe(false)
  })

  it('drops the name when an opened link replaces the consultation', async () => {
    const view = await open()
    await choose(view, [PINDO], 0)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))
    await confirm(view)

    history.pushState(null, '', `/localizacions/${A_LINK}`)
    dispatchEvent(new PopStateEvent('popstate'))
    await flushPromises()

    expect(view.find('[data-confirmed-name]').exists()).toBe(false)
  })
})

describe('existing weather beside name work', () => {
  it('stays untouched until the prepared point is confirmed', async () => {
    const view = await open(A_LINK)
    weather[0]!.settle(ready('2026-10-21T09:00:00Z', A))
    await flushPromises()
    const result = view.get('[data-consultation-status]').text()
    const confirmedPoint = view.get('[data-confirmed-point]').text()
    const hash = location.hash

    await choose(view, [PINDO], 0)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))

    expect(view.get('[data-consultation-status]').text()).toBe(result)
    expect(view.get('[data-confirmed-point]').text()).toBe(confirmedPoint)
    expect(view.get('[data-provenance-selected]').text()).toContain('42.8806')
    expect(location.hash).toBe(hash)
    expect(weather).toHaveLength(1)

    await confirm(view)
    expect(weather.map(({ coordinate }) => coordinate)).toEqual([A, PINDO_POINT])
  })
})

describe('outcomes that cannot consult a guessed point', () => {
  it.each(['invalid_request', 'result_unavailable'] as const)('invites another choice after %s without a retry or a point', async (code) => {
    const view = await open()
    await choose(view, [PINDO], 0)
    await settleResolution(0, { kind: 'refused', code })

    expect(resolutionStatus(view)).toBe(resolutionMessages.gl.status[code])
    expect(view.find('[data-resolution-retry]').exists()).toBe(false)
    expect(fields(view)).toEqual(['', ''])

    await confirm(view)
    expect(requestLocationEvaluation).not.toHaveBeenCalled()
    expect(view.find('#location-latitude-error').exists()).toBe(true)
    expect(resolutions).toHaveLength(1)
  })

  it('refuses a resolved 0,0 point as unexpected and never prepares it', async () => {
    const actual = await vi.importActual<typeof import('../app/locationexperience/name-resolution-request')>('../app/locationexperience/name-resolution-request')
    vi.mocked(requestGeographicNameResolution).mockImplementationOnce(actual.requestGeographicNameResolution)
    vi.stubGlobal('fetch', vi.fn(async () => new Response(
      JSON.stringify({ ...PINDO, coordinate: { latitude: 0, longitude: 0 } }),
      { status: 200, headers: { 'Content-Type': 'application/json' } },
    )))
    try {
      const view = await open()
      await typeCoordinate(view, '42.5', '-8.1')
      await choose(view, [PINDO], 0)

      expect(resolutionStatus(view)).toBe(resolutionMessages.gl.status.unexpected_response)
      expect(view.find('[data-resolution-retry]').exists()).toBe(true)
      expect(review(view).exists()).toBe(false)
      expect(fields(view)).toEqual(['42.5', '-8.1'])
      expect(requestLocationEvaluation).not.toHaveBeenCalled()
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('presents a technically unverifiable prepared point apart from an exterior one', async () => {
    const view = await open()
    await choose(view, [PINDO], 0)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))
    await confirm(view)
    weather[0]!.settle({ kind: 'refused', code: 'eligibility_unavailable' })
    await flushPromises()

    expect(weather.map(({ coordinate }) => coordinate)).toEqual([PINDO_POINT])
    const status = view.get('[data-consultation-status]').text()
    expect(status).toBe(locationMessages.gl.consultation.status.eligibility_unavailable)
    expect(status).not.toBe(locationMessages.gl.consultation.status.outside_galicia)
    expect(view.find('[data-retry]').exists()).toBe(true)
  })
})

describe('duration and history beside a prepared name', () => {
  it('keeps the chosen duration and changes it for the confirmed point, not the prepared one', async () => {
    const view = await open(A_LINK)
    weather[0]!.settle(ready('2026-10-21T09:00:00Z', A))
    await flushPromises()
    await choose(view, [PINDO], 0)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))
    const entries = history.length

    expect((view.get('#location-duration').element as HTMLSelectElement).value).toBe('2')
    await view.get('#location-duration').setValue('6')
    await flushPromises()

    expect(weather.map(({ coordinate, durationHours }) => [coordinate, durationHours])).toEqual([[A, 2], [A, 6]])
    expect(location.hash).toBe('#lat=42.8806&lon=-8.5457&durationHours=6')
    expect(history.length).toBe(entries)
    expect(fields(view)).toEqual(['42.8923', '-9.1372'])
    expect(review(view).text()).toContain('Monte Pindo')
  })

  it('pushes one coordinate-only entry when the prepared point is confirmed', async () => {
    const view = await open(A_LINK)
    weather[0]!.settle(ready('2026-10-21T09:00:00Z', A))
    await flushPromises()
    await choose(view, [PINDO], 0)
    await settleResolution(0, resolved(PINDO, PINDO_POINT))
    const entries = history.length

    await confirm(view)

    expect(history.length).toBe(entries + 1)
    expect(location.hash).toBe('#lat=42.8923&lon=-9.1372&durationHours=2')
    expect(JSON.stringify(history.state ?? null)).not.toContain('Pindo')
    expect(JSON.stringify(history.state ?? null)).not.toContain('000123')
  })
})
