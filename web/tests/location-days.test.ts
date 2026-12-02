import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import type { Locale } from '../app/i18n/messages'

const SELECTED = { latitude: 42.8806, longitude: -8.5457 }
const OTHER = { latitude: 43.3623, longitude: -8.4115 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 40_320, warnings: [] }
const POINT = { forecastCoordinate: { latitude: 42.88, longitude: -8.55 }, effectivePoints: [] }

type Fields = Record<string, unknown>

function window(start: string, category: string, limitingCondition?: Fields, hours = 2): Fields {
  const end = new Date(Date.parse(start) + hours * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => ({ indicator, category, absences: [] }))
  return { start, end, category, indicators, snowAbsences: [], snowReadings: [], warnings: [], limitingCondition }
}

function limit(indicator: string, category: string): Fields {
  return { indicator, category, pointOrder: 1, instant: '2026-10-21T11:00:00Z', value: 40 }
}

function ready(candidates: Fields[]): Fields {
  return { status: 'ready', policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT, candidates }
}

function evaluated(evaluation: Fields, selected = SELECTED, durationHours = 2): Response {
  const body = { selected, durationHours, consultedAt: '2026-10-21T09:12:00Z', evaluation }
  return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

// The request boundary admits only increasing starts. The 22nd is mixed only;
// the 21st holds every other category.
const TWO_DAYS = ready([
  window('2026-10-21T10:00:00Z', 'favorable'),
  window('2026-10-21T12:00:00Z', 'unfavorable', limit('precipitation', 'unfavorable')),
  window('2026-10-21T13:00:00Z', 'incomplete'),
  window('2026-10-22T08:00:00Z', 'mixed', limit('wind', 'mixed')),
])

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
})

function mountConsultation(locale: Locale = 'gl'): VueWrapper {
  wrapper = mount(LocationConsultation, { props: { locale }, attachTo: document.body })
  return wrapper
}

