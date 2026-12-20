import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Coordinate, GeographicNameCandidate } from '../generated/types.gen'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import { requestLocationEvaluation, type LocationRequestOutcome } from '../app/locationexperience/location-request'
import { requestGeographicNameResolution } from '../app/locationexperience/name-resolution-request'
import { requestGeographicNameSearch, type NameSearchOutcome } from '../app/locationexperience/name-search-request'
import { searchMessages } from '../app/locationexperience/search-messages'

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
const DAYS = ['2026-10-21', '2026-10-22']
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 32_400, warnings: [] }
const PATH = '/localizacions/'
const A_LINK = '#lat=42.8806&lon=-8.5457&durationHours=2'
const B_LINK = '#lat=43.3623&lon=-8.4115&durationHours=2'

const POPULATION: GeographicNameCandidate = {
  source: 'cartociudad_population', id: '0001503', name: 'Santiago de Compostela',
  kind: { code: 'population' }, municipality: 'Santiago de Compostela', province: 'A Coruña',
}
// An NGBE point that is not the displayed one: choosing it must not consult it.
const NGBE: GeographicNameCandidate = {
  source: 'ngbe', id: '000123', name: 'Monte Pindo', kind: { code: 'ngbe', ngbeCode: '4.1.2' },
  municipality: 'Carnota', coordinate: { latitude: 42.8806, longitude: -9.1234 },
}
const found = (results: GeographicNameCandidate[], mayBeIncomplete = false): NameSearchOutcome => (
  { kind: 'found', response: { results, mayBeIncomplete } }
)
const SEARCH_OUTCOMES = [
  ['success', found([POPULATION, NGBE])],
  ['incomplete empty list', found([], true)],
  ['source failure', { kind: 'refused', code: 'source_unavailable' }],
  ['network failure', { kind: 'failed', cause: 'network' }],
] as const satisfies ReadonlyArray<readonly [string, NameSearchOutcome]>

let wrapper: VueWrapper | undefined
let writeText: ReturnType<typeof vi.fn>
let weather: Array<{ coordinate: Coordinate, settle: (outcome: LocationRequestOutcome) => void }>
let searches: Array<{ text: string, signal: AbortSignal, settle: (outcome: NameSearchOutcome) => void }>

function ready(consultedAt: string, coordinate = A): LocationRequestOutcome {
  return { kind: 'evaluated', response: { selected: coordinate, durationHours: 2, consultedAt, evaluation: {
    status: 'ready', policyVersion: 'hiking-2026-10', forecast: RUN,
    point: { forecastCoordinate: coordinate, effectivePoints: [] },
    candidates: DAYS.map((date) => ({
      start: `${date}T10:00:00Z`, end: `${date}T12:00:00Z`, category: 'favorable',
      indicators: (['precipitation', 'wind', 'temperature', 'daylight'] as const).map((indicator) => ({ indicator, category: 'favorable', absences: [] })),
      snowAbsences: [], snowReadings: [], warnings: [],
    })),
  } } }
}

