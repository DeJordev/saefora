import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import RouteCatalogue from '../app/routeexperience/RouteCatalogue.vue'
import { listRoutes } from '../generated'
import type { RouteList, RouteSummary } from '../generated/types.gen'

vi.mock('../generated', () => ({
  listRoutes: vi.fn(),
}))

const mockedListRoutes = vi.mocked(listRoutes)

type ListResult = Awaited<ReturnType<typeof listRoutes>>

// Each call returns a promise the test settles explicitly, so every append
// state and every settlement order is observed deterministically.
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

const text = {
  gl: {
    loadMore: 'Cargar máis',
    retry: 'Reintentar',
    loadingMore: 'Cargando máis rutas.',
    moreError: 'Non foi posible cargar máis rutas. Téntao de novo.',
    noMore: 'Non hai máis rutas.',
    more: 'Hai máis rutas no catálogo que non se amosan aquí.',
    loading: 'Cargando as rutas.',
  },
  es: {
    loadMore: 'Cargar más',
    retry: 'Reintentar',
    loadingMore: 'Cargando más rutas.',
    moreError: 'No ha sido posible cargar más rutas. Inténtalo de nuevo.',
    noMore: 'No hay más rutas.',
    more: 'Hay más rutas en el catálogo que no se muestran aquí.',
    loading: 'Cargando las rutas.',
  },
} as const

const locales = ['gl', 'es'] as const

let wrapper: VueWrapper | undefined

