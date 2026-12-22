import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { messages } from '../app/i18n/messages'
import RouteCatalogue from '../app/routeexperience/RouteCatalogue.vue'
import { listRoutes } from '../generated'
import type { ManualRouteSummary, RouteList, SourceName, SyncedRouteSummary } from '../generated/types.gen'

vi.mock('../generated', () => ({
  listRoutes: vi.fn(),
}))

const mockedListRoutes = vi.mocked(listRoutes)

type ListResult = Awaited<ReturnType<typeof listRoutes>>

function deferredRequests() {
  const settlements: Array<(result: ListResult) => void> = []
  const rejections: Array<(reason: unknown) => void> = []
  mockedListRoutes.mockImplementation(() => new Promise<ListResult>((resolve, reject) => {
    settlements.push(resolve)
    rejections.push(reject)
  }) as ReturnType<typeof listRoutes>)
  return { settlements, rejections }
}

function success(page: RouteList): ListResult {
  return { data: page, error: undefined } as ListResult
}

function failure(error: unknown): ListResult {
  return { data: undefined, error } as ListResult
}

function summary(overrides: Partial<ManualRouteSummary> = {}): ManualRouteSummary {
  return {
    id: 'route-a',
    origin: 'manual',
    name: { gl: 'Fervenza do Toxa', es: 'Cascada del Toxa' },
    shortDescription: { gl: 'Descrición privada da tarxeta', es: 'Descripción de la tarjeta' },
    distanceMeters: 12345,
    ascentMeters: 845.6,
    intendedDurationMinutes: 220,
    bbox: [-8.2, 42.6, -8.1, 42.7],
    ...overrides,
  }
}

function syncedSummary(id: string, name: SourceName, stage: Partial<SyncedRouteSummary> = {}): SyncedRouteSummary {
  const { distanceMeters, ascentMeters, intendedDurationMinutes, bbox } = summary()
  return { id, origin: 'synced', name, displayName: name.text, distanceMeters, ascentMeters, intendedDurationMinutes, bbox, ...stage }
}

const locales = ['gl', 'es'] as const

let wrapper: VueWrapper | undefined

function mountCatalogue(locale: 'gl' | 'es') {
  wrapper = mount(RouteCatalogue, { props: { locale }, attachTo: document.body })
  return wrapper
}

function tableRows(catalogue: VueWrapper) {
  return catalogue.findAll('table tbody tr')
}

function routeLinks(catalogue: VueWrapper) {
  return catalogue.findAll('a[data-route-link]')
}

