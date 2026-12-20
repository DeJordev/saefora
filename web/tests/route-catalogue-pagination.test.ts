import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { messages } from '../app/i18n/messages'
import RouteCatalogue from '../app/routeexperience/RouteCatalogue.vue'
import { listRoutes } from '../generated'
import type { RouteList, RouteSummary } from '../generated/types.gen'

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

function route(id: string): RouteSummary {
  return {
    id,
    origin: 'manual',
    name: { gl: `Ruta ${id}` },
    shortDescription: { gl: 'Descrición' },
    distanceMeters: 8000,
    ascentMeters: 120,
    intendedDurationMinutes: 180,
    bbox: [-8.2, 42.6, -8.1, 42.7],
  }
}

function page(ids: string[], nextCursor?: string): ListResult {
  return success({ items: ids.map(route), nextCursor })
}

const locales = ['gl', 'es'] as const

let wrapper: VueWrapper | undefined

beforeEach(() => {
  mockedListRoutes.mockReset()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

const query = (call: number) => mockedListRoutes.mock.calls[call]![0]!.query
const signal = (call: number) => mockedListRoutes.mock.calls[call]![0]!.signal!
const routeLinks = (catalogue: VueWrapper) => catalogue.findAll('a[data-route-link]')
const status = (catalogue: VueWrapper) => catalogue.get('[role="status"]')
const continuation = (catalogue: VueWrapper) => catalogue.find('button[data-catalogue-continue]')

describe('RouteCatalogue automatic cursor draining', () => {
  it.each(locales)('drains successive %s batches of 100 under one AbortSignal without showing a continue button', async (locale) => {
    const { settlements } = deferredRequests()
    const catalogue = mount(RouteCatalogue, { props: { locale }, attachTo: document.body })
    wrapper = catalogue

    const firstSignal = signal(0)
    settlements[0]!(page(['a', 'b'], 'cursor-2'))
    await flushPromises()

    expect(query(0)).toEqual({ limit: 100 })
    expect(query(1)).toEqual({ limit: 100, cursor: 'cursor-2' })
    expect(signal(1)).toBe(firstSignal)
    expect(status(catalogue).text()).toBe(messages[locale].catalogue.loadingMore)

    settlements[1]!(page(['c'], 'cursor-3'))
    await flushPromises()
    expect(query(2)).toEqual({ limit: 100, cursor: 'cursor-3' })
    expect(signal(2)).toBe(firstSignal)

    settlements[2]!(page(['d', 'e']))
    await flushPromises()

    expect(routeLinks(catalogue).map(link => link.attributes('href'))).toEqual(
      ['a', 'b', 'c', 'd', 'e'].map(id => expect.stringContaining(`/${id}/`)),
    )
    expect(continuation(catalogue).exists()).toBe(false)
    expect(status(catalogue).classes()).toContain('visually-hidden')
    expect(catalogue.text()).not.toContain('cursor-2')
  })

  it('stops cleanly on an empty subsequent page even if it carries a cursor', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mount(RouteCatalogue, { props: { locale: 'gl' }, attachTo: document.body })
    wrapper = catalogue

    settlements[0]!(page(['a'], 'cursor-2'))
    await flushPromises()
    settlements[1]!(page([], 'cursor-3'))
    await flushPromises()

    expect(mockedListRoutes).toHaveBeenCalledTimes(2)
    expect(routeLinks(catalogue)).toHaveLength(1)
    expect(continuation(catalogue).exists()).toBe(false)
    expect(status(catalogue).classes()).toContain('visually-hidden')
  })

  it('stops cleanly if the server repeats a cursor', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mount(RouteCatalogue, { props: { locale: 'gl' }, attachTo: document.body })
    wrapper = catalogue

    settlements[0]!(page(['a'], 'loop-cursor'))
    await flushPromises()
    settlements[1]!(page(['b'], 'loop-cursor'))
    await flushPromises()

    expect(mockedListRoutes).toHaveBeenCalledTimes(2)
    expect(routeLinks(catalogue)).toHaveLength(2)
    expect(continuation(catalogue).exists()).toBe(false)
  })

  it('stops at MAX_PAGES=20 and exposes continue button to fetch remaining pages', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mount(RouteCatalogue, { props: { locale: 'gl' }, attachTo: document.body })
    wrapper = catalogue

    settlements[0]!(page(['r0'], 'c1'))
    await flushPromises()
    for (let i = 1; i <= 20; i += 1) {
      settlements[i]!(page([`r${i}`], `c${i + 1}`))
      await flushPromises()
    }

    expect(mockedListRoutes).toHaveBeenCalledTimes(21)
    expect(continuation(catalogue).exists()).toBe(true)
    expect(continuation(catalogue).text()).toBe(messages.gl.catalogue.loadMore)

    await continuation(catalogue).trigger('click')
    expect(query(21)).toEqual({ limit: 100, cursor: 'c21' })
    settlements[21]!(page(['last']))
    await flushPromises()
    expect(continuation(catalogue).exists()).toBe(false)
  })
})

