import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Locale } from '../app/i18n/messages'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'

const SELECTED = { latitude: 42.8806, longitude: -8.5457 }
const OTHER = { latitude: 43.3623, longitude: -8.4115 }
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

function evaluated(evaluation: Fields, selected = SELECTED, durationHours = 2): Response {
  const body = { selected, durationHours, consultedAt: '2026-10-21T09:12:00Z', evaluation }
  return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

function refused(status: number, code: string): Response {
  return new Response(JSON.stringify({ code }), { status, headers: { 'Content-Type': 'application/json' } })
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

/** Opens `address` as the current page with router-owned history state, then mounts the consultation. */
async function open(address: string, locale?: Locale): Promise<VueWrapper> {
  history.replaceState(HISTORY_STATE, '', address)
  wrapper = mount(LocationConsultation, { attachTo: document.body, props: locale === undefined ? {} : { locale } })
  await flushPromises()
  return wrapper
}

// Hands each request to the test, which settles it later.
function controlledRequests() {
  const pending: Array<{ request: Request, settle: (response: Response) => void }> = []
  fetchSpy.mockImplementation((request) => new Promise((resolve) => {
    pending.push({ request, settle: resolve })
  }))
  return pending
}

async function requestBody(index: number): Promise<unknown> {
  return JSON.parse(await fetchSpy.mock.calls[index]![0].text())
}

const address = () => `${location.pathname}${location.search}${location.hash}`
const field = (view: VueWrapper, id: string) => (view.get(id).element as HTMLInputElement | HTMLSelectElement).value
const linkStatus = (view: VueWrapper) => view.get('[data-link-status]')
const consultationStatus = (view: VueWrapper) => view.get('[data-consultation-status]').text()
const shownDay = (view: VueWrapper) => view.get('#location-day button[aria-pressed="true"]').attributes('data-day-date')

describe('opening a location link', () => {
  it('consults the linked point and duration once, without confirmation, showing them in the form', async () => {
    const pending = controlledRequests()
    const pushState = vi.spyOn(history, 'pushState')

    const view = await open('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22')

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    const request = fetchSpy.mock.calls[0]![0]
    const url = new URL(request.url, location.href)
    expect(request.method).toBe('POST')
    expect(url.origin).toBe(location.origin)
    expect(url.search).toBe('')
    expect(await requestBody(0)).toEqual({ latitude: 42.8806, longitude: -8.5457, durationHours: 4 })
    expect(field(view, '#location-latitude')).toBe('42.8806')
    expect(field(view, '#location-longitude')).toBe('-8.5457')
    expect(field(view, '#location-duration')).toBe('4')
    expect(view.get('[data-confirmed-point]').text()).toBe('Punto consultado: latitude 42.8806, lonxitude -8.5457')
    expect(consultationStatus(view)).toBe('Consultando a valoración meteorolóxica do punto.')

    pending[0]!.settle(evaluated(ready(4, '2026-10-21T10:00:00Z', '2026-10-22T10:00:00Z'), SELECTED, 4))
    await flushPromises()

    expect(shownDay(view)).toBe('2026-10-22')
    expect(linkStatus(view).text()).toBe('')
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22')
    expect(history.state).toEqual(HISTORY_STATE)
    expect(pushState).not.toHaveBeenCalled()
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it('consults with a 2-hour duration when the link has none, without a correction', async () => {
    fetchSpy.mockResolvedValue(evaluated(TWO_DAYS))

    const view = await open('/localizacions/#lat=42.8806&lon=-8.5457')

    expect(await requestBody(0)).toEqual({ latitude: 42.8806, longitude: -8.5457, durationHours: 2 })
    expect(field(view, '#location-duration')).toBe('2')
    expect(linkStatus(view).text()).toBe('')
    expect(shownDay(view)).toBe('2026-10-21')
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457')
  })

  it('requests nothing and repairs nothing on a plain visit', async () => {
    history.replaceState(HISTORY_STATE, '', '/localizacions/?ref=menu')
    const replaceState = vi.spyOn(history, 'replaceState')

    const view = wrapper = mount(LocationConsultation, { attachTo: document.body })
    await flushPromises()

    expect(fetchSpy).not.toHaveBeenCalled()
    expect(replaceState).not.toHaveBeenCalled()
    expect(linkStatus(view).text()).toBe('')
    expect(consultationStatus(view)).toBe('')
    expect(view.find('[data-confirmed-point]').exists()).toBe(false)
  })

  it('still lets the visitor confirm another point after opening a link', async () => {
    fetchSpy.mockResolvedValueOnce(evaluated(TWO_DAYS)).mockResolvedValueOnce(evaluated(TWO_DAYS, OTHER))
    const view = await open('/localizacions/#lat=42.8806&lon=-8.5457')

    await view.get('#location-latitude').setValue('43,3623')
    await view.get('#location-longitude').setValue('-8,4115')
    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()

    expect(fetchSpy).toHaveBeenCalledTimes(2)
    expect(await requestBody(1)).toEqual({ latitude: 43.3623, longitude: -8.4115, durationHours: 2 })
    expect(view.get('[data-confirmed-point]').text()).toBe('Punto consultado: latitude 43.3623, lonxitude -8.4115')
  })

  it('fills small fractional coordinates without exponent notation so form confirmation still works', async () => {
    const tiny = { latitude: 42.8806, longitude: -1e-7 }
    fetchSpy.mockResolvedValueOnce(evaluated(TWO_DAYS, tiny)).mockResolvedValueOnce(evaluated(TWO_DAYS, tiny))

    const view = await open('/localizacions/#lat=42.8806&lon=-0.0000001')

    expect(field(view, '#location-longitude')).toBe('-0.0000001')
    expect(view.get('[data-confirmed-point]').text()).toBe('Punto consultado: latitude 42.8806, lonxitude -0.0000001')

    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()

    expect(fetchSpy).toHaveBeenCalledTimes(2)
    expect(await requestBody(1)).toEqual({ latitude: 42.8806, longitude: -1e-7, durationHours: 2 })
  })
})

describe('repairing a location link', () => {
  it('never consults an invalid point, keeps the fields empty and replaces only the owned fields', async () => {
    const pushState = vi.spyOn(history, 'pushState')

    const view = await open('/localizacions/?ref=menu#lat=91&lon=-8.5457&durationHours=4&date=2026-10-22&utm=a%20b&utm=c')

    expect(fetchSpy).not.toHaveBeenCalled()
    expect(field(view, '#location-latitude')).toBe('')
    expect(field(view, '#location-longitude')).toBe('')
    expect(field(view, '#location-duration')).toBe('4')
    expect(view.find('[data-confirmed-point]').exists()).toBe(false)
    expect(address()).toBe('/localizacions/?ref=menu#durationHours=4&utm=a%20b&utm=c')
    expect(history.state).toEqual(HISTORY_STATE)
    expect(pushState).not.toHaveBeenCalled()
    expect(linkStatus(view).attributes('role')).toBe('status')
    expect(linkStatus(view).text()).toBe(
      'A ligazón tiña unhas coordenadas incompletas ou non válidas, así que non se consultou ningún punto e quitáronse da ligazón. '
      + 'A data da ligazón quitouse porque non ía cun punto válido.',
    )
  })

  it('rejects a point missing one axis', async () => {
    const view = await open('/localizacions/#lat=42.8806')

    expect(fetchSpy).not.toHaveBeenCalled()
    expect(address()).toBe('/localizacions/')
    expect(linkStatus(view).text()).toBe('A ligazón tiña unhas coordenadas incompletas ou non válidas, así que non se consultou ningún punto e quitáronse da ligazón.')
  })

  it('consults a valid point with 2 hours when the linked duration is malformed, explaining the repair', async () => {
    fetchSpy.mockResolvedValue(evaluated(TWO_DAYS))

    const view = await open('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=3')

    expect(await requestBody(0)).toEqual({ latitude: 42.8806, longitude: -8.5457, durationHours: 2 })
    expect(field(view, '#location-duration')).toBe('2')
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=2')
    expect(linkStatus(view).text()).toBe('A duración da ligazón non era válida, así que se usan 2 horas.')
  })

  it('drops a malformed date at once and shows the first day', async () => {
    fetchSpy.mockResolvedValue(evaluated(TWO_DAYS))

    const view = await open('/localizacions/#lat=42.8806&lon=-8.5457&date=2026-02-30')

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457')
    expect(linkStatus(view).text()).toBe('A data da ligazón non era válida e quitouse.')
    expect(shownDay(view)).toBe('2026-10-21')
  })

  it('keeps a duration without a point in the form but never consults, dropping its date', async () => {
    const view = await open('/localizacions/#durationHours=6&date=2026-10-22')

    expect(fetchSpy).not.toHaveBeenCalled()
    expect(field(view, '#location-duration')).toBe('6')
    expect(address()).toBe('/localizacions/#durationHours=6')
    expect(linkStatus(view).text()).toBe('A data da ligazón quitouse porque non ía cun punto válido.')
  })

  it('does not move focus when it explains corrections', async () => {
    const view = await open('/localizacions/#lat=x&lon=y&durationHours=9')

    expect(linkStatus(view).text()).not.toBe('')
    expect(document.activeElement).toBe(document.body)
  })

  it('explains corrections in Spanish on the Spanish entry', async () => {
    fetchSpy.mockResolvedValue(evaluated(TWO_DAYS))

    const view = await open('/es/localizaciones/#lat=42.8806&lon=-8.5457&durationHours=0&date=2026-13-01', 'es')

    expect(address()).toBe('/es/localizaciones/#lat=42.8806&lon=-8.5457&durationHours=2')
    expect(linkStatus(view).text()).toBe(
      'La duración del enlace no era válida, así que se usan 2 horas. La fecha del enlace no era válida y se ha quitado.',
    )
  })

  it('explains an invalid point in Spanish', async () => {
    const view = await open('/es/localizaciones/#lon=-8.5457', 'es')

    expect(linkStatus(view).text()).toBe('El enlace tenía unas coordenadas incompletas o no válidas, así que no se ha consultado ningún punto y se han quitado del enlace.')
  })
})

describe('the linked day', () => {
  it('falls back to the first day when the accepted evaluation has no windows on the linked date', async () => {
    fetchSpy.mockResolvedValue(evaluated(TWO_DAYS))

    const view = await open('/localizacions/?ref=menu#lat=42.8806&lon=-8.5457&date=2026-10-25&utm=x')

    expect(shownDay(view)).toBe('2026-10-21')
    expect(address()).toBe('/localizacions/?ref=menu#lat=42.8806&lon=-8.5457&utm=x')
    expect(history.state).toEqual(HISTORY_STATE)
    expect(linkStatus(view).text()).toBe('O día da ligazón non ten xanelas candidatas nesta consulta e quitouse da ligazón.')
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it('drops the linked date when the accepted evaluation offers no windows at all', async () => {
    fetchSpy.mockResolvedValue(evaluated({ status: 'no_forecast', reason: 'no_usable_run' }))

    const view = await open('/es/localizaciones/#lat=42.8806&lon=-8.5457&date=2026-10-22', 'es')

    expect(view.find('#location-day').exists()).toBe(false)
    expect(address()).toBe('/es/localizaciones/#lat=42.8806&lon=-8.5457')
    expect(linkStatus(view).text()).toBe('El día del enlace no tiene ventanas candidatas en esta consulta y se ha quitado del enlace.')
  })

  it('keeps the linked date through loading and a temporary failure, resolving it after a successful retry', async () => {
    const pending = controlledRequests()
    const view = await open('/localizacions/#lat=42.8806&lon=-8.5457&date=2026-10-22')
    const linked = '/localizacions/#lat=42.8806&lon=-8.5457&date=2026-10-22'

    expect(address()).toBe(linked)
    pending[0]!.settle(evaluated({ status: 'temporary_failure' }))
    await flushPromises()
    expect(address()).toBe(linked)
    expect(linkStatus(view).text()).toBe('')

    await view.get('[data-retry]').trigger('click')
    pending[1]!.settle(evaluated(TWO_DAYS))
    await flushPromises()

    expect(shownDay(view)).toBe('2026-10-22')
    expect(address()).toBe(linked)
    expect(linkStatus(view).text()).toBe('')
  })

  it('keeps the linked date through a transport failure', async () => {
    fetchSpy.mockRejectedValue(new TypeError('offline'))

    const view = await open('/localizacions/#lat=42.8806&lon=-8.5457&date=2026-10-22')

    expect(consultationStatus(view)).toBe('Non foi posible conectar co servizo. Téntao de novo.')
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&date=2026-10-22')
    expect(linkStatus(view).text()).toBe('')
  })

  it('preserves an exterior point refused by the server with its link intact', async () => {
    fetchSpy.mockResolvedValue(refused(422, 'outside_galicia'))

    const view = await open('/localizacions/#lat=40.4168&lon=-3.7038&durationHours=4&date=2026-10-22')

    expect(await requestBody(0)).toEqual({ latitude: 40.4168, longitude: -3.7038, durationHours: 4 })
    expect(consultationStatus(view)).toBe('O punto está fóra de Galicia. Sae Fora só valora puntos situados en Galicia.')
    expect(address()).toBe('/localizacions/#lat=40.4168&lon=-3.7038&durationHours=4&date=2026-10-22')
    expect(linkStatus(view).text()).toBe('')
  })

  it('keeps the linked date when the duration changes before it resolves', async () => {
    const pending = controlledRequests()
    const view = await open('/localizacions/#lat=42.8806&lon=-8.5457&date=2026-10-22')

    await view.get('#location-duration').setValue('4')
    pending[1]!.settle(evaluated(ready(4, '2026-10-21T10:00:00Z', '2026-10-22T10:00:00Z'), SELECTED, 4))
    await flushPromises()

    expect(fetchSpy).toHaveBeenCalledTimes(2)
    expect(shownDay(view)).toBe('2026-10-22')
  })

  it('is superseded by a new confirmation of the same point, which also withdraws the link corrections', async () => {
    const pending = controlledRequests()
    const view = await open('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=5&date=2026-10-22')
    expect(linkStatus(view).text()).not.toBe('')

    await view.get('[data-coordinate-form]').trigger('submit')
    pending[1]!.settle(evaluated(TWO_DAYS))
    pending[0]!.settle(evaluated(TWO_DAYS))
    await flushPromises()

    expect(fetchSpy).toHaveBeenCalledTimes(2)
    expect(shownDay(view)).toBe('2026-10-21')
    expect(linkStatus(view).text()).toBe('')
    expect(address()).toBe('/localizacions/#lat=42.8806&lon=-8.5457&durationHours=2')
  })
})