async function confirm(view: VueWrapper, point = SELECTED) {
  await view.get('#location-latitude').setValue(String(point.latitude).replace('.', ','))
  await view.get('#location-longitude').setValue(String(point.longitude))
  await view.get('[data-coordinate-form]').trigger('submit')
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

const status = (view: VueWrapper) => view.get('[data-consultation-status]').text()
const dayStatus = (view: VueWrapper) => view.get('[data-day-status]').text()
const candidateRow = '#candidates-heading ~ ol > li'
/** A row's visible summary, excluding any nested condition disclosure. */
const summaryText = (row: Element) => [...row.childNodes]
  .filter((node) => node.nodeName !== 'DETAILS').map((node) => node.textContent).join('').trim()
const rows = (view: VueWrapper) => view.findAll(candidateRow).map((row) => summaryText(row.element))
const options = (view: VueWrapper) => view.findAll('#location-day option').map((option) => [option.attributes('value'), option.text()])
const selectedDay = (view: VueWrapper) => view.get<HTMLSelectElement>('#location-day').element.value

describe('Location candidate days', () => {
  it('lists every Europe/Madrid start day in a labelled native select and starts with the first', async () => {
    fetchSpy.mockResolvedValue(evaluated(TWO_DAYS))
    const view = mountConsultation()

    await confirm(view)

    expect(view.get('label[for="location-day"]').text()).toBe('Día')
    expect(view.get('#location-day').element.tagName).toBe('SELECT')
    expect(options(view)).toEqual([['2026-10-21', 'mércores, 21/10/2026'], ['2026-10-22', 'xoves, 22/10/2026']])
    expect(selectedDay(view)).toBe('2026-10-21')
    expect(dayStatus(view)).toBe('')
  })

  it('shows only the chosen day, chronologically and with every supplied category and limiter', async () => {
    fetchSpy.mockResolvedValue(evaluated(TWO_DAYS))
    const view = mountConsultation()

    await confirm(view)

    expect(rows(view)).toEqual([
      'mércores, 21/10/2026, 12:00 (UTC+02:00) – 14:00 (UTC+02:00): Favorable.',
      'mércores, 21/10/2026, 14:00 (UTC+02:00) – 16:00 (UTC+02:00): Desfavorable. Condición limitante principal: precipitación.',
      'mércores, 21/10/2026, 15:00 (UTC+02:00) – 17:00 (UTC+02:00): Valoración incompleta: faltan datos necesarios e non se asigna categoría.',
    ])
    const times = view.findAll(`${candidateRow}:first-child > time`).map((time) => time.attributes('datetime'))
    expect(times).toEqual(['2026-10-21T10:00:00Z', '2026-10-21T12:00:00Z'])
  })

  it('names the shown day in a heading and marks each category by shape as well as text', async () => {
    fetchSpy.mockResolvedValue(evaluated(TWO_DAYS))
    const view = mountConsultation()
    await confirm(view)

    expect(view.get('#candidates-heading ~ h4').text()).toBe('mércores, 21/10/2026')
    const marks = view.findAll(`${candidateRow} > .category-mark`)
    expect(marks.map((mark) => [mark.get('svg').attributes('data-shape'), mark.text()])).toEqual([
      ['circle', 'Favorable'],
      ['crossed-square', 'Desfavorable'],
      ['dashed-outline', 'Valoración incompleta: faltan datos necesarios e non se asigna categoría'],
    ])

    await chooseDay(view, '2026-10-22')

    expect(view.get('#candidates-heading ~ h4').text()).toBe('xoves, 22/10/2026')
    expect(view.get(`${candidateRow} > .category-mark svg`).attributes('data-shape')).toBe('diamond')
  })

  it('counts the whole evaluation in the status, apart from the chosen day', async () => {
    fetchSpy.mockResolvedValue(evaluated(TWO_DAYS))
    const view = mountConsultation()

    await confirm(view)

    expect(status(view)).toBe('Valoración cargada: 4 xanelas candidatas en total.')
  })

  it('changes the day locally, announcing it and keeping focus, without a request', async () => {
    fetchSpy.mockResolvedValue(evaluated(TWO_DAYS))
    const view = mountConsultation()
    await confirm(view)

    await chooseDay(view, '2026-10-22')

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    expect(rows(view)).toEqual(['xoves, 22/10/2026, 10:00 (UTC+02:00) – 12:00 (UTC+02:00): Mixta. Condición limitante principal: vento.'])
    expect(dayStatus(view)).toBe('xoves, 22/10/2026: 1 xanela candidata. Ningunha xanela deste día ten unha valoración favorable.')
    expect(view.get('[data-day-status]').attributes('role')).toBe('status')
    expect(document.activeElement).toBe(view.get('#location-day').element)
  })

  it('announces the count of a day with favourable windows without a no-favourable notice', async () => {
    fetchSpy.mockResolvedValue(evaluated(TWO_DAYS))
    const view = mountConsultation()
    await confirm(view)

    await chooseDay(view, '2026-10-22')
    await chooseDay(view, '2026-10-21')

    expect(dayStatus(view)).toBe('mércores, 21/10/2026: 3 xanelas candidatas.')
  })

  it('groups a window crossing midnight by its start day and names its end date', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([
      window('2026-10-24T21:00:00Z', 'favorable'),
      window('2026-10-25T00:00:00Z', 'favorable'),
      window('2026-10-25T01:00:00Z', 'favorable'),
    ])))
    const view = mountConsultation()
    await confirm(view)

    expect(rows(view)).toEqual(['sábado, 24/10/2026, 23:00 (UTC+02:00) – domingo, 25/10/2026, 01:00 (UTC+02:00): Favorable.'])

    await chooseDay(view, '2026-10-25')

    expect(rows(view)).toEqual([
      'domingo, 25/10/2026, 02:00 (UTC+02:00) – 03:00 (UTC+01:00): Favorable.',
      'domingo, 25/10/2026, 02:00 (UTC+01:00) – 04:00 (UTC+01:00): Favorable.',
    ])
  })

  it('keeps the spring change on one day without inventing the skipped hour', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([
      window('2027-03-28T00:00:00Z', 'favorable'),
      window('2027-03-28T01:00:00Z', 'favorable'),
    ])))
    const view = mountConsultation()

    await confirm(view)

    expect(options(view)).toEqual([['2027-03-28', 'domingo, 28/3/2027']])
    expect(rows(view)).toEqual([
      'domingo, 28/3/2027, 01:00 (UTC+01:00) – 04:00 (UTC+02:00): Favorable.',
      'domingo, 28/3/2027, 03:00 (UTC+02:00) – 05:00 (UTC+02:00): Favorable.',
    ])
  })

  it('offers no day and no weather when the outcome has no candidates or fails', async () => {
    fetchSpy.mockResolvedValueOnce(evaluated(ready([window('2026-10-21T10:00:00Z', 'favorable')])))
    fetchSpy.mockResolvedValueOnce(evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT, candidates: [] }, SELECTED, 4))
    fetchSpy.mockRejectedValueOnce(new TypeError('offline'))
    const view = mountConsultation()
    await confirm(view)

    await chooseDuration(view, 4)
    expect(view.find('#location-day').exists()).toBe(false)
    expect(rows(view)).toEqual([])

    await chooseDuration(view, 6)
    expect(view.find('#location-day').exists()).toBe(false)
    expect(rows(view)).toEqual([])
    expect(dayStatus(view)).toBe('')
  })
})

