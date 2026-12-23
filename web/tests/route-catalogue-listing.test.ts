import { enableAutoUnmount, flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'

import { publishedLocales } from '../app/i18n/locales'
import { messages } from '../app/i18n/messages'
import { detailPath } from '../app/routeexperience/navigation-query'
import RouteCatalogue from '../app/routeexperience/RouteCatalogue.vue'
import type { ListedRoute } from '../app/routeexperience/static-listing'
import type { CatalogueLocation } from '../app/routeexperience/useCatalogueNavigation'
import { listRoutes } from '../generated'
import type { RouteSummary } from '../generated/types.gen'

vi.mock('../generated', () => ({ listRoutes: vi.fn() }))

const mockedListRoutes = vi.mocked(listRoutes)
type ListResult = Awaited<ReturnType<typeof listRoutes>>

// More routes than one page of the live table shows.
const listing: ListedRoute[] = Array.from({ length: 12 }, (_, index) => ({
  id: `route-${index}`,
  name: { gl: `Ruta estática ${index}`, es: `Ruta estática ${index} es` },
  distanceMeters: 12345,
  ascentMeters: 846,
  intendedDurationMinutes: 220,
}))

function live(id: string, name: string): RouteSummary {
  return {
    id, origin: 'manual', name: { gl: name }, shortDescription: { gl: 'D' },
    distanceMeters: 8000, ascentMeters: 120, intendedDurationMinutes: 150, bbox: [-8.2, 42.6, -8.1, 42.7],
  }
}

function pendingRequests() {
  const settle: Array<(result: ListResult) => void> = []
  mockedListRoutes.mockImplementation(() => new Promise<ListResult>((resolve) => {
    settle.push(resolve)
  }) as ReturnType<typeof listRoutes>)
  return {
    succeed: (items: RouteSummary[]) => settle.at(-1)!({ data: { items }, error: undefined } as ListResult),
    fail: () => settle.at(-1)!({ data: undefined, error: {} } as ListResult),
  }
}

function mountCatalogue(location?: CatalogueLocation) {
  return mount(RouteCatalogue, { props: { locale: 'gl', listing, location }, attachTo: document.body })
}

const staticLinks = (catalogue: VueWrapper) => catalogue.findAll<HTMLAnchorElement>('[data-static-listing] a')

enableAutoUnmount(afterEach)
beforeEach(() => {
  mockedListRoutes.mockReset()
})

describe('RouteCatalogue static listing', () => {
  it('links a stage by its readable name', async () => {
    const stage = { ...listing[0]!, name: { text: 'A_RÚA-QUIROGA', lang: 'und' as const }, displayName: 'A Rúa – Quiroga' }
    const html = await renderToString(createSSRApp(RouteCatalogue, { locale: 'gl', listing: [stage] }))

    expect(html).toContain('>A Rúa – Quiroga</a>')
    expect(html).not.toContain('A_RÚA-QUIROGA')
  })

  it.each(publishedLocales)('links every %s route with its magnitudes in the initial HTML', async (locale) => {
    const html = await renderToString(createSSRApp(RouteCatalogue, { locale, listing }))
    const page = new DOMParser().parseFromString(html, 'text/html')

    const rows = [...page.querySelectorAll('[data-static-listing] tbody tr')]
    expect(rows.map((row) => row.querySelector('a')?.getAttribute('href'))).toEqual(listing.map(({ id }) => detailPath(locale, id)))
    expect(rows[0]!.querySelector('a')!.textContent).toBe(locale === 'es' ? 'Ruta estática 0 es' : 'Ruta estática 0')
    const facts = [...rows[0]!.querySelectorAll('td')].map((cell) => cell.textContent.trim())
    expect(facts).toHaveLength(3)
    expect(facts[0]).toMatch(/^3 \S+ 40 min$/i)
    expect(facts[1]).toMatch(/^12[.,]3 km$/)
    expect(facts[2]).toBe('846 m')
    expect(html).not.toContain(messages[locale].catalogue.loading)
  })

  it('keeps the generic shell loading without a listing', async () => {
    const html = await renderToString(createSSRApp(RouteCatalogue, { locale: 'gl' }))

    expect(html).toContain(messages.gl.catalogue.loading)
    expect(html).not.toContain('data-static-listing')
  })

  it('stays while the live catalogue loads and gives way to its answer', async () => {
    const requests = pendingRequests()
    const catalogue = mountCatalogue()
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(messages.gl.catalogue.loading)
    expect(staticLinks(catalogue)).toHaveLength(listing.length)

    requests.succeed([live('route-live', 'Ruta viva')])
    await flushPromises()

    expect(staticLinks(catalogue)).toHaveLength(0)
    expect(catalogue.findAll('tbody a').map((link) => link.text())).toEqual(['Ruta viva'])
  })

  // A visible notice above the listing would push the page down and back.
  it('announces the load over the listing without moving it', async () => {
    const requests = pendingRequests()
    const catalogue = mountCatalogue()
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(messages.gl.catalogue.loading)
    expect(catalogue.get('[role="status"]').classes()).toContain('visually-hidden')

    requests.fail()
    await flushPromises()

    expect(catalogue.get('[role="status"]').classes()).not.toContain('visually-hidden')
  })

  it('shows the load notice once a filter has removed the listing', async () => {
    pendingRequests()
    const catalogue = mountCatalogue()

    await catalogue.get('select').setValue('240')

    expect(catalogue.get('[role="status"]').classes()).not.toContain('visually-hidden')
  })

  it('never stands in for a failed catalogue, not even while retrying', async () => {
    const requests = pendingRequests()
    const catalogue = mountCatalogue()

    requests.fail()
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(messages.gl.catalogue.error)
    expect(staticLinks(catalogue)).toHaveLength(0)

    await catalogue.get('button').trigger('click')
    expect(catalogue.get('[role="status"]').text()).toBe(messages.gl.catalogue.loading)
    expect(staticLinks(catalogue)).toHaveLength(0)
  })

  it('gives way to an empty catalogue', async () => {
    const requests = pendingRequests()
    const catalogue = mountCatalogue()

    requests.succeed([])
    await flushPromises()

    expect(catalogue.get('[role="status"]').text()).toBe(messages.gl.catalogue.empty)
    expect(staticLinks(catalogue)).toHaveLength(0)
  })

  it('is not shown as the result of a filter', async () => {
    pendingRequests()
    const catalogue = mountCatalogue()

    await catalogue.get('select').setValue('240')

    expect(staticLinks(catalogue)).toHaveLength(0)
  })

  it('is not shown as the result of a filter linked in the URL', async () => {
    pendingRequests()
    const catalogue = mountCatalogue({
      query: () => ({ maxDurationMinutes: '240' }), replace: () => {}, entry: () => undefined, open: () => {},
    })
    await flushPromises()

    expect(staticLinks(catalogue)).toHaveLength(0)
  })

  it('hands keyboard focus over to the same live route', async () => {
    const requests = pendingRequests()
    const catalogue = mountCatalogue()
    staticLinks(catalogue)[3]!.element.focus()

    requests.succeed([live('route-1', 'Unha'), live('route-3', 'Tres')])
    await flushPromises()

    expect(document.activeElement?.textContent).toBe('Tres')
    expect(document.activeElement?.closest('[data-static-listing]')).toBeNull()
  })

  it.each([
    ['fails', 'fail'],
    ['no longer has the route', 'succeed'],
  ] as const)('hands keyboard focus to the heading when the live catalogue %s', async (_, outcome) => {
    const requests = pendingRequests()
    const catalogue = mountCatalogue()
    staticLinks(catalogue)[3]!.element.focus()

    requests[outcome]([live('route-1', 'Unha')])
    await flushPromises()

    expect(document.activeElement).toBe(catalogue.get('h1').element)
  })
})
