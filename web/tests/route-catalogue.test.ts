import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import RouteCatalogue from '../app/routeexperience/RouteCatalogue.vue'
import { listRoutes } from '../generated'
import type { ManualRouteSummary, RouteList, SourceName, SyncedRouteSummary } from '../generated/types.gen'

vi.mock('../generated', () => ({
  listRoutes: vi.fn(),
}))

const mockedListRoutes = vi.mocked(listRoutes)

type ListResult = Awaited<ReturnType<typeof listRoutes>>

// Each call returns a promise the test settles explicitly, so every state is
// observed deterministically.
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

function syncedSummary(id: string, name: SourceName): SyncedRouteSummary {
  const { distanceMeters, ascentMeters, intendedDurationMinutes, bbox } = summary()
  return { id, origin: 'synced', name, distanceMeters, ascentMeters, intendedDurationMinutes, bbox }
}

const text = {
  gl: {
    loading: 'Cargando as rutas.',
    empty: 'Aínda non hai rutas dispoñibles no catálogo.',
    error: 'Non foi posible cargar as rutas. Téntao de novo.',
    retry: 'Reintentar',
    more: 'Hai máis rutas no catálogo que non se amosan aquí.',
    detailPrefix: '/rutas/',
    durationLabel: 'Duración máxima',
    durationChoices: ['Calquera duración', 'Ata 2 h', 'Ata 4 h', 'Ata 6 h', 'Ata 8 h'],
    filteredEmpty: 'Non hai rutas que se axusten á duración máxima escollida.',
  },
  es: {
    loading: 'Cargando las rutas.',
    empty: 'Todavía no hay rutas disponibles en el catálogo.',
    error: 'No ha sido posible cargar las rutas. Inténtalo de nuevo.',
    retry: 'Reintentar',
    more: 'Hay más rutas en el catálogo que no se muestran aquí.',
    detailPrefix: '/es/rutas/',
    durationLabel: 'Duración máxima',
    durationChoices: ['Cualquier duración', 'Hasta 2 h', 'Hasta 4 h', 'Hasta 6 h', 'Hasta 8 h'],
    filteredEmpty: 'No hay rutas que se ajusten a la duración máxima elegida.',
  },
} as const

const locales = ['gl', 'es'] as const

let wrapper: VueWrapper | undefined

function mountCatalogue(locale: 'gl' | 'es') {
  wrapper = mount(RouteCatalogue, { props: { locale }, attachTo: document.body })
  return wrapper
}