describe('RouteCatalogue partial drain failure and retry', () => {
  it.each(locales.flatMap(locale => [
    [locale, 'an API error', (settle: (result: ListResult) => void) => settle(failure({ message: 'secret.example' }))],
    [locale, 'a malformed page', (settle: (result: ListResult) => void) => settle(success({} as RouteList))],
    [locale, 'a thrown failure', (_: unknown, reject: (reason: unknown) => void) => reject(new Error('secret.example'))],
  ] as const))('keeps %s received routes after %s and retries the failed cursor', async (locale, _, fail) => {
    const { settlements, rejections } = deferredRequests()
    const catalogue = mount(RouteCatalogue, { props: { locale }, attachTo: document.body })
    wrapper = catalogue

    settlements[0]!(page(['a', 'b'], 'cursor-2'))
    await flushPromises()
    fail(settlements[1]!, rejections[1]!)
    await flushPromises()

    expect(routeLinks(catalogue)).toHaveLength(2)
    expect(status(catalogue).text()).toBe(messages[locale].catalogue.moreError)
    expect(catalogue.text()).not.toContain('secret')
    const button = continuation(catalogue)
    expect(button.exists()).toBe(true)
    expect(button.text()).toBe(messages[locale].catalogue.retry)

    ;(button.element as HTMLButtonElement).focus()
    await button.trigger('click')
    await button.trigger('click')

    expect(mockedListRoutes).toHaveBeenCalledTimes(3)
    expect(query(2)).toEqual({ limit: 100, cursor: 'cursor-2' })
    expect(status(catalogue).text()).toBe(messages[locale].catalogue.loadingMore)

    settlements[2]!(page(['c']))
    await flushPromises()

    expect(routeLinks(catalogue)).toHaveLength(3)
    expect(continuation(catalogue).exists()).toBe(false)
    expect(document.activeElement).toBe(routeLinks(catalogue)[2]!.element)
  })

  it('moves focus to the first appended route link when retrying drains multiple pages', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mount(RouteCatalogue, { props: { locale: 'gl' }, attachTo: document.body })
    wrapper = catalogue

    settlements[0]!(page(['a', 'b'], 'cursor-2'))
    await flushPromises()
    settlements[1]!(failure({ message: 'secret.example' }))
    await flushPromises()

    const button = continuation(catalogue)
    ;(button.element as HTMLButtonElement).focus()
    await button.trigger('click')

    settlements[2]!(page(['c'], 'cursor-3'))
    await flushPromises()
    expect(query(2)).toEqual({ limit: 100, cursor: 'cursor-2' })
    expect(query(3)).toEqual({ limit: 100, cursor: 'cursor-3' })

    settlements[3]!(page(['d']))
    await flushPromises()

    expect(routeLinks(catalogue).map(link => link.attributes('href'))).toEqual(
      ['a', 'b', 'c', 'd'].map(id => expect.stringContaining(`/${id}/`)),
    )
    expect(continuation(catalogue).exists()).toBe(false)
    expect(document.activeElement).toBe(routeLinks(catalogue)[2]!.element)
  })

  it('shows noMore and focuses status line when retrying receives an empty terminal page', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mount(RouteCatalogue, { props: { locale: 'gl' }, attachTo: document.body })
    wrapper = catalogue

    settlements[0]!(page(['a', 'b'], 'cursor-2'))
    await flushPromises()
    settlements[1]!(failure({ message: 'secret.example' }))
    await flushPromises()

    const button = continuation(catalogue)
    ;(button.element as HTMLButtonElement).focus()
    await button.trigger('click')

    settlements[2]!(page([], 'cursor-3'))
    await flushPromises()

    expect(routeLinks(catalogue)).toHaveLength(2)
    expect(continuation(catalogue).exists()).toBe(false)
    expect(status(catalogue).text()).toBe(messages.gl.catalogue.noMore)
    expect(status(catalogue).classes()).not.toContain('visually-hidden')
    expect(status(catalogue).attributes('tabindex')).toBe('-1')
    expect(document.activeElement).toBe(status(catalogue).element)
  })

  it('aborts an active drain when duration changes and ignores its late settlement', async () => {
    const { settlements } = deferredRequests()
    const catalogue = mount(RouteCatalogue, { props: { locale: 'gl' }, attachTo: document.body })
    wrapper = catalogue

    settlements[0]!(page(['a'], 'cursor-2'))
    await flushPromises()
    const drainSignal = signal(1)

    const select = catalogue.get('select')
    ;(select.element as HTMLSelectElement).focus()
    await select.setValue('240')

    expect(drainSignal.aborted).toBe(true)
    expect(query(2)).toEqual({ limit: 100, maxDurationMinutes: 240 })

    settlements[1]!(page(['stale'], 'stale-cursor'))
    await flushPromises()
    expect(catalogue.find('table').exists()).toBe(false)
    expect(status(catalogue).text()).toBe(messages.gl.catalogue.loading)

    settlements[2]!(page(['fresh']))
    await flushPromises()
    expect(routeLinks(catalogue).map(link => link.attributes('href'))).toEqual(['/rutas/fresh/'])
    expect(document.activeElement).toBe(select.element)
  })

  it('aborts an active drain on unmount without console errors', async () => {
    const { settlements } = deferredRequests()
    const error = vi.spyOn(console, 'error').mockImplementation(() => undefined)
    const catalogue = mount(RouteCatalogue, { props: { locale: 'gl' }, attachTo: document.body })
    wrapper = catalogue

    settlements[0]!(page(['a'], 'cursor-2'))
    await flushPromises()
    const drainSignal = signal(1)

    catalogue.unmount()
    wrapper = undefined
    expect(drainSignal.aborted).toBe(true)

    settlements[1]!(page(['late'], 'late-cursor'))
    await flushPromises()

    expect(mockedListRoutes).toHaveBeenCalledTimes(2)
    expect(error).not.toHaveBeenCalled()
    error.mockRestore()
  })
})
