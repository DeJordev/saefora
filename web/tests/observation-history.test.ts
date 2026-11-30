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