describe('Location candidate day ownership', () => {
  it('retains an available day when the duration changes at the same point, showing nothing while loading', async () => {
    let settle: (response: Response) => void = () => {}
    fetchSpy.mockResolvedValueOnce(evaluated(TWO_DAYS))
    fetchSpy.mockImplementationOnce(() => new Promise((resolve) => { settle = resolve }))
    const view = mountConsultation()
    await confirm(view)
    await chooseDay(view, '2026-10-22')

    await chooseDuration(view, 4)
    expect(view.find('#location-day').exists()).toBe(false)
    expect(rows(view)).toEqual([])
    expect(dayStatus(view)).toBe('')

    settle(evaluated(ready([
      window('2026-10-21T10:00:00Z', 'favorable', undefined, 4),
      window('2026-10-22T08:00:00Z', 'favorable', undefined, 4),
    ]), SELECTED, 4))
    await flushPromises()

    expect(selectedDay(view)).toBe('2026-10-22')
    expect(rows(view)).toEqual(['xoves, 22/10/2026, 10:00 (UTC+02:00) – 14:00 (UTC+02:00): Favorable.'])
    expect(dayStatus(view)).toBe('')
  })

  it('falls back to the first day with an explanation when the retained day disappears', async () => {
    fetchSpy.mockResolvedValueOnce(evaluated(TWO_DAYS))
    fetchSpy.mockResolvedValueOnce(evaluated(ready([window('2026-10-21T10:00:00Z', 'favorable', undefined, 6)]), SELECTED, 6))
    const view = mountConsultation()
    await confirm(view)
    await chooseDay(view, '2026-10-22')

    await chooseDuration(view, 6)

    expect(selectedDay(view)).toBe('2026-10-21')
    expect(dayStatus(view)).toBe('O día seleccionado antes xa non ten xanelas candidatas. mércores, 21/10/2026: 1 xanela candidata.')
  })

  it('starts a newly confirmed point at its first day', async () => {
    fetchSpy.mockResolvedValueOnce(evaluated(TWO_DAYS))
    fetchSpy.mockResolvedValueOnce(evaluated(TWO_DAYS, OTHER))
    const view = mountConsultation()
    await confirm(view)
    await chooseDay(view, '2026-10-22')

    await confirm(view, OTHER)

    expect(selectedDay(view)).toBe('2026-10-21')
    expect(dayStatus(view)).toBe('')
  })

  it('starts at the first day after A, B and A again, even while they are pending', async () => {
    const pending: Array<(response: Response) => void> = []
    fetchSpy.mockResolvedValueOnce(evaluated(TWO_DAYS))
    fetchSpy.mockImplementation(() => new Promise((resolve) => { pending.push(resolve) }))
    const view = mountConsultation()
    await confirm(view)
    await chooseDay(view, '2026-10-22')

    await confirm(view, OTHER)
    await confirm(view)
    pending[1]!(evaluated(TWO_DAYS))
    await flushPromises()

    expect(selectedDay(view)).toBe('2026-10-21')
    expect(dayStatus(view)).toBe('')
  })

  it('retains the day when the same point is confirmed again', async () => {
    fetchSpy.mockResolvedValueOnce(evaluated(TWO_DAYS))
    fetchSpy.mockResolvedValueOnce(evaluated(TWO_DAYS))
    const view = mountConsultation()
    await confirm(view)
    await chooseDay(view, '2026-10-22')

    await view.get('#location-latitude').setValue('42.88060')
    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()

    expect(fetchSpy).toHaveBeenCalledTimes(2)
    expect(selectedDay(view)).toBe('2026-10-22')
  })

  it('keeps the day when a draft is edited or submitted invalid', async () => {
    fetchSpy.mockResolvedValueOnce(evaluated(TWO_DAYS))
    const view = mountConsultation()
    await confirm(view)
    await chooseDay(view, '2026-10-22')

    await view.get('#location-latitude').setValue('norte')
    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    expect(selectedDay(view)).toBe('2026-10-22')
    expect(rows(view)).toHaveLength(1)
  })
})

describe('Spanish location candidate days', () => {
  it('labels, lists and announces days in Spanish', async () => {
    fetchSpy.mockResolvedValue(evaluated(TWO_DAYS))
    const view = mountConsultation('es')
    await confirm(view)

    expect(view.get('label[for="location-day"]').text()).toBe('Día')
    expect(options(view)).toEqual([['2026-10-21', 'miércoles, 21/10/2026'], ['2026-10-22', 'jueves, 22/10/2026']])
    expect(status(view)).toBe('Valoración cargada: 4 ventanas candidatas en total.')

    await chooseDay(view, '2026-10-22')

    expect(dayStatus(view)).toBe('jueves, 22/10/2026: 1 ventana candidata. Ninguna ventana de este día tiene una valoración favorable.')
  })

  it('explains the Spanish first-day fallback', async () => {
    fetchSpy.mockResolvedValueOnce(evaluated(TWO_DAYS))
    fetchSpy.mockResolvedValueOnce(evaluated(ready([window('2026-10-21T10:00:00Z', 'favorable', undefined, 6)]), SELECTED, 6))
    const view = mountConsultation('es')
    await confirm(view)
    await chooseDay(view, '2026-10-22')

    await chooseDuration(view, 6)

    expect(dayStatus(view)).toBe('El día seleccionado antes ya no tiene ventanas candidatas. miércoles, 21/10/2026: 1 ventana candidata.')
  })
})