beforeEach(() => {
  mockedListRoutes.mockReset()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

describe('RouteCatalogue', () => {
  it.each(locales)('requests %s batches of 100 with an owned signal and shows loading', (locale) => {
    deferredRequests()
    const text = messages[locale].catalogue

    const catalogue = mountCatalogue(locale)

    expect(mockedListRoutes).toHaveBeenCalledTimes(1)
    const options = mockedListRoutes.mock.calls[0]![0]!
    expect(options.query).toEqual({ limit: 100 })
    expect(options.signal).toBeInstanceOf(AbortSignal)
    expect(catalogue.get('[role="status"]').text()).toBe(text.loading)
    expect(catalogue.text()).not.toContain(text.empty)
    expect(catalogue.find('button').exists()).toBe(false)
    expect(catalogue.find('table').exists()).toBe(false)
    expect(catalogue.html()).not.toContain('space-y-')
    expect(catalogue.html()).not.toContain('max-w-2xl')
  })

  it.each(locales)('explains an empty %s catalogue without a retry control', async (locale) => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue(locale)

    settlements[0]!(success({ items: [] }))
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(messages[locale].catalogue.empty)
    expect(catalogue.find('table').exists()).toBe(false)
    expect(catalogue.find('button').exists()).toBe(false)
  })

  it('shows Galician facts in UiDataTable with visually-hidden loaded status', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue('gl')

    settlements[0]!(success({ items: [summary()] }))
    await flushPromises()

    const status = catalogue.get('[role="status"]')
    expect(status.classes()).toContain('visually-hidden')
    expect(status.text()).toBe(messages.gl.catalogue.loaded)
    expect(catalogue.findAll('thead th').map(th => th.text().trim())).toEqual([
      'Ruta', 'Duración', 'Distancia', 'Desnivel', 'Orixe',
    ])
    const row = tableRows(catalogue)[0]!
    const link = row.get('th a[data-route-link]')
    expect(link.text()).toBe('Fervenza do Toxa')
    expect(link.attributes('href')).toBe('/rutas/route-a/')
    expect(link.attributes('lang')).toBeUndefined()
    expect(row.findAll('td').map(td => td.text().trim())).toEqual(['3 h 40 min', '12,3 km', '846 m', 'Manual'])
    expect(catalogue.text()).not.toContain('Descrición privada')
  })

  it('uses reviewed Spanish names and marks the Galician fallback language', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue('es')

    settlements[0]!(success({
      items: [
        summary(),
        summary({ id: 'route-b', name: { gl: 'Camiño dos Muíños' }, distanceMeters: 8000, ascentMeters: 120 }),
      ],
    }))
    await flushPromises()

    const links = routeLinks(catalogue)
    expect(links.map(link => link.text())).toEqual(['Cascada del Toxa', 'Camiño dos Muíños'])
    expect(links.map(link => link.attributes('href'))).toEqual(['/es/rutas/route-a/', '/es/rutas/route-b/'])
    expect(links[0]!.attributes('lang')).toBeUndefined()
    expect(links[1]!.attributes('lang')).toBe('gl')
    expect(tableRows(catalogue)[1]!.findAll('td').map(td => td.text().trim()))
      .toEqual(['3 h 40 min', '8 km', '120 m', 'Manual'])
  })

  it.each([
    ['gl', [undefined, 'es', '']],
    ['es', ['gl', undefined, '']],
  ] as const)('shows source names in their own language in %s', async (locale, languages) => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue(locale)

    settlements[0]!(success({
      items: [
        syncedSummary('route-a', { text: 'Ruta da Pedra e da Auga', lang: 'gl' }),
        syncedSummary('route-b', { text: 'Ruta del Río', lang: 'es' }),
        syncedSummary('route-c', { text: 'Sigüeiro-Santiago', lang: 'und' }),
      ],
    }))
    await flushPromises()

    const links = routeLinks(catalogue)
    expect(links.map(link => link.text())).toEqual(['Ruta da Pedra e da Auga', 'Ruta del Río', 'Sigüeiro-Santiago'])
    expect(links.map(link => link.attributes('lang'))).toEqual(languages)
  })

  it.each([
    ['gl', 'Manual', 'Fonte aberta'],
    ['es', 'Manual', 'Fuente abierta'],
  ] as const)('distinguishes synced routes from manual ones in %s', async (locale, manualLabel, syncedLabel) => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue(locale)

    settlements[0]!(success({
      items: [summary(), syncedSummary('route-b', { text: 'Ruta do Río', lang: 'gl' })],
    }))
    await flushPromises()

    expect(tableRows(catalogue).map(row => row.findAll('td')[3]!.text().trim())).toEqual([manualLabel, syncedLabel])
  })

  it.each([
    ['gl', 'Etapa do Camiño de Inverno'],
    ['es', 'Etapa del Camino de Invierno'],
  ] as const)('shows the readable name and Camiño of a stage in %s and finds it by either name', async (locale, stage) => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue(locale)
    settlements[0]!(success({
      items: [
        syncedSummary('route-a', { text: 'MONFORTE_DE_LEMOS-CHANTADA', lang: 'und' }, { displayName: 'Monforte de Lemos – Chantada', camino: 'inverno' }),
        syncedSummary('route-b', { text: 'Ruta do Río', lang: 'gl' }),
      ],
    }))
    await flushPromises()

    expect(routeLinks(catalogue).map(link => link.text())).toEqual(['Monforte de Lemos – Chantada', 'Ruta do Río'])
    expect(tableRows(catalogue).map(row => row.find('[data-camino]').exists())).toEqual([true, false])
    expect(tableRows(catalogue)[0]!.get('[data-camino]').text()).toBe(stage)

    const search = catalogue.get('input[type="search"]')
    for (const query of ['monforte de lemos – chantada', 'MONFORTE_DE_LEMOS-CHANTADA', 'monforte de lemos - chantada', stage]) {
      await search.setValue(query)
      expect(routeLinks(catalogue).map(link => link.text()), query).toEqual(['Monforte de Lemos – Chantada'])
    }
  })

  it('supports searching, sorting by metrics/origin and paginating routes', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue('gl')
    const items = Array.from({ length: 12 }, (_, idx) => summary({
      id: `route-${idx + 1}`,
      name: { gl: idx === 11 ? 'Camiño do Faro' : `Ruta ${String(idx + 1).padStart(2, '0')}` },
      intendedDurationMinutes: 60 + (12 - idx) * 15,
      distanceMeters: (idx + 1) * 1000,
      ascentMeters: idx * 50,
    }))
    items[0] = syncedSummary('route-1', { text: 'Ruta 01', lang: 'gl' })
    settlements[0]!(success({ items }))
    await flushPromises()

    expect(tableRows(catalogue)).toHaveLength(10)
    await catalogue.get('button[aria-label="Páxina seguinte"]').trigger('click')
    expect(tableRows(catalogue)).toHaveLength(2)

    const search = catalogue.get('input[type="search"]')
    await search.setValue('faro')
    expect(routeLinks(catalogue).map(link => link.text())).toEqual(['Camiño do Faro'])
    await catalogue.get('button:not([aria-label])').trigger('click')

    const distanceHeader = catalogue.findAll('thead th button').find(btn => btn.text().includes('Distancia'))!
    await distanceHeader.trigger('click')
    expect(routeLinks(catalogue)[0]!.text()).toBe('Ruta 02')
    await distanceHeader.trigger('click')
    expect(routeLinks(catalogue)[0]!.text()).toBe('Ruta 01')

    const originHeader = catalogue.findAll('thead th button').find(btn => btn.text().includes('Orixe'))!
    await originHeader.trigger('click')
    expect(routeLinks(catalogue)[0]!.text()).toBe('Ruta 01')
  })

  it('keeps Galician numeric conventions when the runtime lacks Galician locale data', async () => {
    const RealNumberFormat = Intl.NumberFormat
    const withoutGalician = function (locales?: string | string[], options?: Intl.NumberFormatOptions) {
      const available = ([] as string[]).concat(locales ?? []).filter(locale => locale !== 'gl')
      return new RealNumberFormat(available.length > 0 ? available : 'en', options)
    }
    vi.stubGlobal('Intl', { ...Intl, NumberFormat: withoutGalician })
    try {
      const { settlements } = deferredRequests()
      const catalogue = mountCatalogue('gl')

      settlements[0]!(success({ items: [summary()] }))
      await flushPromises()

      expect(tableRows(catalogue)[0]!.findAll('td').slice(0, 3).map(td => td.text().trim()))
        .toEqual(['3 h 40 min', '12,3 km', '846 m'])
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it.each([
    [60, '1 h'],
    [45, '45 min'],
    [241, '4 h 1 min'],
    [721, '12 h 1 min'],
  ])('displays %i editorial minutes as %s without rounding', async (minutes, displayed) => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue('gl')

    settlements[0]!(success({ items: [summary({ intendedDurationMinutes: minutes })] }))
    await flushPromises()

    expect(tableRows(catalogue)[0]!.findAll('td')[0]!.text().trim()).toBe(displayed)
  })

  it('preserves response order and encodes route identifiers in detail links', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue('gl')

    settlements[0]!(success({
      items: [
        summary({ id: 'z/last', name: { gl: 'Zeta' } }),
        summary({ id: 'a', name: { gl: 'Alfa' } }),
      ],
    }))
    await flushPromises()

    const links = routeLinks(catalogue)
    expect(links.map(link => link.text())).toEqual(['Zeta', 'Alfa'])
    expect(links[0]!.attributes('href')).toBe('/rutas/z%2Flast/')
  })

  it.each(locales)('shows safe %s feedback for every failed first page', async (locale) => {
    const text = messages[locale].catalogue
    const outcomes: Array<(settle: { settlements: Array<(result: ListResult) => void>, rejections: Array<(reason: unknown) => void> }) => void> = [
      ({ settlements }) => settlements[0]!(failure({ code: 'invalid_request', message: 'bbox secret.example' })),
      ({ settlements }) => settlements[0]!(failure({ status: 'error' })),
      ({ settlements }) => settlements[0]!(failure(new TypeError('fetch http://internal.example failed'))),
      ({ settlements }) => settlements[0]!({ data: undefined, error: undefined } as ListResult),
      ({ settlements }) => settlements[0]!(success({} as RouteList)),
      ({ rejections }) => rejections[0]!(new Error('database host secret.example')),
    ]

    for (const settle of outcomes) {
      mockedListRoutes.mockReset()
      const requests = deferredRequests()
      const catalogue = mountCatalogue(locale)

      settle(requests)
      await flushPromises()

      expect(catalogue.get('[role="status"]').text()).toBe(text.error)
      expect(catalogue.get('button').text()).toBe(text.retry)
      expect(catalogue.get('button').attributes('type')).toBe('button')
      expect(catalogue.text()).not.toMatch(/secret|internal|invalid_request|bbox/)
      expect(catalogue.find('table').exists()).toBe(false)
      wrapper!.unmount()
      wrapper = undefined
    }
  })

  it('retries once with a fresh request, ignores duplicate activation and keeps focus predictable', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue('es')
    settlements[0]!(failure({ status: 'error' }))
    await flushPromises()

    const retry = catalogue.get('button')
    ;(retry.element as HTMLButtonElement).focus()
    await retry.trigger('click')
    await retry.trigger('click')

    expect(mockedListRoutes).toHaveBeenCalledTimes(2)
    expect(mockedListRoutes.mock.calls[1]![0]!.signal).not.toBe(mockedListRoutes.mock.calls[0]![0]!.signal)
    expect(mockedListRoutes.mock.calls[1]![0]!.query).toEqual({ limit: 100 })
    expect(catalogue.get('[role="status"]').text()).toBe(messages.es.catalogue.loading)
    expect(catalogue.find('button').exists()).toBe(false)
    expect(document.activeElement).toBe(catalogue.get('h1').element)

    settlements[1]!(failure({ status: 'error' }))
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(messages.es.catalogue.error)
    expect(document.activeElement).toBe(catalogue.get('button').element)

    await catalogue.get('button').trigger('click')
    settlements[2]!(success({ items: [summary()] }))
    await flushPromises()

    expect(mockedListRoutes).toHaveBeenCalledTimes(3)
    expect(tableRows(catalogue)).toHaveLength(1)
    expect(document.activeElement).toBe(catalogue.get('h1').element)
  })

  it('aborts its request on unmount and ignores a late settlement silently', async () => {
    const { settlements } = deferredRequests()
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined)
    const error = vi.spyOn(console, 'error').mockImplementation(() => undefined)
    const catalogue = mountCatalogue('gl')
    const signal = mockedListRoutes.mock.calls[0]![0]!.signal!

    catalogue.unmount()
    wrapper = undefined
    expect(signal.aborted).toBe(true)

    settlements[0]!(failure(new DOMException('aborted', 'AbortError')))
    await flushPromises()

    expect(mockedListRoutes).toHaveBeenCalledTimes(1)
    expect(warn).not.toHaveBeenCalled()
    expect(error).not.toHaveBeenCalled()
    warn.mockRestore()
    error.mockRestore()
  })

  it('names its landmark heading and exposes semantic links and table', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue('gl')

    expect(catalogue.get('h1').text()).toBe('Rutas de sendeirismo')
    expect(catalogue.get('h1').attributes('tabindex')).toBe('-1')

    settlements[0]!(success({ items: [summary(), summary({ id: 'route-b' })] }))
    await flushPromises()

    expect(tableRows(catalogue)).toHaveLength(2)
    expect(routeLinks(catalogue).every(link => link.attributes('href')?.startsWith('/rutas/'))).toBe(true)
  })
})

