import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'

import ObservationExplorer from '../app/observationhistory/ObservationExplorer.vue'

afterEach(() => vi.unstubAllGlobals())

it('opens a shared station date and distinguishes measured zero, interpolated data and gaps', async () => {
  history.replaceState({}, '', '/observacions/?station=10124&date=2024-02-29')
  const station = { id: 10124, name: 'Santiago-EOAS' }
  const fetch = vi.fn()
    .mockResolvedValueOnce(Response.json([station]))
    .mockResolvedValueOnce(Response.json({
      station, date: '2024-02-29', sourceUrl: 'https://abertos.xunta.gal/', licenseUrl: 'https://creativecommons.org/licenses/by-sa/4.0/',
      coverage: [{ parameter: 'PP_SUM_1.5m', firstDate: '2024-02-29', lastDate: '2024-02-29', days: 1 }],
      measurements: [
        { parameter: 'PP_SUM_1.5m', value: 0, unit: 'L/m2', quality: 1 },
        { parameter: 'TA_MIN_1.5m', value: 7.75, unit: 'ºC', quality: 5 },
      ],
    }))
  vi.stubGlobal('fetch', fetch)
  const view = mount(ObservationExplorer, { props: { locale: 'gl', path: '/observacions/' } })
  await flushPromises()
  expect(fetch.mock.calls[1]?.[0].url).toContain('/api/v1/observation-stations/10124/days/2024-02-29')
  expect(view.text()).toContain('0 L/m2')
  expect(view.text()).toContain('Interpolada')
  expect(view.text()).toContain('Sen medida')
  expect(view.get('details').text()).toContain('Días con medida (1)')
  view.unmount()
})

it.each([
  [400, 'Revisa la estación y la fecha.'],
  [500, 'No se pudo consultar el archivo.'],
])('shows a localized status for HTTP %i', async (status, message) => {
  history.replaceState({}, '', '/es/observaciones/?station=10124&date=2024-02-29')
  vi.stubGlobal('fetch', vi.fn()
    .mockResolvedValueOnce(Response.json([{ id: 10124, name: 'Santiago-EOAS' }]))
    .mockResolvedValueOnce(Response.json({}, { status })))
  const view = mount(ObservationExplorer, { props: { locale: 'es', path: '/es/observaciones/' } })
  await flushPromises()
  expect(view.get('[role="status"]').text()).toBe(message)
  view.unmount()
})

it.each([
  ['gl', '/observacions/', 'Cargando as horas…', 'Non se puideron consultar as horas.'],
  ['es', '/es/observaciones/', 'Cargando las horas…', 'No se pudieron consultar las horas.'],
] as const)('keeps the daily summary through hourly failure and retry in %s', async (locale, path, loading, failure) => {
  history.replaceState({}, '', `${path}?station=10124&date=2026-10-25`)
  const station = { id: 10124, name: 'Santiago-EOAS' }
  const links = { sourceUrl: 'https://abertos.xunta.gal/', licenseUrl: 'https://creativecommons.org/licenses/by-sa/4.0/' }
  const hourly = Promise.withResolvers<Response>()
  const fetch = vi.fn()
    .mockResolvedValueOnce(Response.json([station]))
    .mockResolvedValueOnce(Response.json({
      ...links, station, date: '2026-10-25', coverage: [],
      measurements: [{ parameter: 'TA_MIN_1.5m', value: 7, unit: 'ºC', quality: 1 }],
    }))
    .mockReturnValueOnce(hourly.promise)
    .mockResolvedValueOnce(Response.json({
      ...links,
      measurements: [{ instant: '2026-10-25T01:00:00Z', parameter: 'PP_SUM_1.5m', value: 0, unit: 'L/m2', quality: 5 }],
    }))
  vi.stubGlobal('fetch', fetch)
  const view = mount(ObservationExplorer, { props: { locale, path } })
  await flushPromises()
  expect(view.text()).toContain(loading)
  expect(view.text()).toContain('7 ºC')
  expect(fetch.mock.calls[2]?.[0].url).toContain('/api/v1/observation-stations/10124/days/2026-10-25/hours')
  hourly.resolve(Response.json({ status: 'unavailable' }, { status: 503 }))
  await flushPromises()
  expect(view.text()).toContain(failure)
  expect(view.text()).toContain('7 ºC')
  const button = view.findAll('button').find(button => button.text() === 'Reintentar')
  expect(button).toBeDefined()
  await button?.trigger('click')
  await flushPromises()
  const table = view.get('table')
  expect(table.text()).toContain('0 L/m2')
  expect(table.text()).toContain('Interpolada')
  expect(table.find('time[datetime="2026-10-25T01:00:00Z"]').exists()).toBe(true)
  expect(view.text()).toContain('7 ºC')
  view.unmount()
})
