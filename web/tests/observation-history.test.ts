import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'

import { numberLocales } from '../app/i18n/numeric-format'
import ObservationExplorer from '../app/observationhistory/ObservationExplorer.vue'

afterEach(() => vi.unstubAllGlobals())

it('opens a shared station date and distinguishes measured zero, interpolated data and gaps', async () => {
  history.replaceState({}, '', '/observacions/?station=10124&date=2024-02-29')
  const station = { id: 10124, name: 'Santiago-EOAS', firstDate: '2008-01-01', lastDate: '2026-12-08' }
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
  const coverage = view.get('details tbody tr')
  expect(coverage.get('th[scope="row"]').text()).toBe('Precipitación acumulada')
  expect(coverage.findAll('td').map(cell => cell.text())).toEqual(['29/2/2024', '29/2/2024', '1'])
  view.unmount()
})

it.each([
  [400, 'Revisa la estación y la fecha.'],
  [500, 'No se pudo consultar el archivo.'],
])('shows a localized status for HTTP %i', async (status, message) => {
  history.replaceState({}, '', '/es/observaciones/?station=10124&date=2024-02-29')
  vi.stubGlobal('fetch', vi.fn()
    .mockResolvedValueOnce(Response.json([{ id: 10124, name: 'Santiago-EOAS', firstDate: '2008-01-01', lastDate: '2026-12-08' }]))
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
  const station = { id: 10124, name: 'Santiago-EOAS', firstDate: '2008-01-01', lastDate: '2026-12-08' }
  const links = { sourceUrl: 'https://abertos.xunta.gal/', licenseUrl: 'https://creativecommons.org/licenses/by-sa/4.0/' }
  const hourly = Promise.withResolvers<Response>()
  const fetch = vi.fn()
    .mockResolvedValueOnce(Response.json([station]))
    .mockResolvedValueOnce(Response.json({
      ...links, station, date: '2026-10-25', coverage: [],
      measurements: [{ parameter: 'TA_MIN_1.5m', value: 7, unit: 'ºC', quality: 1 }],
    }))
    .mockReturnValueOnce(hourly.promise)
    .mockResolvedValueOnce(Response.json({ series: [] }))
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
  hourly.resolve(Response.json({ code: 'busy' }, { status: 503 }))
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
  // The quality reads on its own line yet keeps its spoken separator.
  expect(table.findAll('td').find(cell => cell.text().includes('L/m2'))?.text()).toBe('0 L/m2 · Interpolada')
  expect(table.find('time[datetime="2026-10-25T01:00:00Z"]').exists()).toBe(true)
  expect(view.text()).toContain('7 ºC')
  view.unmount()
})

it.each([
  ['gl', '/observacions/', 'Comparación interanual e contexto estacional', 'Non se puideron consultar as comparacións.', 'Comparacións dispoñibles.', 'Sen equivalente'],
  ['es', '/es/observaciones/', 'Comparación interanual y contexto estacional', 'No se pudieron consultar las comparaciones.', 'Comparaciones disponibles.', 'Sin equivalente'],
] as const)('loads comparisons automatically and retries independently in %s', async (locale, path, title, failure, ready, noEquivalent) => {
  history.replaceState({}, '', `${path}?station=10124&date=2024-02-29`)
  const station = { id: 10124, name: 'Santiago-EOAS', firstDate: '2008-01-01', lastDate: '2026-12-08' }
  const links = { sourceUrl: 'https://abertos.xunta.gal/', licenseUrl: 'https://creativecommons.org/licenses/by-sa/4.0/' }
  const hourly = Promise.withResolvers<Response>()
  const comparison = Promise.withResolvers<Response>()
  const fetch = vi.fn()
    .mockResolvedValueOnce(Response.json([station]))
    .mockResolvedValueOnce(Response.json({
      ...links, station, date: '2024-02-29', coverage: [],
      measurements: [{ parameter: 'PP_SUM_1.5m', value: 7, unit: 'L/m2', quality: 1 }],
    }))
    .mockReturnValueOnce(hourly.promise)
    .mockReturnValueOnce(comparison.promise)
    .mockResolvedValueOnce(Response.json({
      series: [{
        parameter: 'PP_SUM_1.5m', unit: 'L/m2', contributingYears: 2,
        years: [
          { year: 2020, exactDate: '2020-02-29', exactValue: 0, validDays: 2, seasonalMedian: 2 },
          { year: 2021, validDays: 1, seasonalMedian: 8 },
        ],
      }],
    }))
  vi.stubGlobal('fetch', fetch)
  const view = mount(ObservationExplorer, { props: { locale, path } })
  try {
    await flushPromises()
    expect(fetch.mock.calls[3]?.[0].url).toContain('/days/2024-02-29/comparisons')
    const comparisonTab = view.findAll('[role="tab"]').find(item => item.text() === title)
    expect(comparisonTab).toBeDefined()
    await comparisonTab!.trigger('mousedown', { button: 0 })
    const heading = view.findAll('h3').find(item => item.text() === title)
    expect(heading).toBeDefined()
    const section = view.get(`section[aria-labelledby="${heading?.attributes('id')}"]`)
    hourly.resolve(Response.json({ code: 'busy' }, { status: 503 }))
    comparison.resolve(Response.json({}, { status: 500 }))
    await flushPromises()
    expect(section.get('[role="status"]').text()).toBe(failure)
    expect(view.text()).toContain('7 L/m2')
    const retry = section.get('button')
    const retryLabel = retry.text()
    await retry.trigger('click')
    await flushPromises()
    expect(section.get('[role="status"]').text()).toBe(ready)
    expect(section.get('table').text()).toContain('0 L/m2')
    expect(section.get('table').text()).toContain(noEquivalent)
    expect(section.get('table').text()).toContain('8 L/m2')
    expect(section.findAll('button').some(item => item.text() === retryLabel)).toBe(false)
    expect(fetch).toHaveBeenCalledTimes(5)
  } finally {
    view.unmount()
  }
})

it('shows no hourly readings for a valid archived day without daily measurements', async () => {
  history.replaceState({}, '', '/observacions/?station=10124&date=2024-02-29')
  const station = { id: 10124, name: 'Santiago-EOAS', firstDate: '2008-01-01', lastDate: '2026-12-08' }
  const fetch = vi.fn(async (request: Request) => {
    const path = new URL(request.url).pathname
    if (path.endsWith('/hours')) return Response.json({ code: 'invalid_request' }, { status: 400 })
    if (path.endsWith('/comparisons')) return Response.json({ series: [] })
    if (path.endsWith('/2024-02-29')) {
      return Response.json({
        station, date: '2024-02-29', measurements: [], coverage: [],
        sourceUrl: 'https://abertos.xunta.gal/', licenseUrl: 'https://creativecommons.org/licenses/by-sa/4.0/',
      })
    }
    return Response.json([station])
  })
  vi.stubGlobal('fetch', fetch)
  const view = mount(ObservationExplorer, { props: { locale: 'gl', path: '/observacions/' } })
  try {
    await flushPromises()
    expect(view.text()).toContain('Non hai rexistros para esta estación e data.')
    expect(view.text()).toContain('Non hai lecturas horarias para esta estación e data.')
    const comparisonTab = view.findAll('[role="tab"]').find(item => item.text() === 'Comparación interanual e contexto estacional')
    expect(comparisonTab).toBeDefined()
    await comparisonTab!.trigger('mousedown', { button: 0 })
    const panel = view.get('[role="tabpanel"][data-state="active"]')
    expect(panel.text()).toContain('Non hai medidas orixinais válidas para a comparación.')
    expect(panel.find('button').exists()).toBe(false)
  } finally {
    view.unmount()
  }
})

it('loads both views in parallel and shares the selected variable while exploring annual rows', async () => {
  history.replaceState({}, '', '/observacions/?station=10124&date=2024-02-29')
  const station = { id: 10124, name: 'Santiago-EOAS', firstDate: '2008-01-01', lastDate: '2026-12-08' }
  const links = { sourceUrl: 'https://abertos.xunta.gal/', licenseUrl: 'https://creativecommons.org/licenses/by-sa/4.0/' }
  const hourly = Promise.withResolvers<Response>()
  const comparisons = Promise.withResolvers<Response>()
  const fetch = vi.fn(async (request: Request) => {
    const path = new URL(request.url).pathname
    if (path.endsWith('/hours')) return hourly.promise
    if (path.endsWith('/comparisons')) return comparisons.promise
    if (path.endsWith('/2024-02-29')) {
      return Response.json({ ...links, station, date: '2024-02-29', coverage: [], measurements: [] })
    }
    return Response.json([station])
  })
  vi.stubGlobal('fetch', fetch)
  const view = mount(ObservationExplorer, { props: { locale: 'gl', path: '/observacions/' } })
  const tab = (label: string) => {
    const result = view.findAll('[role="tab"]').find(item => item.isVisible() && item.text() === label)
    expect(result, label).toBeDefined()
    return result!
  }
  const annualTitle = 'Comparación interanual e contexto estacional'
  const years = Array.from({ length: 12 }, (_, index) => ({
    year: 2008 + index, validDays: index + 1, seasonalMedian: 12 - index,
  }))

  try {
    await flushPromises()
    expect(fetch.mock.calls.slice(2).map(([request]) => new URL(request.url).pathname.split('/').at(-1)).sort())
      .toEqual(['comparisons', 'hours'])
    expect(tab('Detalle horario').attributes('aria-selected')).toBe('true')
    comparisons.resolve(Response.json({
      series: [
        { parameter: 'TA_MIN_1.5m', unit: 'ºC', contributingYears: 12, seasonalMedian: 6.5, years },
        { parameter: 'VV_MAX_10m', unit: 'm/s', contributingYears: 12, seasonalMedian: 6.5, years },
        { parameter: 'VV_MAX_10m', unit: 'km/h', contributingYears: 12, seasonalMedian: 6.5, years },
      ],
    }))
    hourly.resolve(Response.json({
      ...links,
      measurements: [
        { instant: '2024-02-29T01:00:00Z', parameter: 'TA_MIN_1.5m', value: 7, unit: 'ºC', quality: 1 },
        { instant: '2024-02-29T01:00:00Z', parameter: 'VV_RACHA_10m', value: 4, unit: 'm/s', quality: 1 },
      ],
    }))
    await flushPromises()
    const hourlyPanel = view.get('[role="tabpanel"][data-state="active"]')
    expect(hourlyPanel.findAll('tbody tr')).toHaveLength(10)
    await hourlyPanel.get('input').setValue('4 m/s')
    expect(hourlyPanel.findAll('tbody tr')).toHaveLength(1)
    expect(hourlyPanel.get('tbody tr').text()).toContain('4 m/s')
    await tab('Racha máxima').trigger('mousedown', { button: 0 })
    await tab(annualTitle).trigger('mousedown', { button: 0 })
    expect(tab('Racha máxima (m/s)').attributes('aria-selected')).toBe('true')
    await tab('Racha máxima (km/h)').trigger('mousedown', { button: 0 })
    expect(tab('Racha máxima (km/h)').attributes('aria-selected')).toBe('true')
    const panel = view.get('[role="tabpanel"][data-state="active"] [role="tabpanel"][data-state="active"]')
    expect(panel.findAll('tbody tr')).toHaveLength(10)
    await panel.get('th:last-child button').trigger('click')
    expect(panel.get('tbody tr th').text()).toBe('2019')
    await panel.get('input').setValue('2008')
    expect(panel.findAll('tbody tr')).toHaveLength(1)
    expect(panel.get('tbody tr th').text()).toBe('2008')
    await tab('Temperatura mínima').trigger('mousedown', { button: 0 })
    await tab('Detalle horario').trigger('mousedown', { button: 0 })
    expect(tab('Temperatura mínima').attributes('aria-selected')).toBe('true')
    expect(fetch).toHaveBeenCalledTimes(4)
  } finally {
    view.unmount()
  }
})

it.each([
  ['gl', '/observacions/', 'Datos orixinais válidos salvo indicación.', 'Orixinal válida', 'Sen medida', 'Data de inicio', 'Data de fin'],
  ['es', '/es/observaciones/', 'Datos originales válidos salvo indicación.', 'Original válida', 'Sin medida', 'Fecha de inicio', 'Fecha de fin'],
] as const)('states valid originals once per hourly table and sorts coverage in %s', async (locale, path, legend, original, missing, start, end) => {
  history.replaceState({}, '', `${path}?station=10124&date=2024-02-29`)
  const station = { id: 10124, name: 'Santiago-EOAS', firstDate: '2008-01-01', lastDate: '2026-12-08' }
  const links = { sourceUrl: 'https://abertos.xunta.gal/', licenseUrl: 'https://creativecommons.org/licenses/by-sa/4.0/' }
  const hour = { instant: '2024-02-29T01:00:00Z', unit: 'ºC' }
  vi.stubGlobal('fetch', vi.fn(async (request: Request) => {
    const requested = new URL(request.url).pathname
    if (requested.endsWith('/hours')) {
      return Response.json({ ...links, measurements: [
        { ...hour, parameter: 'TA_MIN_1.5m', value: 9.47, quality: 1 },
        { ...hour, parameter: 'TA_MAX_1.5m', quality: 1 },
        { ...hour, parameter: 'PP_SUM_1.5m', value: 2, quality: 3 },
      ] })
    }
    if (requested.endsWith('/comparisons')) return Response.json({ series: [] })
    if (requested.endsWith('/2024-02-29')) {
      return Response.json({
        ...links, station, date: '2024-02-29',
        coverage: [
          { parameter: 'TA_MIN_1.5m', firstDate: '2016-01-01', lastDate: '2026-12-20', days: 4007 },
          { parameter: 'PP_SUM_1.5m', firstDate: '2009-03-05', lastDate: '2026-01-02', days: 512 },
        ],
        measurements: [{ parameter: 'TA_MIN_1.5m', value: 7, unit: 'ºC', quality: 1 }],
      })
    }
    return Response.json([station])
  }))
  const view = mount(ObservationExplorer, { props: { locale, path } })
  try {
    await flushPromises()
    // Daily cards keep their own quality badge.
    expect(view.get('dl').text()).toContain(original)
    const hourly = view.get('[role="tabpanel"][data-state="active"]')
    const table = hourly.get('table')
    expect(hourly.text().split(legend)).toHaveLength(2)
    expect(table.text()).not.toContain(original)
    const cells = table.get('tbody tr').findAll('td').map(cell => cell.text())
    expect(cells.slice(0, 2)).toEqual(['9,47 ºC', missing])
    expect(cells[2]).toMatch(/^2 ºC · /)

    const coverage = view.get('details table')
    const headers = coverage.findAll('th[scope="col"]')
    expect(headers.map(cell => cell.text()).slice(1, 3)).toEqual([start, end])
    const firstRow = () => coverage.get('tbody tr').findAll('td').map(cell => cell.text())
    const grouped = new Intl.NumberFormat(numberLocales[locale], { useGrouping: 'always' }).format(4007)
    expect(grouped).not.toBe('4007')
    if (locale === 'es') expect(grouped).toBe('4.007')
    expect(firstRow()).toEqual(['1/1/2016', '20/12/2026', grouped])
    // Dates and day counts sort by value, not by their localized text.
    await headers[1]!.get('button').trigger('click')
    expect(headers[1]!.attributes('aria-sort')).toBe('ascending')
    expect(firstRow()[0]).toBe('5/3/2009')
    await headers[3]!.get('button').trigger('click')
    expect(firstRow()[2]).toBe('512')
  } finally {
    view.unmount()
  }
})
