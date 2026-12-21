import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import ObservationExplorer from '../app/observationhistory/ObservationExplorer.vue'
import ObservationHours from '../app/observationhistory/ObservationHours.vue'

const santiago = { id: 10124, name: 'Santiago-EOAS', latitude: 42.8757, longitude: -8.5594, firstDate: '2008-01-01', lastDate: '2026-12-08' }
const coruna = { id: 10045, name: 'A Coruña', latitude: 43.367, longitude: -8.4214, firstDate: '2010-05-01', lastDate: '2026-12-09' }
const empty = { id: 1, name: 'Sen arquivo', latitude: 43.36, longitude: -8.42 }
const links = { sourceUrl: 'https://abertos.xunta.gal/', licenseUrl: 'https://creativecommons.org/licenses/by-sa/4.0/' }

let fetch: ReturnType<typeof vi.fn>
const mounted: ReturnType<typeof mount>[] = []

function archive(inventory: unknown[]) {
  fetch = vi.fn(async (request: Request) => {
    const path = new URL(request.url).pathname
    if (path.endsWith('/observation-stations')) return Response.json(inventory)
    if (path.endsWith('/hours') || path.endsWith('/comparisons')) return new Promise<Response>(() => {})
    const [, stationId, date] = /observation-stations\/(\d+)\/days\/([\d-]+)$/.exec(path) ?? []
    const station = [santiago, coruna, empty].find(item => String(item.id) === stationId)
    return Response.json({
      ...links, station: { id: station?.id, name: station?.name }, date,
      measurements: [{ parameter: 'TA_MIN_1.5m', value: 7, unit: 'ºC', quality: 1 }],
      coverage: [{ parameter: 'TA_MIN_1.5m', firstDate: '2008-01-01', lastDate: '2026-12-08', days: 6500 }],
    })
  })
  vi.stubGlobal('fetch', fetch)
}

function dayRequests(): string[] {
  return fetch.mock.calls.map(([request]) => new URL((request as Request).url).pathname).filter(path => /\/days\/[\d-]+$/.test(path))
}

async function open(locale: 'gl' | 'es' = 'gl') {
  const view = mount(ObservationExplorer, { props: { locale, path: '/observacions/' }, attachTo: document.body })
  mounted.push(view)
  await flushPromises()
  return view
}

function dateInput(view: ReturnType<typeof mount>) {
  return view.get<HTMLInputElement>('#observation-date')
}

function nearestButton(view: ReturnType<typeof mount>) {
  const button = view.findAll('button').find(item => item.text() === 'Estación máis próxima')
  if (!button) throw new Error('nearest-station button not found')
  return button
}

beforeEach(() => {
  history.replaceState({}, '', '/observacions/')
  localStorage.clear()
})

afterEach(() => {
  mounted.splice(0).forEach(view => view.unmount())
  vi.unstubAllGlobals()
})

it('preloads Santiago-EOAS on its last archived date without touching the address', async () => {
  archive([empty, coruna, santiago])
  const view = await open()

  expect(dayRequests()).toEqual(['/api/v1/observation-stations/10124/days/2026-12-08'])
  expect(view.get('#observation-station').element).toHaveProperty('value', 'Santiago-EOAS')
  expect(view.get<HTMLInputElement>('input[type="hidden"][name="station"]').element.value).toBe('10124')
  expect(dateInput(view).element.value).toBe('2026-12-08')
  expect(dateInput(view).attributes()).toMatchObject({ min: '2008-01-01', max: '2026-12-08' })
  expect(view.get('h2').text()).toContain('Santiago-EOAS')
  expect(window.location.search).toBe('')
})

it('opens no day when no station has an archive', async () => {
  archive([empty])
  const view = await open()

  expect(dayRequests()).toEqual([])
  expect(view.find('h2').exists()).toBe(false)
})

it('keeps the date inside the newly chosen station range', async () => {
  history.replaceState({}, '', '/observacions/?station=10124&date=2009-03-01')
  archive([santiago, coruna])
  const view = await open()
  const input = view.get('#observation-station')

  await input.setValue('Coruña')
  await flushPromises()
  await input.trigger('keydown', { key: 'ArrowDown' })
  await input.trigger('keydown', { key: 'Enter' })
  await flushPromises()

  expect(view.get<HTMLInputElement>('input[type="hidden"][name="station"]').element.value).toBe('10045')
  expect(dateInput(view).element.value).toBe('2010-05-01')
  expect(dateInput(view).attributes()).toMatchObject({ min: '2010-05-01', max: '2026-12-09' })
})

it('warns about a station without archive and blocks the query', async () => {
  history.replaceState({}, '', '/observacions/?station=1&date=2020-01-01')
  archive([santiago, empty])
  const view = await open()

  expect(view.text()).toContain('Esta estación aínda non ten rexistros arquivados.')
  expect(view.get('button[type="submit"]').attributes()).toHaveProperty('disabled')
  expect(dayRequests()).toEqual([])
})