describe('RouteCatalogue duration filter', () => {
  const query = (call: number) => mockedListRoutes.mock.calls[call]![0]!.query
  const signal = (call: number) => mockedListRoutes.mock.calls[call]![0]!.signal!
  const durations = (catalogue: VueWrapper) => tableRows(catalogue).map(row => row.findAll('td')[0]!.text().trim())

  async function focusedSelectChange(catalogue: VueWrapper, value: string) {
    const select = catalogue.get('select')
    ;(select.element as HTMLSelectElement).focus()
    await select.setValue(value)
    return select.element
  }

  it.each(locales)('offers a labelled native %s select with five choices defaulting to any', (locale) => {
    deferredRequests()
    const text = messages[locale].catalogue

    const catalogue = mountCatalogue(locale)

    const select = catalogue.get('select')
    const label = catalogue.get('label')
    expect(label.text()).toBe(text.duration.label)
    expect(label.attributes('for')).toBe(select.attributes('id'))
    expect(select.findAll('option').map(option => option.text())).toEqual([
      text.duration.any,
      text.duration.limits[120],
      text.duration.limits[240],
      text.duration.limits[360],
      text.duration.limits[480],
    ])
    expect((select.element as HTMLSelectElement).selectedIndex).toBe(0)
    expect(query(0)).toEqual({ limit: 100 })
  })

  it('maps every choice to a fresh request and omits the limit again for any', async () => {
    deferredRequests()
    const catalogue = mountCatalogue('gl')
    for (const value of ['120', '240', '360', '480', '']) {
      await catalogue.get('select').setValue(value)
    }

    expect(mockedListRoutes).toHaveBeenCalledTimes(6)
    expect([1, 2, 3, 4, 5].map(query)).toEqual([
      { limit: 100, maxDurationMinutes: 120 },
      { limit: 100, maxDurationMinutes: 240 },
      { limit: 100, maxDurationMinutes: 360 },
      { limit: 100, maxDurationMinutes: 480 },
      { limit: 100 },
    ])
  })

  it('replaces rows with the server-filtered result for a four-hour maximum', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue('gl')
    settlements[0]!(success({
      items: [
        summary({ id: 'a', intendedDurationMinutes: 220 }),
        summary({ id: 'b', intendedDurationMinutes: 240 }),
        summary({ id: 'c', intendedDurationMinutes: 250 }),
        summary({ id: 'd', intendedDurationMinutes: 721 }),
      ],
    }))
    await flushPromises()
    expect(durations(catalogue)).toEqual(['3 h 40 min', '4 h', '4 h 10 min', '12 h 1 min'])

    const select = await focusedSelectChange(catalogue, '240')
    expect(query(1)).toEqual({ limit: 100, maxDurationMinutes: 240 })
    expect(catalogue.find('table').exists()).toBe(false)
    expect(catalogue.get('[role="status"]').text()).toBe(messages.gl.catalogue.loading)
    expect(document.activeElement).toBe(select)

    settlements[1]!(success({
      items: [summary({ id: 'b', intendedDurationMinutes: 240 }), summary({ id: 'a', intendedDurationMinutes: 220 })],
    }))
    await flushPromises()

    expect(durations(catalogue)).toEqual(['4 h', '3 h 40 min'])
    expect(document.activeElement).toBe(select)
  })

  it.each(locales)('explains a %s empty result for an active limit and the empty catalogue for any', async (locale) => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue(locale)
    settlements[0]!(success({ items: [summary()] }))
    await flushPromises()

    const select = await focusedSelectChange(catalogue, '120')
    settlements[1]!(success({ items: [] }))
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(messages[locale].catalogue.filteredEmpty)
    expect(catalogue.find('table').exists()).toBe(false)
    expect(document.activeElement).toBe(select)

    await catalogue.get('select').setValue('')
    settlements[2]!(success({ items: [] }))
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(messages[locale].catalogue.empty)
  })

  it.each([
    ['an API error', (settle: (result: ListResult) => void) => settle(failure({ status: 'error' }))],
    ['a thrown failure', (_: unknown, reject: (reason: unknown) => void) => reject(new Error('secret.example'))],
  ] as const)('keeps the selected limit after %s and retries that limit', async (_, fail) => {
    const { settlements, rejections } = deferredRequests()
    const catalogue = mountCatalogue('es')
    settlements[0]!(success({ items: [summary()] }))
    await flushPromises()

    await focusedSelectChange(catalogue, '360')
    fail(settlements[1]!, rejections[1]!)
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(messages.es.catalogue.error)
    expect((catalogue.get('select').element as HTMLSelectElement).value).toBe('360')
    expect(catalogue.text()).not.toContain('secret')

    await catalogue.get('button').trigger('click')
    settlements[2]!(success({ items: [summary({ intendedDurationMinutes: 300 })] }))
    await flushPromises()

    expect(query(2)).toEqual({ limit: 100, maxDurationMinutes: 360 })
    expect(durations(catalogue)).toEqual(['5 h'])
  })

  describe.each(['before', 'after'] as const)('obsolete response arrives %s the current response', (order) => {
    it.each([
      ['success', (settle: (result: ListResult) => void) => settle(success({ items: [summary({ id: 'old' })] }))],
      ['API error', (settle: (result: ListResult) => void) => settle(failure({ status: 'error' }))],
      ['rejection', (_: unknown, reject: (reason: unknown) => void) => reject(new DOMException('aborted', 'AbortError'))],
    ] as const)('ignores an obsolete %s settlement', async (_, settleOld) => {
      const { settlements, rejections } = deferredRequests()
      const catalogue = mountCatalogue('gl')
      settlements[0]!(success({ items: [summary()] }))
      await flushPromises()

      await catalogue.get('select').setValue('240')
      const select = await focusedSelectChange(catalogue, '480')
      expect(signal(1).aborted).toBe(true)
      expect(signal(2).aborted).toBe(false)

      const settleLatest = () => settlements[2]!(success({ items: [summary({ id: 'latest', intendedDurationMinutes: 480 })] }))
      const settleObsolete = () => settleOld(settlements[1]!, rejections[1]!)
      const ordered = order === 'before' ? [settleObsolete, settleLatest] : [settleLatest, settleObsolete]

      for (const [index, settle] of ordered.entries()) {
        settle()
        await flushPromises()
        if (order === 'before' && index === 0) {
          expect(catalogue.get('[role="status"]').text()).toBe(messages.gl.catalogue.loading)
          expect(catalogue.find('table').exists()).toBe(false)
        } else {
          expect(durations(catalogue)).toEqual(['8 h'])
        }
        expect(document.activeElement).toBe(select)
      }

      expect(routeLinks(catalogue)[0]!.attributes('href')).toBe('/rutas/latest/')
    })
  })
})
