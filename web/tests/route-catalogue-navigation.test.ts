import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import RouteCatalogue from '../app/routeexperience/RouteCatalogue.vue'
import type { QueryInput, QueryOutput } from '../app/routeexperience/navigation-query'
import { listRoutes } from '../generated'
import type { RouteList, RouteSummary } from '../generated/types.gen'

vi.mock('../generated', () => ({
  listRoutes: vi.fn(),
}))

const mockedListRoutes = vi.mocked(listRoutes)

type ListResult = Awaited<ReturnType<typeof listRoutes>>

function deferredRequests() {
  const settlements: Array<(result: ListResult) => void> = []
  mockedListRoutes.mockImplementation(() => new Promise<ListResult>((resolve) => {
    settlements.push(resolve)
  }) as ReturnType<typeof listRoutes>)
  return settlements
}

function summary(id: string): RouteSummary {
  return {
    id,
    name: { gl: `Ruta ${id}` },
    shortDescription: { gl: 'Descrición' },
    distanceMeters: 1000,
    ascentMeters: 10,
    intendedDurationMinutes: 90,
    bbox: [-8.2, 42.6, -8.1, 42.7],
  }
}

function page(ids: string[], nextCursor?: string): ListResult {
  const data: RouteList = { items: ids.map(summary), nextCursor }
  return { data, error: undefined } as ListResult
}

// A browser location whose query the catalogue reads and replaces.
function fakeLocation(initial: QueryInput) {
  const replacements: QueryOutput[] = []
  let current: QueryInput = initial
  return {
    replacements,
    location: {
      query: () => current,
      replace: (query: QueryOutput) => {
        replacements.push(query)
        current = query
      },
      entry: () => undefined,
      open: () => {},
    },
  }
}

const text = {
  gl: {
    bboxNotice: 'A zona indicada na ligazón non é válida e non se aplicou.',
    durationNotice: 'A duración máxima indicada na ligazón non é válida e non se aplicou.',
    areaEmpty: 'Non hai rutas na zona indicada.',
    areaDurationEmpty: 'Non hai rutas na zona indicada que se axusten á duración máxima escollida.',
    durationEmpty: 'Non hai rutas que se axusten á duración máxima escollida.',
  },
  es: {
    bboxNotice: 'La zona indicada en el enlace no es válida y no se ha aplicado.',
    durationNotice: 'La duración máxima indicada en el enlace no es válida y no se ha aplicado.',
    areaEmpty: 'No hay rutas en la zona indicada.',
    areaDurationEmpty: 'No hay rutas en la zona indicada que se ajusten a la duración máxima elegida.',
    durationEmpty: 'No hay rutas que se ajusten a la duración máxima elegida.',
  },
} as const

const locales = ['gl', 'es'] as const
const AREA = '-8.75,42.1,-8.2,42.9'

let wrapper: VueWrapper | undefined

function mountCatalogue(locale: 'gl' | 'es', initial: QueryInput) {
  const fake = fakeLocation(initial)
  wrapper = mount(RouteCatalogue, { props: { locale, location: fake.location }, attachTo: document.body })
  return { catalogue: wrapper, ...fake }
}

function query(call: number) {
  return mockedListRoutes.mock.calls[call]![0]!.query
}

function status(catalogue: VueWrapper) {
  return catalogue.get('[role="status"]').text()
}

function notices(catalogue: VueWrapper) {
  return catalogue.findAll('[data-link-notices] p').map((notice) => notice.text())
}

async function choose(catalogue: VueWrapper, value: string) {
  await catalogue.get('select').setValue(value)
}