beforeEach(() => {
  mockedListRoutes.mockReset()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

describe('RouteCatalogue', () => {
  it.each(locales)('requests one %s first page of twenty with an owned signal and shows loading', (locale) => {
    deferredRequests()

    const catalogue = mountCatalogue(locale)

    expect(mockedListRoutes).toHaveBeenCalledTimes(1)
    const options = mockedListRoutes.mock.calls[0]![0]!
    expect(options.query).toEqual({ limit: 20 })
    expect(options.signal).toBeInstanceOf(AbortSignal)
    expect(catalogue.get('[role="status"]').text()).toBe(text[locale].loading)
    expect(catalogue.text()).not.toContain(text[locale].empty)
    expect(catalogue.find('button').exists()).toBe(false)
    expect(catalogue.find('ul').exists()).toBe(false)
  })

  it.each(locales)('explains an empty %s catalogue without a retry control', async (locale) => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue(locale)

    settlements[0]!(success({ items: [] }))
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(text[locale].empty)
    expect(catalogue.find('ul').exists()).toBe(false)
    expect(catalogue.find('button').exists()).toBe(false)
  })

  it('shows Galician facts with exact duration, locale numbers and a detail link', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue('gl')

    settlements[0]!(success({ items: [summary()] }))
    await flushPromises()

    const item = catalogue.get('ul > li')
    const link = item.get('h2 a')
    expect(link.text()).toBe('Fervenza do Toxa')
    expect(link.attributes('href')).toBe('/rutas/route-a/')
    expect(link.attributes('lang')).toBeUndefined()
    expect(item.findAll('dt').map((term) => term.text()))
      .toEqual(['Duración prevista', 'Distancia', 'Desnivel positivo'])
    expect(item.findAll('dd').map((value) => value.text())).toEqual(['3 h 40 min', '12,3 km', '846 m'])
    expect(catalogue.text()).not.toContain('Descrición privada')
    expect(catalogue.find('button').exists()).toBe(false)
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

    const links = catalogue.findAll('ul > li h2 a')
    expect(links.map((link) => link.text())).toEqual(['Cascada del Toxa', 'Camiño dos Muíños'])
    expect(links.map((link) => link.attributes('href'))).toEqual(['/es/rutas/route-a/', '/es/rutas/route-b/'])
    expect(links[0]!.attributes('lang')).toBeUndefined()
    expect(links[1]!.attributes('lang')).toBe('gl')
    expect(catalogue.findAll('ul > li')[1]!.findAll('dd').map((value) => value.text()))
      .toEqual(['3 h 40 min', '8 km', '120 m'])
  })

  // An empty language marks text of undetermined language, so a name is never
  // announced as if it were in the interface's own.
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

    const links = catalogue.findAll('ul > li h2 a')
    expect(links.map((link) => link.text())).toEqual(['Ruta da Pedra e da Auga', 'Ruta del Río', 'Sigüeiro-Santiago'])
    expect(links.map((link) => link.attributes('lang'))).toEqual(languages)
  })

  it.each([
    ['gl', 'Ruta importada dunha fonte aberta'],
    ['es', 'Ruta importada de una fuente abierta'],
  ] as const)('distinguishes synced routes from manual ones in %s', async (locale, label) => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue(locale)

    settlements[0]!(success({
      items: [summary(), syncedSummary('route-b', { text: 'Ruta do Río', lang: 'gl' })],
    }))
    await flushPromises()

    expect(catalogue.findAll('ul > li').map((card) => card.text().includes(label))).toEqual([false, true])
  })

  it('keeps Galician numeric conventions when the runtime lacks Galician locale data', async () => {
    const RealNumberFormat = Intl.NumberFormat
    // Some browser builds ship no Galician ICU data and silently fall back to English.
    const withoutGalician = function (locales?: string | string[], options?: Intl.NumberFormatOptions) {
      const available = ([] as string[]).concat(locales ?? []).filter((locale) => locale !== 'gl')
      return new RealNumberFormat(available.length > 0 ? available : 'en', options)
    }
    vi.stubGlobal('Intl', { ...Intl, NumberFormat: withoutGalician })
    try {
      const { settlements } = deferredRequests()
      const catalogue = mountCatalogue('gl')

      settlements[0]!(success({ items: [summary()] }))
      await flushPromises()

      expect(catalogue.findAll('dd').map((value) => value.text())).toEqual(['3 h 40 min', '12,3 km', '846 m'])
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

    expect(catalogue.get('dd').text()).toBe(displayed)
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

    const links = catalogue.findAll('ul > li h2 a')
    expect(links.map((link) => link.text())).toEqual(['Zeta', 'Alfa'])
    expect(links[0]!.attributes('href')).toBe('/rutas/z%2Flast/')
  })

  it.each(locales)('discloses remaining %s results only when a continuation exists', async (locale) => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue(locale)

    settlements[0]!(success({ items: [summary()], nextCursor: 'opaque' }))
    await flushPromises()

    expect(catalogue.text()).toContain(text[locale].more)
    expect(catalogue.text()).not.toContain('opaque')

    wrapper!.unmount()
    const last = deferredRequests()
    const lastPage = mountCatalogue(locale)
    last.settlements[0]!(success({ items: [summary()] }))
    await flushPromises()

    expect(lastPage.text()).not.toContain(text[locale].more)
  })

  it.each(locales)('shows safe %s feedback for every failed first page', async (locale) => {
    const outcomes: Array<(settle: { settlements: Array<(result: ListResult) => void>; rejections: Array<(reason: unknown) => void> }) => void> = [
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

      expect(catalogue.get('[role="status"]').text()).toBe(text[locale].error)
      expect(catalogue.get('button').text()).toBe(text[locale].retry)
      expect(catalogue.get('button').attributes('type')).toBe('button')
      expect(catalogue.text()).not.toMatch(/secret|internal|invalid_request|bbox/)
      expect(catalogue.find('ul').exists()).toBe(false)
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
    const firstSignal = mockedListRoutes.mock.calls[0]![0]!.signal
    const retrySignal = mockedListRoutes.mock.calls[1]![0]!.signal
    expect(retrySignal).not.toBe(firstSignal)
    expect(mockedListRoutes.mock.calls[1]![0]!.query).toEqual({ limit: 20 })
    expect(catalogue.get('[role="status"]').text()).toBe(text.es.loading)
    expect(catalogue.find('button').exists()).toBe(false)
    expect(document.activeElement).toBe(catalogue.get('h1').element)

    settlements[1]!(failure({ status: 'error' }))
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(text.es.error)
    expect(document.activeElement).toBe(catalogue.get('button').element)

    await catalogue.get('button').trigger('click')
    settlements[2]!(success({ items: [summary()] }))
    await flushPromises()

    expect(mockedListRoutes).toHaveBeenCalledTimes(3)
    expect(catalogue.findAll('ul > li')).toHaveLength(1)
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

  it('names its landmark heading and exposes semantic links and list', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue('gl')

    expect(catalogue.get('h1').text()).toBe('Rutas de sendeirismo')
    expect(catalogue.get('h1').attributes('tabindex')).toBe('-1')

    settlements[0]!(success({ items: [summary(), summary({ id: 'route-b' })] }))
    await flushPromises()

    expect(catalogue.findAll('ul > li')).toHaveLength(2)
    expect(catalogue.findAll('a').every((link) => link.attributes('href')?.startsWith('/rutas/'))).toBe(true)
    expect(catalogue.find('[tabindex]:not(h1)').exists()).toBe(false)
  })
})

