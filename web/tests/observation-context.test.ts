import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'

import ObservationContext from '../app/observationhistory/ObservationContext.vue'

const boundaryLatitude = 10 / 6371 * 180 / Math.PI
const point = { order: 1, latitude: 0, longitude: 0, altitudeMeters: 100 }
const stations = [
  { id: 2, name: 'Both limits', latitude: boundaryLatitude, longitude: 0, altitudeMeters: 300 },
  { id: 5, name: 'Missing elevation', latitude: 0, longitude: 0 },
  { id: 4, name: 'Over elevation', latitude: 0, longitude: 0, altitudeMeters: 300.01 },
  { id: 3, name: 'Over distance', latitude: boundaryLatitude + 0.000001, longitude: 0, altitudeMeters: 100 },
  { id: 1, name: 'Nearest', latitude: 0, longitude: 0, altitudeMeters: 0 },
]

afterEach(() => vi.unstubAllGlobals())

it('suggests the nearest qualified station and submits the alternative through the direct explorer', async () => {
  const fetch = vi.fn(async () => Response.json(stations))
  vi.stubGlobal('fetch', fetch)
  const view = mount(ObservationContext, { props: {
    locale: 'gl', points: [point, { ...point, order: 2, latitude: 1 }],
  } })
  expect(fetch).not.toHaveBeenCalled()
  await view.get('select').setValue('1')
  await flushPromises()
  const form = view.get('form')
  const select = form.get<HTMLSelectElement>('select[name="station"]')
  expect(select.findAll('option').map(option => option.text())).toEqual(['Nearest', 'Both limits'])
  expect(select.element.value).toBe('1')
  await select.setValue('2')
  await form.get('input[name="date"]').setValue('2024-02-29')
  expect(view.text()).toContain('10 km')
  expect(view.text()).toContain('200 m')
  expect(form.attributes('action')).toBe('/observacions/')
  expect([...new FormData(form.element as HTMLFormElement)]).toEqual([
    ['station', '2'], ['date', '2024-02-29'],
  ])
  await view.get('select').setValue('2')
  expect(view.find('form').exists()).toBe(false)
  expect(view.get('[role="status"]').text()).toContain('Ningunha estación')
  expect(view.get('a').attributes('href')).toBe('/observacions/')
  await view.get('select').setValue('1')
  expect(view.get<HTMLInputElement>('input[name="date"]').element.value).toBe('2024-02-29')
  expect(view.get<HTMLSelectElement>('select[name="station"]').element.value).toBe('1')
  expect(fetch).toHaveBeenCalledTimes(1)
  view.unmount()
})

it('keeps the chosen station when a route replacement delivers the same points again', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => Response.json(stations)))
  const view = mount(ObservationContext, { props: { locale: 'gl', points: [point] } })
  await view.get('select').setValue('1')
  await flushPromises()
  await view.get('select[name="station"]').setValue('2')

  await view.setProps({ points: [{ ...point }] })

  expect(view.get<HTMLSelectElement>('select[name="station"]').element.value).toBe('2')
  view.unmount()
})

it('suggests the nearest station again for another point where the chosen one still qualifies', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => Response.json(stations)))
  const view = mount(ObservationContext, { props: { locale: 'gl', points: [point, { ...point, order: 2 }] } })
  await view.get('select').setValue('1')
  await flushPromises()
  await view.get('select[name="station"]').setValue('2')

  await view.get('select').setValue('2')

  expect(view.get<HTMLSelectElement>('select[name="station"]').element.value).toBe('1')
  view.unmount()
})

it('offers direct selection without fetching for a location without altitude', () => {
  const fetch = vi.fn()
  vi.stubGlobal('fetch', fetch)
  const view = mount(ObservationContext, { props: { locale: 'es', location: { latitude: 42, longitude: -8 } } })
  expect(view.get('[role="status"]').text()).toMatch(/altitud/)
  expect(view.get('a').attributes('href')).toBe('/es/observaciones/')
  expect(view.find('form').exists()).toBe(false)
  expect(fetch).not.toHaveBeenCalled()
  view.unmount()
})

it('reports inventory failure with a direct route to the archive', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => Response.json({}, { status: 500 })))
  const view = mount(ObservationContext, { props: { locale: 'es', points: [point] } })
  await view.get('select').setValue('1')
  await flushPromises()
  expect(view.get('[role="status"]').text()).toMatch(/No se pudieron cargar/)
  expect(view.get('a').attributes('href')).toBe('/es/observaciones/')
  view.unmount()
})