beforeEach(() => {
  mockedListRoutes.mockReset()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

describe('RouteCatalogue linked filters', () => {
  it('applies a linked area and duration to the first request without rewriting a normalized URL', async () => {
    deferredRequests()
    const { catalogue, replacements } = mountCatalogue('gl', { bbox: AREA, maxDurationMinutes: '240' })
    await flushPromises()

    expect(mockedListRoutes).toHaveBeenCalledTimes(1)
    expect(query(0)).toEqual({ limit: 20, bbox: [-8.75, 42.1, -8.2, 42.9], maxDurationMinutes: 240, cursor: undefined })
    expect((catalogue.get('select').element as HTMLSelectElement).value).toBe('240')
    expect(replacements).toEqual([])
    expect(notices(catalogue)).toEqual([])
  })

  it('repeats the linked area and duration with the cursor on every continuation', async () => {
    const settlements = deferredRequests()
    const { catalogue } = mountCatalogue('gl', { bbox: AREA, maxDurationMinutes: '480' })
    settlements[0]!(page(['a'], 'cursor-2'))
    await flushPromises()

    await catalogue.get('ul ~ button').trigger('click')

    expect(query(1)).toEqual({ limit: 20, bbox: [-8.75, 42.1, -8.2, 42.9], maxDurationMinutes: 480, cursor: 'cursor-2' })
  })

  it.each(locales)('announces a malformed %s area, keeps the valid duration and repairs the URL once', async (locale) => {
    deferredRequests()
    const { catalogue, replacements } = mountCatalogue(locale, { bbox: '1,2,3', maxDurationMinutes: '120', ref: 'mail' })
    await flushPromises()

    expect(query(0)).toEqual({ limit: 20, bbox: undefined, maxDurationMinutes: 120, cursor: undefined })
    expect(notices(catalogue)).toEqual([text[locale].bboxNotice])
    expect(replacements).toEqual([{ maxDurationMinutes: '120', ref: 'mail' }])
  })

  it.each(locales)('announces a malformed %s duration and keeps the valid area', async (locale) => {
    deferredRequests()
    const { catalogue, replacements } = mountCatalogue(locale, { bbox: AREA, maxDurationMinutes: ['120', '240'] })
    await flushPromises()

    expect(query(0)).toEqual({ limit: 20, bbox: [-8.75, 42.1, -8.2, 42.9], maxDurationMinutes: undefined, cursor: undefined })
    expect((catalogue.get('select').element as HTMLSelectElement).value).toBe('')
    expect(notices(catalogue)).toEqual([text[locale].durationNotice])
    expect(replacements).toEqual([{ bbox: AREA }])
  })

  it('normalizes an accepted non-canonical duration without a notice', async () => {
    deferredRequests()
    const { catalogue, replacements } = mountCatalogue('gl', { maxDurationMinutes: '0360' })
    await flushPromises()

    expect(query(0)!.maxDurationMinutes).toBe(360)
    expect(notices(catalogue)).toEqual([])
    expect(replacements).toEqual([{ maxDurationMinutes: '360' }])
  })

  it('never forwards unknown query keys to the API', async () => {
    deferredRequests()
    const { replacements } = mountCatalogue('gl', { cursor: 'injected', limit: '5', date: '2026-10-05' })
    await flushPromises()

    expect(query(0)).toEqual({ limit: 20, bbox: undefined, maxDurationMinutes: undefined, cursor: undefined })
    expect(replacements).toEqual([])
  })

  it('does not move focus while applying linked filters', async () => {
    deferredRequests()
    mountCatalogue('gl', { bbox: 'bad' })
    await flushPromises()

    expect(document.activeElement).toBe(document.body)
  })
})

describe('RouteCatalogue duration choice with a location', () => {
  it('replaces the URL with the new duration, keeps the area and restarts paging', async () => {
    const settlements = deferredRequests()
    const { catalogue, replacements } = mountCatalogue('gl', { bbox: AREA, ref: 'mail' })
    settlements[0]!(page(['a'], 'cursor-2'))
    await flushPromises()

    await choose(catalogue, '360')

    expect(replacements).toEqual([{ ref: 'mail', bbox: AREA, maxDurationMinutes: '360' }])
    expect(query(1)).toEqual({ limit: 20, bbox: [-8.75, 42.1, -8.2, 42.9], maxDurationMinutes: 360, cursor: undefined })
  })

  it('removes the duration from the URL when any duration is chosen and clears link notices', async () => {
    deferredRequests()
    const { catalogue, replacements } = mountCatalogue('gl', { bbox: 'bad', maxDurationMinutes: '120' })
    await flushPromises()

    await choose(catalogue, '')

    expect(replacements.at(-1)).toEqual({})
    expect(notices(catalogue)).toEqual([])
  })

  it('does not touch the URL when a stale request settles after leaving', async () => {
    const settlements = deferredRequests()
    const { catalogue, replacements } = mountCatalogue('gl', { maxDurationMinutes: '120' })
    catalogue.unmount()
    wrapper = undefined

    settlements[0]!(page(['a'], 'cursor-2'))
    await flushPromises()

    expect(replacements).toEqual([])
  })
})

describe('RouteCatalogue filtered empty results', () => {
  it.each(locales)('names the %s area when no route lies in it', async (locale) => {
    const settlements = deferredRequests()
    const { catalogue } = mountCatalogue(locale, { bbox: AREA })
    settlements[0]!(page([]))
    await flushPromises()

    expect(status(catalogue)).toBe(text[locale].areaEmpty)
  })

  it.each(locales)('names the %s area and duration when both filter every route out', async (locale) => {
    const settlements = deferredRequests()
    const { catalogue } = mountCatalogue(locale, { bbox: AREA, maxDurationMinutes: '120' })
    settlements[0]!(page([]))
    await flushPromises()

    expect(status(catalogue)).toBe(text[locale].areaDurationEmpty)
  })

  it.each(locales)('keeps the %s duration-only empty message', async (locale) => {
    const settlements = deferredRequests()
    const { catalogue } = mountCatalogue(locale, { maxDurationMinutes: '120' })
    settlements[0]!(page([]))
    await flushPromises()

    expect(status(catalogue)).toBe(text[locale].durationEmpty)
  })
})