beforeEach(() => {
  mockedListRoutes.mockReset()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

function query(call: number) {
  return mockedListRoutes.mock.calls[call]![0]!.query
}

function signal(call: number) {
  return mockedListRoutes.mock.calls[call]![0]!.signal!
}

function ids(catalogue: VueWrapper) {
  return catalogue.findAll('ul > li a').map((link) => link.attributes('href'))
}

function status(catalogue: VueWrapper) {
  return catalogue.get('[role="status"]')
}

function continuation(catalogue: VueWrapper) {
  return catalogue.find('ul ~ button')
}

function link(catalogue: VueWrapper, index: number) {
  return catalogue.findAll('ul > li a')[index]!.element
}

// Mounts a Galician or Spanish catalogue whose first page holds the given
// routes and continuation, leaving the continuation button focused.
async function firstPage(locale: 'gl' | 'es', firstIds: string[], cursor = 'cursor-2') {
  const requests = deferredRequests()
  const catalogue = mount(RouteCatalogue, { props: { locale }, attachTo: document.body })
  wrapper = catalogue
  requests.settlements[0]!(page(firstIds, cursor))
  await flushPromises()
  ;(continuation(catalogue).element as HTMLButtonElement).focus()
  return { catalogue, ...requests }
}

describe('RouteCatalogue continuation', () => {
  it.each(locales)('offers a native %s continuation button only after cards with a cursor', async (locale) => {
    const { catalogue } = await firstPage(locale, ['a'])

    const button = continuation(catalogue)
    expect(button.text()).toBe(text[locale].loadMore)
    expect(button.attributes('type')).toBe('button')
    expect(status(catalogue).text()).toContain(text[locale].more)
    expect(catalogue.text()).not.toContain('cursor-2')

    wrapper!.unmount()
    const last = deferredRequests()
    wrapper = mount(RouteCatalogue, { props: { locale }, attachTo: document.body })
    last.settlements[0]!(page(['a']))
    await flushPromises()

    expect(wrapper.find('button').exists()).toBe(false)
  })

  it.each(locales)('appends two successive %s pages with the exact cursors for any duration', async (locale) => {
    const { catalogue, settlements } = await firstPage(locale, ['a', 'b'])

    await continuation(catalogue).trigger('click')
    settlements[1]!(page(['c'], 'cursor-3'))
    await flushPromises()

    expect(query(1)).toEqual({ limit: 20, cursor: 'cursor-2' })
    expect(ids(catalogue)).toHaveLength(3)
    expect(document.activeElement).toBe(link(catalogue, 2))
    expect(status(catalogue).text()).toContain(text[locale].more)

    ;(continuation(catalogue).element as HTMLButtonElement).focus()
    await continuation(catalogue).trigger('click')
    settlements[2]!(page(['d', 'e'], 'cursor-4'))
    await flushPromises()

    expect(query(2)).toEqual({ limit: 20, cursor: 'cursor-3' })
    expect(ids(catalogue)).toEqual(['a', 'b', 'c', 'd', 'e'].map((id) => expect.stringContaining(`/${id}/`)))
    expect(document.activeElement).toBe(link(catalogue, 3))
    expect(continuation(catalogue).exists()).toBe(true)
  })

  it('repeats the applied maximum duration with the continuation cursor', async () => {
    const { catalogue, settlements } = await firstPage('gl', ['a'])
    await catalogue.get('select').setValue('240')
    settlements[1]!(page(['b'], 'filtered-2'))
    await flushPromises()

    await continuation(catalogue).trigger('click')

    expect(query(1)).toEqual({ limit: 20, maxDurationMinutes: 240 })
    expect(query(2)).toEqual({ limit: 20, maxDurationMinutes: 240, cursor: 'filtered-2' })
  })

  it.each(locales)('keeps %s cards, select and focused button while one append loads', async (locale) => {
    const { catalogue } = await firstPage(locale, ['a', 'b'])
    const button = continuation(catalogue)

    await button.trigger('click')
    await button.trigger('click')
    await button.trigger('click')

    expect(mockedListRoutes).toHaveBeenCalledTimes(2)
    expect(ids(catalogue)).toHaveLength(2)
    expect(status(catalogue).text()).toBe(text[locale].loadingMore)
    expect(status(catalogue).text()).not.toBe(text[locale].loading)
    expect(continuation(catalogue).element).toBe(button.element)
    expect(document.activeElement).toBe(button.element)
    expect(catalogue.get('select').attributes('disabled')).toBeUndefined()
  })

  it.each(locales)('retires %s continuation after a non-empty last page', async (locale) => {
    const { catalogue, settlements } = await firstPage(locale, ['a'])

    await continuation(catalogue).trigger('click')
    settlements[1]!(page(['b']))
    await flushPromises()

    expect(ids(catalogue)).toHaveLength(2)
    expect(continuation(catalogue).exists()).toBe(false)
    expect(status(catalogue).text()).toBe(text[locale].noMore)
    expect(document.activeElement).toBe(link(catalogue, 1))
  })

  it.each([
    ['without a cursor', undefined],
    ['carrying an unexpected cursor', 'cursor-3'],
  ])('ends at an empty additional page %s and focuses the terminal message', async (_, cursor) => {
    const { catalogue, settlements } = await firstPage('es', ['a'])

    await continuation(catalogue).trigger('click')
    settlements[1]!(page([], cursor))
    await flushPromises()

    expect(mockedListRoutes).toHaveBeenCalledTimes(2)
    expect(ids(catalogue)).toHaveLength(1)
    expect(continuation(catalogue).exists()).toBe(false)
    expect(status(catalogue).text()).toBe(text.es.noMore)
    expect(status(catalogue).attributes('tabindex')).toBe('-1')
    expect(document.activeElement).toBe(status(catalogue).element)
  })

  it.each([
    ['success', (settle: (result: ListResult) => void) => settle(page(['b'], 'cursor-3'))],
    ['empty end', (settle: (result: ListResult) => void) => settle(page([]))],
  ] as const)('preserves focus the visitor moved elsewhere before a %s settles', async (_, settle) => {
    const { catalogue, settlements } = await firstPage('gl', ['a'])

    await continuation(catalogue).trigger('click')
    const firstLink = link(catalogue, 0) as HTMLAnchorElement
    firstLink.focus()
    settle(settlements[1]!)
    await flushPromises()

    expect(document.activeElement).toBe(firstLink)
  })
})

describe('RouteCatalogue continuation failure', () => {
  it.each(locales.flatMap((locale) => [
    [locale, 'an API error', (settle: (result: ListResult) => void) => settle(failure({ message: 'secret.example' }))],
    [locale, 'a malformed page', (settle: (result: ListResult) => void) => settle(success({} as RouteList))],
    [locale, 'a thrown failure', (_: unknown, reject: (reason: unknown) => void) => reject(new Error('secret.example'))],
  ] as const))('keeps %s cards after %s and retries the same page', async (locale, _, fail) => {
    const { catalogue, settlements, rejections } = await firstPage(locale, ['a'])
    const button = continuation(catalogue)

    await button.trigger('click')
    fail(settlements[1]!, rejections[1]!)
    await flushPromises()

    expect(ids(catalogue)).toHaveLength(1)
    expect(status(catalogue).text()).toBe(text[locale].moreError)
    expect(catalogue.text()).not.toContain('secret')
    expect(continuation(catalogue).element).toBe(button.element)
    expect(button.text()).toBe(text[locale].retry)
    expect(document.activeElement).toBe(button.element)

    await button.trigger('click')
    await button.trigger('click')

    expect(mockedListRoutes).toHaveBeenCalledTimes(3)
    expect(query(2)).toEqual({ limit: 20, cursor: 'cursor-2' })
    expect(status(catalogue).text()).toBe(text[locale].loadingMore)
  })

  it('repeats a failed retry and appends normally when the retry succeeds', async () => {
    const { catalogue, settlements, rejections } = await firstPage('gl', ['a'])
    const button = continuation(catalogue)

    await button.trigger('click')
    settlements[1]!(failure({ status: 'error' }))
    await flushPromises()
    await button.trigger('click')
    rejections[2]!(new TypeError('network'))
    await flushPromises()

    expect(status(catalogue).text()).toBe(text.gl.moreError)
    expect(document.activeElement).toBe(button.element)

    await button.trigger('click')
    settlements[3]!(page(['b'], 'cursor-3'))
    await flushPromises()

    expect([1, 2, 3].map(query)).toEqual(Array(3).fill({ limit: 20, cursor: 'cursor-2' }))
    expect(ids(catalogue)).toHaveLength(2)
    expect(continuation(catalogue).text()).toBe(text.gl.loadMore)
    expect(document.activeElement).toBe(link(catalogue, 1))

    ;(continuation(catalogue).element as HTMLButtonElement).focus()
    await continuation(catalogue).trigger('click')
    expect(query(4)).toEqual({ limit: 20, cursor: 'cursor-3' })
  })
})

// A duration change replaces any pending append or retry with a fresh first
// page; nothing the obsolete request settles may append, clear ownership,
// overwrite status or cursor, or move focus.
describe('RouteCatalogue continuation ownership', () => {
  const obsoleteOutcomes = [
    ['success', (settle: (result: ListResult) => void) => settle(page(['old'], 'old-cursor'))],
    ['empty end', (settle: (result: ListResult) => void) => settle(page([]))],
    ['API error', (settle: (result: ListResult) => void) => settle(failure({ status: 'error' }))],
    ['rejection', (_: unknown, reject: (reason: unknown) => void) => reject(new DOMException('aborted', 'AbortError'))],
  ] as const

  describe.each([
    ['append', 1],
    ['retry', 2],
  ] as const)('pending %s', (_, obsoleteCall) => {
    describe.each(['before', 'after'] as const)('obsolete response arrives %s the replacement', (order) => {
      it.each(obsoleteOutcomes)('ignores an obsolete %s', async (_, settleOld) => {
        const { catalogue, settlements, rejections } = await firstPage('gl', ['a'])
        await continuation(catalogue).trigger('click')
        if (obsoleteCall === 2) {
          settlements[1]!(failure({ status: 'error' }))
          await flushPromises()
          await continuation(catalogue).trigger('click')
        }

        const select = catalogue.get('select')
        ;(select.element as HTMLSelectElement).focus()
        await select.setValue('120')
        const replacement = obsoleteCall + 1

        expect(signal(obsoleteCall).aborted).toBe(true)
        expect(query(replacement)).toEqual({ limit: 20, maxDurationMinutes: 120 })
        expect(catalogue.find('ul').exists()).toBe(false)
        expect(status(catalogue).text()).toBe(text.gl.loading)

        const settleReplacement = () => settlements[replacement]!(page(['new'], 'new-cursor'))
        const settleObsolete = () => settleOld(settlements[obsoleteCall]!, rejections[obsoleteCall]!)
        for (const settle of order === 'before' ? [settleObsolete, settleReplacement] : [settleReplacement, settleObsolete]) {
          settle()
          await flushPromises()
          expect(document.activeElement).toBe(select.element)
        }

        expect(ids(catalogue)).toEqual(['/rutas/new/'])
        expect(status(catalogue).text()).toContain(text.gl.more)
        expect(continuation(catalogue).text()).toBe(text.gl.loadMore)

        await continuation(catalogue).trigger('click')
        expect(query(replacement + 1)).toEqual({ limit: 20, maxDurationMinutes: 120, cursor: 'new-cursor' })
      })
    })
  })

  it.each([
    ['success', page(['b'], 'cursor-3')],
    ['empty end', page([])],
  ])('does not move focus after a %s once the duration changes during the DOM update', async (_, result) => {
    const { catalogue, settlements } = await firstPage('gl', ['a'])
    await continuation(catalogue).trigger('click')
    const select = catalogue.get('select').element as HTMLSelectElement

    // Fires inside the render that applies the settlement, before the
    // component's post-update focus work runs.
    const observer = new MutationObserver(() => {
      observer.disconnect()
      select.focus()
      select.value = '480'
      select.dispatchEvent(new Event('change'))
    })
    observer.observe(catalogue.element, { subtree: true, childList: true, characterData: true })
    settlements[1]!(result)
    await flushPromises()

    expect(query(2)).toEqual({ limit: 20, maxDurationMinutes: 480 })
    expect(document.activeElement).toBe(select)
  })

  it.each([
    ['append', 1],
    ['retry', 2],
  ] as const)('aborts a pending %s on unmount and ignores its late settlement', async (_, call) => {
    const { catalogue, settlements } = await firstPage('gl', ['a'])
    const error = vi.spyOn(console, 'error').mockImplementation(() => undefined)
    await continuation(catalogue).trigger('click')
    if (call === 2) {
      settlements[1]!(failure({ status: 'error' }))
      await flushPromises()
      await continuation(catalogue).trigger('click')
    }

    catalogue.unmount()
    wrapper = undefined
    expect(signal(call).aborted).toBe(true)

    settlements[call]!(page(['late'], 'late-cursor'))
    await flushPromises()

    expect(mockedListRoutes).toHaveBeenCalledTimes(call + 1)
    expect(error).not.toHaveBeenCalled()
    error.mockRestore()
  })
})