// RE-08: the maximum-duration select applies immediately and owns its requests.
describe('RouteCatalogue duration filter', () => {
  function query(call: number) {
    return mockedListRoutes.mock.calls[call]![0]!.query
  }

  function signal(call: number) {
    return mockedListRoutes.mock.calls[call]![0]!.signal!
  }

  function durations(catalogue: VueWrapper) {
    return catalogue.findAll('ul > li').map((item) => item.get('dd').text())
  }

  async function focusedSelectChange(catalogue: VueWrapper, value: string) {
    const select = catalogue.get('select')
    ;(select.element as HTMLSelectElement).focus()
    await select.setValue(value)
    return select.element
  }

  it.each(locales)('offers a labelled native %s select with five choices defaulting to any', (locale) => {
    deferredRequests()

    const catalogue = mountCatalogue(locale)

    const select = catalogue.get('select')
    const label = catalogue.get('label')
    expect(label.text()).toBe(text[locale].durationLabel)
    expect(select.attributes('id')).toBeTruthy()
    expect(label.attributes('for')).toBe(select.attributes('id'))
    expect(select.findAll('option').map((option) => option.text())).toEqual(text[locale].durationChoices)
    expect((select.element as HTMLSelectElement).selectedIndex).toBe(0)
    expect(select.attributes('disabled')).toBeUndefined()
    expect(query(0)).toEqual({ limit: 20 })
  })

  it('maps every choice to a fresh first page and omits the limit again for any', async () => {
    deferredRequests()
    const catalogue = mountCatalogue('gl')
    for (const value of ['120', '240', '360', '480', '']) {
      await catalogue.get('select').setValue(value)
    }

    expect(mockedListRoutes).toHaveBeenCalledTimes(6)
    expect([1, 2, 3, 4, 5].map(query)).toEqual([
      { limit: 20, maxDurationMinutes: 120 },
      { limit: 20, maxDurationMinutes: 240 },
      { limit: 20, maxDurationMinutes: 360 },
      { limit: 20, maxDurationMinutes: 480 },
      { limit: 20 },
    ])
  })

  it('replaces cards with the server-filtered page for a four-hour maximum', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue('gl')
    settlements[0]!(success({
      items: [
        summary({ id: 'a', intendedDurationMinutes: 220 }),
        summary({ id: 'b', intendedDurationMinutes: 240 }),
        summary({ id: 'c', intendedDurationMinutes: 250 }),
        summary({ id: 'd', intendedDurationMinutes: 721 }),
      ],
      nextCursor: 'opaque',
    }))
    await flushPromises()
    expect(durations(catalogue)).toEqual(['3 h 40 min', '4 h', '4 h 10 min', '12 h 1 min'])

    const select = await focusedSelectChange(catalogue, '240')

    expect(query(1)).toEqual({ limit: 20, maxDurationMinutes: 240 })
    expect(catalogue.find('ul').exists()).toBe(false)
    expect(catalogue.text()).not.toContain(text.gl.more)
    expect(catalogue.get('[role="status"]').text()).toBe(text.gl.loading)
    expect(document.activeElement).toBe(select)

    settlements[1]!(success({
      items: [summary({ id: 'b', intendedDurationMinutes: 240 }), summary({ id: 'a', intendedDurationMinutes: 220 })],
    }))
    await flushPromises()

    expect(durations(catalogue)).toEqual(['4 h', '3 h 40 min'])
    expect(catalogue.text()).not.toContain(text.gl.more)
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

    expect(catalogue.get('[role="status"]').text()).toBe(text[locale].filteredEmpty)
    expect(catalogue.find('ul').exists()).toBe(false)
    expect(document.activeElement).toBe(select)
    expect(catalogue.get('select').attributes('disabled')).toBeUndefined()

    await catalogue.get('select').setValue('')
    settlements[2]!(success({ items: [] }))
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(text[locale].empty)
  })

  it.each([
    ['an API error', (settle: (result: ListResult) => void) => settle(failure({ status: 'error' }))],
    ['a thrown failure', (_: unknown, reject: (reason: unknown) => void) => reject(new Error('secret.example'))],
  ] as const)('keeps the selected limit after %s and retries that limit from the first page', async (_, fail) => {
    const { settlements, rejections } = deferredRequests()
    const catalogue = mountCatalogue('es')
    settlements[0]!(success({ items: [summary()], nextCursor: 'opaque' }))
    await flushPromises()

    await focusedSelectChange(catalogue, '360')
    fail(settlements[1]!, rejections[1]!)
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(text.es.error)
    expect((catalogue.get('select').element as HTMLSelectElement).value).toBe('360')
    expect(catalogue.get('select').attributes('disabled')).toBeUndefined()
    expect(catalogue.text()).not.toContain('secret')

    await catalogue.get('button').trigger('click')
    settlements[2]!(success({ items: [summary({ intendedDurationMinutes: 300 })] }))
    await flushPromises()

    expect(query(2)).toEqual({ limit: 20, maxDurationMinutes: 360 })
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

      const settleLatest = () => settlements[2]!(success({
        items: [summary({ id: 'latest', intendedDurationMinutes: 480 })],
      }))
      const settleObsolete = () => settleOld(settlements[1]!, rejections[1]!)
      const orderedSettlements = order === 'before'
        ? [settleObsolete, settleLatest]
        : [settleLatest, settleObsolete]

      for (const [index, settle] of orderedSettlements.entries()) {
        settle()
        await flushPromises()
        if (order === 'before' && index === 0) {
          expect(catalogue.get('[role="status"]').text()).toBe(text.gl.loading)
          expect(catalogue.find('ul').exists()).toBe(false)
        } else {
          expect(durations(catalogue)).toEqual(['8 h'])
        }
        expect(document.activeElement).toBe(select)
      }

      expect(durations(catalogue)).toEqual(['8 h'])
      expect(catalogue.get('a').attributes('href')).toBe('/rutas/latest/')
      expect(document.activeElement).toBe(select)
    })
  })

  it.each([
    ['before', [[1, text.gl.loading], [2, text.gl.error]]],
    ['after', [[2, text.gl.error], [1, text.gl.error]]],
  ] as const)('does not let an obsolete retry settled %s the new limit move focus or status', async (_, settlementsInOrder) => {
    const { settlements } = deferredRequests()
    const catalogue = mountCatalogue('gl')
    settlements[0]!(failure({ status: 'error' }))
    await flushPromises()

    await catalogue.get('button').trigger('click')
    expect(document.activeElement).toBe(catalogue.get('h1').element)
    const select = await focusedSelectChange(catalogue, '240')
    expect(signal(1).aborted).toBe(true)

    for (const [call, status] of settlementsInOrder) {
      settlements[call]!(failure({ status: 'error' }))
      await flushPromises()
      expect(catalogue.get('[role="status"]').text()).toBe(status)
      expect(document.activeElement).toBe(select)
    }

    expect(mockedListRoutes).toHaveBeenCalledTimes(3)
  })

  it('aborts a changed-limit request on unmount and ignores its late settlement', async () => {
    const { settlements } = deferredRequests()
    const error = vi.spyOn(console, 'error').mockImplementation(() => undefined)
    const catalogue = mountCatalogue('gl')
    await catalogue.get('select').setValue('120')

    catalogue.unmount()
    wrapper = undefined
    expect(signal(1).aborted).toBe(true)

    settlements[1]!(success({ items: [summary()] }))
    settlements[0]!(failure({ status: 'error' }))
    await flushPromises()

    expect(mockedListRoutes).toHaveBeenCalledTimes(2)
    expect(error).not.toHaveBeenCalled()
    error.mockRestore()
  })
})