beforeEach(() => {
  weather = []
  searches = []
  vi.mocked(requestLocationEvaluation).mockImplementation((coordinate) => new Promise((settle) => {
    weather.push({ coordinate, settle })
  }))
  // Deliberately ignores abort: the mounted search owner must reject obsolete outcomes itself.
  vi.mocked(requestGeographicNameSearch).mockImplementation((text, signal) => new Promise((settle) => {
    searches.push({ text, signal, settle })
  }))
  // A choice resolves its point, but these tests only need it pending, never a real provider.
  vi.mocked(requestGeographicNameResolution).mockReturnValue(new Promise(() => {}))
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

async function open(hash: string, locale: 'gl' | 'es' = 'gl') {
  history.replaceState({ owner: 'router', position: 3 }, '', `${PATH}${hash}`)
  wrapper = mount(LocationConsultation, { props: { locale }, attachTo: document.body })
  await flushPromises()
  return wrapper
}

/** Opens A's link with its result displayed, the second day shown and its link copied. */
async function displayed(locale: 'gl' | 'es') {
  const view = await open(A_LINK, locale)
  weather[0]!.settle(ready('2026-10-21T09:00:00Z'))
  await flushPromises()
  await view.get(`#location-day button[data-day-date="${DAYS[1]}"]`).trigger('click')
  await view.get('[data-share] button').trigger('click')
  await flushPromises()
  return view
}

async function type(view: VueWrapper, text: string) {
  const input = view.get('[data-search-form] input')
  ;(input.element as HTMLInputElement).focus()
  await input.setValue(text)
}

async function search(view: VueWrapper, text: string) {
  await type(view, text)
  await view.get('[data-search-form]').trigger('submit')
  await flushPromises()
}

async function answer(index: number, outcome: NameSearchOutcome) {
  searches[index]!.settle(outcome)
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

/** Everything the page presents except search and name review, with the address it shows. */
function weatherState(view: VueWrapper) {
  const page = view.element.cloneNode(true) as HTMLElement
  page.querySelector('section[aria-labelledby="location-search-heading"]')!.remove()
  page.querySelector('[data-name-selection]')!.remove()
  return { html: page.outerHTML, url: location.href, state: history.state }
}

const searchStatus = (view: VueWrapper) => view.get('[data-search-status]').text()
const draft = (view: VueWrapper) => (view.get('[data-search-form] input').element as HTMLInputElement).value

describe('LocationConsultation with mounted search', () => {
  it('places an independent search form before the coordinate form', async () => {
    const view = await open('')
    const forms = view.findAll('form')

    expect(forms).toHaveLength(2)
    expect(forms[0]!.attributes()).toHaveProperty('data-search-form')
    expect(forms[1]!.attributes()).toHaveProperty('data-coordinate-form')
    expect(view.find('form form').exists()).toBe(false)
  })

  it('submits each form without submitting the other', async () => {
    const view = await open('')
    await search(view, 'Monte Pindo')

    expect(searches.map(({ text }) => text)).toEqual(['Monte Pindo'])
    expect(requestLocationEvaluation).not.toHaveBeenCalled()

    await view.get('#location-latitude').setValue(String(A.latitude))
    await view.get('#location-longitude').setValue(String(A.longitude))
    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()

    expect(weather.map(({ coordinate }) => coordinate)).toEqual([A])
    expect(searches).toHaveLength(1)
  })
})

// AC 1/12/13: no search outcome, edit or choice disturbs the weather already displayed.
describe.each(['gl', 'es'] as const)('search beside a displayed result in %s', (locale) => {
  it.each(SEARCH_OUTCOMES)('keeps the weather intact through a %s, a choice and an edit', async (_, outcome) => {
    const view = await displayed(locale)
    const shown = weatherState(view)
    const push = vi.spyOn(history, 'pushState')
    const replace = vi.spyOn(history, 'replaceState')

    await search(view, 'Santiago')
    expect(weatherState(view)).toEqual(shown)
    await answer(0, outcome)
    expect(searchStatus(view)).not.toBe('')
    expect(document.activeElement).toBe(view.get('[data-search-form] input').element)
    expect(weatherState(view)).toEqual(shown)

    const choices = view.findAll('[data-search-results] input[type="radio"]')
    for (const choice of choices) {
      await choice.setValue(true)
      await flushPromises()
    }
    await type(view, 'Santiago de')
    await flushPromises()

    expect(searchStatus(view)).toBe('')
    expect(weatherState(view)).toEqual(shown)
    expect(view.text()).toContain(searchMessages[locale].heading)
    expect(requestGeographicNameResolution).toHaveBeenCalledTimes(choices.length)
    expect(requestLocationEvaluation).toHaveBeenCalledTimes(1)
    expect(push).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
    expect(writeText).toHaveBeenCalledTimes(1)
  })

  it('keeps a retained result and its pending update intact through search', async () => {
    const view = await displayed(locale)
    await view.get('[data-refresh]').trigger('click')
    await flushPromises()
    expect(view.find('[data-previous-result]').exists()).toBe(true)
    const shown = weatherState(view)

    await search(view, 'Monte Pindo')
    await answer(0, found([NGBE]))
    await view.get('[data-search-results] input[type="radio"]').setValue(true)
    await flushPromises()

    expect(weatherState(view)).toEqual(shown)
    expect(requestGeographicNameResolution).toHaveBeenCalledTimes(1)
    expect(weather).toHaveLength(2)
    weather[1]!.settle(ready('2026-10-21T13:00:00Z'))
    await flushPromises()
    expect(view.find('[data-previous-result]').exists()).toBe(false)
    expect(view.findAll('[data-search-results] input[type="radio"]').map((radio) => (radio.element as HTMLInputElement).checked)).toEqual([true])
  })
})

// A revoked search never settles: its late answer cannot restore results, status or choice.
describe('search revoked by the page', () => {
  it.each(SEARCH_OUTCOMES)('ignores a late %s after a locale change', async (_, outcome) => {
    const view = await open('')
    await search(view, 'Santiago')
    await view.setProps({ locale: 'es' })

    expect(searches[0]!.signal.aborted).toBe(true)
    expect(draft(view)).toBe('')
    await answer(0, outcome)

    expect(searchStatus(view)).toBe('')
    expect(view.find('[data-search-results]').exists()).toBe(false)
    expect(view.find('[data-search-retry]').exists()).toBe(false)
    expect(view.get('#location-search-heading').text()).toBe(searchMessages.es.heading)
  })

  it.each(SEARCH_OUTCOMES)('ignores a late %s after traversal to another entry', async (_, outcome) => {
    const view = await open(B_LINK)
    weather[0]!.settle(ready('2026-10-21T09:00:00Z', B))
    await view.get('#location-latitude').setValue(String(A.latitude))
    await view.get('#location-longitude').setValue(String(A.longitude))
    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()
    await search(view, 'Santiago')

    await back()
    expect(searches[0]!.signal.aborted).toBe(true)
    expect(draft(view)).toBe('')
    await answer(0, outcome)

    expect(searchStatus(view)).toBe('')
    expect(view.find('[data-search-results]').exists()).toBe(false)
    expect(weather.map(({ coordinate }) => coordinate)).toEqual([B, A, B])
  })

  it('clears a settled result list and choice on traversal', async () => {
    const view = await open(B_LINK)
    await view.get('#location-latitude').setValue(String(A.latitude))
    await view.get('#location-longitude').setValue(String(A.longitude))
    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()
    await search(view, 'Santiago')
    await answer(0, { kind: 'failed', cause: 'network' })
    await view.get('[data-search-retry]').trigger('click')
    await answer(1, found([POPULATION]))
    await view.get('[data-search-results] input[type="radio"]').setValue(true)

    await back()

    expect(view.find('[data-search-results]').exists()).toBe(false)
    expect(view.find('[data-search-retry]').exists()).toBe(false)
    expect(searchStatus(view)).toBe('')
  })

  it('keeps search when the duration or day changes the address', async () => {
    const view = await displayed('gl')
    await search(view, 'Santiago')
    await answer(0, found([POPULATION]))
    await view.get('[data-search-results] input[type="radio"]').setValue(true)

    await view.get(`#location-day button[data-day-date="${DAYS[0]}"]`).trigger('click')
    await flushPromises()
    expect(location.hash).toContain(`date=${DAYS[0]}`)
    await view.get('#location-duration').setValue('4')
    await flushPromises()

    expect(draft(view)).toBe('Santiago')
    expect((view.get('[data-search-results] input[type="radio"]').element as HTMLInputElement).checked).toBe(true)
  })

  it.each(SEARCH_OUTCOMES)('ignores a late %s after unmount without reporting', async (_, outcome) => {
    const view = await open('')
    await search(view, 'Santiago')
    const warn = vi.spyOn(console, 'warn')
    const error = vi.spyOn(console, 'error')
    view.unmount()
    wrapper = undefined

    expect(searches[0]!.signal.aborted).toBe(true)
    await answer(0, outcome)

    expect(warn).not.toHaveBeenCalled()
    expect(error).not.toHaveBeenCalled()
  })
})