it('asks for the position only on click and keeps it out of storage and requests', async () => {
  archive([santiago, coruna, empty])
  const getCurrentPosition = vi.fn((success: PositionCallback) => {
    success({ coords: { latitude: 43.36123, longitude: -8.41987 } } as GeolocationPosition)
  })
  vi.stubGlobal('navigator', { ...navigator, geolocation: { getCurrentPosition } })
  const view = await open()
  expect(getCurrentPosition).not.toHaveBeenCalled()

  await nearestButton(view).trigger('click')
  await flushPromises()

  expect(getCurrentPosition).toHaveBeenCalledTimes(1)
  expect(dayRequests().at(-1)).toBe('/api/v1/observation-stations/10045/days/2026-12-09')
  expect(view.get('h2').text()).toContain('A Coruña')
  expect(window.location.search).toBe('')
  expect(Object.keys(localStorage)).toEqual([])
  const sent = fetch.mock.calls.map(([request]) => (request as Request).url).join(' ')
  expect(sent).not.toMatch(/43\.36|8\.41/)
})

it.each([
  ['denied', { getCurrentPosition: (_: PositionCallback, failure: PositionErrorCallback) => failure({ code: 1 } as GeolocationPositionError) }],
  ['missing', undefined],
])('keeps the current station when the position is %s', async (_, geolocation) => {
  archive([santiago, coruna])
  vi.stubGlobal('navigator', { ...navigator, geolocation })
  const view = await open()

  await nearestButton(view).trigger('click')
  await flushPromises()

  expect(view.text()).toContain('Non se puido obter a túa posición. Mantense a estación actual.')
  expect(view.get('h2').text()).toContain('Santiago-EOAS')
  expect(dayRequests()).toEqual(['/api/v1/observation-stations/10124/days/2026-12-08'])
})

it('shows the archive coverage as a table with the range and the day count', async () => {
  archive([santiago])
  const view = await open('es')

  const table = view.get('details table')
  expect(table.findAll('th[scope="col"]').map(cell => cell.text())).toEqual(['Variable', 'Fecha de inicio', 'Fecha de fin', 'Días con medida'])
  expect(table.get('tbody tr').text()).toContain('Temperatura mínima')
  expect(table.get('tbody tr').text()).toContain('1/1/2008')
  expect(table.get('tbody tr').text()).toContain('8/12/2026')
  expect(table.get('tbody tr').text()).toContain('6.500')
})

it('shows the nearest station even when the preloaded day answers later', async () => {
  const preload = Promise.withResolvers<Response>()
  archive([santiago, coruna])
  const answer = fetch.getMockImplementation()!
  fetch.mockImplementation(async (request: Request) => {
    if (new URL(request.url).pathname.endsWith('/10124/days/2026-12-08')) {
      await preload.promise
    }
    return answer(request)
  })
  vi.stubGlobal('navigator', {
    ...navigator,
    geolocation: { getCurrentPosition: (success: PositionCallback) => success({ coords: { latitude: 43.36, longitude: -8.42 } } as GeolocationPosition) },
  })
  const view = await open()

  await nearestButton(view).trigger('click')
  await flushPromises()
  preload.resolve(new Response())
  await flushPromises()

  expect(view.get('h2').text()).toContain('A Coruña')
})

it('disables nearest-station lookup when no station has an archive', async () => {
  archive([empty])
  const getCurrentPosition = vi.fn()
  vi.stubGlobal('navigator', { ...navigator, geolocation: { getCurrentPosition } })
  const view = await open()

  const button = nearestButton(view)
  expect(button.attributes()).toHaveProperty('disabled')
  await button.trigger('click')
  expect(getCurrentPosition).not.toHaveBeenCalled()
})

it('keeps hourly seasonal bands when nearest-station lookup picks the displayed station day', async () => {
  fetch = vi.fn(async (request: Request) => {
    const path = new URL(request.url).pathname
    if (path.endsWith('/observation-stations')) return Response.json([santiago, coruna])
    if (path.endsWith('/hours')) {
      return Response.json({
        ...links,
        measurements: [
          { instant: '2026-12-08T01:00:00Z', parameter: 'TA_MIN_1.5m', value: 7.2, unit: 'ºC', quality: 1 },
        ],
      })
    }
    if (path.endsWith('/comparisons')) {
      return Response.json({
        series: [{
          parameter: 'TA_MIN_1.5m',
          unit: 'ºC',
          contributingYears: 2,
          seasonalMedian: 9.0,
          years: [
            { year: 2024, exactDate: '2024-12-08', exactValue: 8.5, validDays: 30, seasonalMedian: 8.0 },
            { year: 2025, exactDate: '2025-12-08', exactValue: 9.5, validDays: 31, seasonalMedian: 10.0 },
          ],
        }],
      })
    }
    return Response.json({
      ...links,
      station: { id: santiago.id, name: santiago.name },
      date: santiago.lastDate,
      measurements: [{ parameter: 'TA_MIN_1.5m', value: 7, unit: 'ºC', quality: 1 }],
      coverage: [],
    })
  })
  vi.stubGlobal('fetch', fetch)
  vi.stubGlobal('navigator', {
    ...navigator,
    geolocation: {
      getCurrentPosition: (success: PositionCallback) => success({
        coords: { latitude: santiago.latitude, longitude: santiago.longitude },
      } as GeolocationPosition),
    },
  })
  const view = await open()
  const hours = view.getComponent(ObservationHours)
  expect(hours.find('[data-seasonal-band]').exists()).toBe(true)

  await nearestButton(view).trigger('click')
  await flushPromises()

  expect(hours.find('[data-seasonal-band]').exists()).toBe(true)
})
