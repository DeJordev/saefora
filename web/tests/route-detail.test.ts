import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

import RouteDetail from '../app/routeexperience/RouteDetail.vue'
import { getRouteEvaluation } from '../generated'
import type { RouteDetail as PublicRoute, RouteEvaluationResponse } from '../generated/types.gen'

vi.mock('../generated', () => ({
  getRouteEvaluation: vi.fn(),
}))

const mockedGetRouteEvaluation = vi.mocked(getRouteEvaluation)

type EvaluationResult = Awaited<ReturnType<typeof getRouteEvaluation>>

const ROUTE_ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'
const OTHER_ID = '7e9d1c3b-5a2f-4e6d-8c0b-1a3f5e7d9b22'
const TOKEN = 'A'.repeat(42) + '_'
const OTHER_TOKEN = 'B'.repeat(42) + '-'

// Each call returns a promise the test settles explicitly, so every state and
// race is observed deterministically.
function deferredRequests() {
  const settlements: Array<(result: EvaluationResult) => void> = []
  const rejections: Array<(reason: unknown) => void> = []
  mockedGetRouteEvaluation.mockImplementation(() => new Promise<EvaluationResult>((resolve, reject) => {
    settlements.push(resolve)
    rejections.push(reject)
  }) as ReturnType<typeof getRouteEvaluation>)
  return { settlements, rejections }
}

function route(overrides: Partial<PublicRoute> = {}): PublicRoute {
  return {
    id: ROUTE_ID,
    name: { gl: 'Fervenza do Toxa', es: 'Cascada del Toxa' },
    shortDescription: { gl: 'Camiño entre carballos ata a fervenza.', es: 'Camino entre robles hasta la cascada.' },
    distanceMeters: 12345,
    ascentMeters: 845.6,
    intendedDurationMinutes: 220,
    rights: {
      author: 'Autora editorial',
      source: 'Fonte editorial',
      rightsBasis: 'license',
      publicAttribution: 'Trazado: Concello de Silleda, CC BY 4.0',
    },
    accessReviewedOn: '2026-09-05',
    evaluationPoints: [{ order: 1, latitude: 42.69, longitude: -8.21 }],
    track: { type: 'LineString', coordinates: [[-8.21, 42.69], [-8.2, 42.7]] },
    ...overrides,
  }
}

function evaluationResponse(overrides: Partial<RouteEvaluationResponse> = {}): RouteEvaluationResponse {
  return {
    route: route(),
    publicationToken: TOKEN,
    consultedAt: '2026-10-03T08:00:00Z',
    evaluationDurationHours: 4,
    evaluation: { status: 'temporary_failure' },
    ...overrides,
  } as RouteEvaluationResponse
}

function success(body: unknown): EvaluationResult {
  return { data: body, error: undefined, response: new Response(null, { status: 200 }) } as EvaluationResult
}

function failure(status: number): EvaluationResult {
  return {
    data: undefined,
    error: { code: 'error', message: 'internal detail' },
    response: new Response(null, { status }),
  } as unknown as EvaluationResult
}

const text = {
  gl: {
    title: 'Ruta de sendeirismo',
    loading: 'Cargando a ruta.',
    unavailable: 'Esta ruta non está dispoñible.',
    error: 'Non puidemos cargar a ruta. Téntao de novo.',
    catalogue: 'Volver ao catálogo de rutas',
    catalogueHref: '/rutas/',
    terms: ['Duración prevista', 'Distancia', 'Desnivel positivo', 'Última revisión do acceso', 'Autoría e fonte'],
    accessNote: 'Última revisión rexistrada do acceso; non garante que hoxe se poida pasar nin que a ruta sexa segura.',
  },
  es: {
    title: 'Ruta de senderismo',
    loading: 'Cargando la ruta.',
    unavailable: 'Esta ruta no está disponible.',
    error: 'No pudimos cargar la ruta. Inténtalo de nuevo.',
    catalogue: 'Volver al catálogo de rutas',
    catalogueHref: '/es/rutas/',
    terms: ['Duración prevista', 'Distancia', 'Desnivel positivo', 'Última revisión del acceso', 'Autoría y fuente'],
    accessNote: 'Última revisión registrada del acceso; no garantiza que hoy se pueda pasar ni que la ruta sea segura.',
  },
} as const

const locales = ['gl', 'es'] as const
type Locale = typeof locales[number]
type Props = { locale: Locale; routeId: string; initial?: { route: PublicRoute; publicationToken: string } }

let wrapper: VueWrapper | undefined

function mountDetail(props: Props) {
  wrapper = mount(RouteDetail, { props, attachTo: document.body })
  return wrapper
}

function expectNoFacts(detail: VueWrapper) {
  expect(detail.find('dl').exists()).toBe(false)
  expect(detail.text()).not.toContain('Fervenza')
  expect(detail.text()).not.toContain('Cascada')
  expect(detail.text()).not.toContain('Concello de Silleda')
}

function expectCatalogueLink(detail: VueWrapper, locale: Locale) {
  const link = detail.get(`article > a[href="${text[locale].catalogueHref}"]`)
  expect(link.text()).toBe(text[locale].catalogue)
}

beforeEach(() => {
  mockedGetRouteEvaluation.mockReset()
  // Every valid opening consults; it stays pending unless a test settles it.
  deferredRequests()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

describe('RouteDetail facts', () => {
  it('renders Galician static facts before their single consultation settles, without rounding', () => {
    const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID, initial: { route: route(), publicationToken: TOKEN } })

    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(1)
    const heading = detail.get('h1')
    expect(heading.text()).toBe('Fervenza do Toxa')
    expect(heading.attributes('lang')).toBeUndefined()
    expect(detail.text()).toContain('Camiño entre carballos ata a fervenza.')
    expect(detail.findAll('[data-route-facts] dt').map((term) => term.text())).toEqual(text.gl.terms)
    expect(detail.findAll('[data-route-facts] dd').map((value) => value.text()))
      .toEqual(['3 h 40 min', '12,3 km', '846 m', '5/9/2026', 'Trazado: Concello de Silleda, CC BY 4.0'])
    expect(detail.get('[role="status"]').classes()).toContain('visually-hidden')
    expect(detail.get('time').attributes('datetime')).toBe('2026-09-05')
    expect(detail.text()).toContain(text.gl.accessNote)
    expect(detail.find('button').exists()).toBe(false)
    expectCatalogueLink(detail, 'gl')
    expect(detail.text()).not.toContain('2026-10-03')
    expect(detail.text()).not.toContain(TOKEN)
  })

  it('uses reviewed Spanish route text inside the Spanish interface', () => {
    const detail = mountDetail({ locale: 'es', routeId: ROUTE_ID, initial: { route: route(), publicationToken: TOKEN } })

    expect(detail.get('h1').text()).toBe('Cascada del Toxa')
    expect(detail.get('h1').attributes('lang')).toBeUndefined()
    expect(detail.get('[data-description]').text()).toBe('Camino entre robles hasta la cascada.')
    expect(detail.get('[data-description]').attributes('lang')).toBeUndefined()
    expect(detail.findAll('[data-route-facts] dt').map((term) => term.text())).toEqual(text.es.terms)
    expect(detail.text()).toContain(text.es.accessNote)
    expectCatalogueLink(detail, 'es')
  })

  it('keeps Galician route text marked as Galician when no Spanish review exists', () => {
    const galicianOnly = route({ name: { gl: 'Fervenza do Toxa' }, shortDescription: { gl: 'Camiño entre carballos.' } })

    const detail = mountDetail({ locale: 'es', routeId: ROUTE_ID, initial: { route: galicianOnly, publicationToken: TOKEN } })

    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(detail.get('h1').attributes('lang')).toBe('gl')
    expect(detail.get('[data-description]').text()).toBe('Camiño entre carballos.')
    expect(detail.get('[data-description]').attributes('lang')).toBe('gl')
  })

  it.each([
    [845, '14 h 5 min', 0, '0 m'],
    [780, '13 h', 1234.4, '1234 m'],
    [45, '45 min', 12, '12 m'],
  ])('shows %i minutes exactly as %s, including durations beyond the evaluated limit', (minutes, duration, ascent, ascentText) => {
    const detail = mountDetail({
      locale: 'es',
      routeId: ROUTE_ID,
      initial: { route: route({ intendedDurationMinutes: minutes, ascentMeters: ascent }), publicationToken: TOKEN },
    })

    const values = detail.findAll('[data-route-facts] dd').map((value) => value.text())
    expect(values[0]).toBe(duration)
    expect(values[2]).toBe(ascentText)
  })

  it('keeps Galician numeric and date conventions when the runtime lacks Galician locale data', () => {
    const { NumberFormat, DateTimeFormat } = Intl
    // Some browser builds ship no Galician ICU data and silently fall back to English.
    const withoutGalician = (locales?: string | string[]) => {
      const available = ([] as string[]).concat(locales ?? []).filter((locale) => locale !== 'gl')
      return available.length > 0 ? available : 'en'
    }
    vi.stubGlobal('Intl', {
      NumberFormat: function (locales?: string | string[], options?: Intl.NumberFormatOptions) {
        return new NumberFormat(withoutGalician(locales), options)
      },
      DateTimeFormat: function (locales?: string | string[], options?: Intl.DateTimeFormatOptions) {
        return new DateTimeFormat(withoutGalician(locales), options)
      },
    })
    try {
      const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID, initial: { route: route(), publicationToken: TOKEN } })

      expect(detail.findAll('[data-route-facts] dd').map((value) => value.text()).slice(0, 4))
        .toEqual(['3 h 40 min', '12,3 km', '846 m', '5/9/2026'])
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('renders editorial text as text, never as markup', () => {
    const hostile = route({
      name: { gl: '<img src=x onerror="alert(1)">Ruta' },
      shortDescription: { gl: '<script>alert(1)</script>' },
      rights: { ...route().rights, publicAttribution: '<a href="https://example.test">Fonte</a>' },
    })

    const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID, initial: { route: hostile, publicationToken: TOKEN } })

    expect(detail.find('img').exists()).toBe(false)
    expect(detail.find('script').exists()).toBe(false)
    expect(detail.findAll('a').map((link) => link.attributes('href'))).toEqual(['/rutas/', '/observacions/', '/rutas/'])
    expect(detail.get('h1').text()).toBe('<img src=x onerror="alert(1)">Ruta')
  })

  it.each([
    ['gl', 'not-a-route'],
    ['es', 'not-a-route'],
    ['gl', ROUTE_ID.toUpperCase()],
  ] as const)('renders the %s unavailable page without requesting the malformed id %s', (locale, routeId) => {
    const detail = mountDetail({ locale, routeId, initial: undefined })

    expect(mockedGetRouteEvaluation).not.toHaveBeenCalled()
    expect(detail.get('[role="status"]').text()).toBe(text[locale].unavailable)
    expect(detail.get('[role="status"]').classes()).not.toContain('visually-hidden')
    expect(detail.get('h1').text()).toBe(text[locale].title)
    expectNoFacts(detail)
    expectCatalogueLink(detail, locale)
  })

  it('ignores a static payload that belongs to another route', async () => {
    deferredRequests()

    const detail = mountDetail({ locale: 'gl', routeId: OTHER_ID, initial: { route: route(), publicationToken: TOKEN } })
    await flushPromises()

    expectNoFacts(detail)
    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(1)
    expect(mockedGetRouteEvaluation.mock.calls[0]![0]!.path).toEqual({ routeId: OTHER_ID })
  })
})

describe('RouteDetail live consultation', () => {
  it.each(locales)('opens the %s loading shell with one owned request and no focus change', async (locale) => {
    deferredRequests()
    const outside = document.createElement('button')
    document.body.append(outside)
    outside.focus()

    const detail = mountDetail({ locale, routeId: ROUTE_ID })
    await flushPromises()

    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(1)
    const options = mockedGetRouteEvaluation.mock.calls[0]![0]!
    expect(options.path).toEqual({ routeId: ROUTE_ID })
    expect(options.signal).toBeInstanceOf(AbortSignal)
    expect(detail.get('[role="status"]').text()).toBe(text[locale].loading)
    expect(detail.get('[role="status"]').classes()).not.toContain('visually-hidden')
    expect(detail.get('h1').text()).toBe(text[locale].title)
    expectNoFacts(detail)
    expectCatalogueLink(detail, locale)
    expect(document.activeElement).toBe(outside)
    outside.remove()
  })

  it('shows a live route whose evaluation failed temporarily without moving focus', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID })

    settlements[0]!(success(evaluationResponse()))
    await flushPromises()

    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(detail.findAll('[data-route-facts] dd')).toHaveLength(5)
    expect(detail.get('[role="status"]').classes()).toContain('visually-hidden')
    expect(detail.find('article > button').exists()).toBe(false)
    expect(document.activeElement).toBe(document.body)
    expect(detail.text()).not.toContain(TOKEN)
    expect(detail.emitted('shown')).toEqual([[{ route: route(), publicationToken: TOKEN }]])
  })

  it('reports only later changes of a shown static publication', async () => {
    deferredRequests()
    const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID, initial: { route: route(), publicationToken: TOKEN } })
    await flushPromises()

    await detail.setProps({ routeId: OTHER_ID, initial: undefined })

    expect(detail.emitted('shown')).toEqual([[undefined]])
  })

  it.each(locales)('replaces the %s shell with the generic unavailable page on 404', async (locale) => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ locale, routeId: ROUTE_ID })

    settlements[0]!(failure(404))
    await flushPromises()

    expect(detail.get('[role="status"]').text()).toBe(text[locale].unavailable)
    expect(detail.get('[role="status"]').classes()).not.toContain('visually-hidden')
    expect(detail.find('button').exists()).toBe(false)
    expectNoFacts(detail)
    expectCatalogueLink(detail, locale)
  })

  const failures: Array<[string, (settle: { settlements: Array<(r: EvaluationResult) => void>; rejections: Array<(r: unknown) => void> }) => void]> = [
    ['500', ({ settlements }) => settlements[0]!(failure(500))],
    ['503', ({ settlements }) => settlements[0]!(failure(503))],
    ['a transport rejection', ({ rejections }) => rejections[0]!(new TypeError('network down'))],
    ['a response without a route', ({ settlements }) => settlements[0]!(success({ publicationToken: TOKEN }))],
    ['a response for another route', ({ settlements }) => settlements[0]!(success(evaluationResponse({ route: route({ id: OTHER_ID }) })))],
    ['a malformed publication token', ({ settlements }) => settlements[0]!(success(evaluationResponse({ publicationToken: 'short' })))],
    ['a malformed review date', ({ settlements }) => settlements[0]!(success(evaluationResponse({ route: route({ accessReviewedOn: '05/09/2026' }) })))],
    ['a non-numeric distance', ({ settlements }) => settlements[0]!(success(evaluationResponse({ route: route({ distanceMeters: '12' as unknown as number }) })))],
  ]

  it.each(failures)('offers a generic retry after %s', async (_, settle) => {
    const requests = deferredRequests()
    const detail = mountDetail({ locale: 'es', routeId: ROUTE_ID })

    settle(requests)
    await flushPromises()

    expect(detail.get('[role="status"]').text()).toBe(text.es.error)
    expect(detail.get('[role="status"]').classes()).not.toContain('visually-hidden')
    expect(detail.get('button').text()).toBe('Reintentar')
    expect(detail.text()).not.toContain('internal detail')
    expect(detail.text()).not.toContain('network down')
    expectNoFacts(detail)
    expectCatalogueLink(detail, 'es')
  })
})

describe('RouteDetail retry', () => {
  async function failedDetail(locale: Locale = 'gl') {
    const requests = deferredRequests()
    const detail = mountDetail({ locale, routeId: ROUTE_ID })
    requests.settlements[0]!(failure(503))
    await flushPromises()
    const button = detail.get('button')
    ;(button.element as HTMLButtonElement).focus()
    return { detail, button, ...requests }
  }

  it('keeps focus on the retry button while one explicit request loads', async () => {
    const { detail, button } = await failedDetail()

    await button.trigger('click')
    await button.trigger('click')

    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(2)
    expect(detail.get('[role="status"]').text()).toBe(text.gl.loading)
    expect(document.activeElement).toBe(button.element)
  })

  it('focuses the route heading after a successful retry that still owns focus', async () => {
    const { detail, button, settlements } = await failedDetail()
    await button.trigger('click')

    settlements[1]!(success(evaluationResponse()))
    await flushPromises()

    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(document.activeElement).toBe(detail.get('h1').element)
  })

  it('focuses the unavailable message when a retry that owns focus resolves 404', async () => {
    const { detail, button, settlements } = await failedDetail()
    await button.trigger('click')

    settlements[1]!(failure(404))
    await flushPromises()

    const message = detail.get('[role="status"]')
    expect(message.text()).toBe(text.gl.unavailable)
    expect(document.activeElement).toBe(message.element)
  })

  it('keeps the retry button focused when the retry fails again', async () => {
    const { detail, button, settlements } = await failedDetail()
    await button.trigger('click')

    settlements[1]!(failure(500))
    await flushPromises()

    expect(detail.get('[role="status"]').text()).toBe(text.gl.error)
    expect(document.activeElement).toBe(detail.get('button').element)
  })

  it('leads back to the catalogue from every state and names the route once it is shown', async () => {
    const { detail, button, settlements } = await failedDetail()
    const crumbs = () => detail.findAll('nav[aria-label="Migas de pan"] [data-crumb]').map((crumb) => (
      [crumb.text(), crumb.attributes('href'), crumb.attributes('aria-current')]))
    expect(crumbs()).toEqual([['Rutas', '/rutas/', undefined]])

    await button.trigger('click')
    settlements[1]!(success(evaluationResponse()))
    await flushPromises()

    expect(crumbs()).toEqual([['Rutas', '/rutas/', undefined], ['Fervenza do Toxa', undefined, 'page']])
  })

  it('does not take focus back when the visitor moved away during the retry', async () => {
    const { detail, button, settlements } = await failedDetail()
    await button.trigger('click')
    const link = detail.get('a').element as HTMLAnchorElement
    link.focus()

    settlements[1]!(success(evaluationResponse()))
    await flushPromises()

    expect(detail.get('h1').text()).toBe('Fervenza do Toxa')
    expect(document.activeElement).toBe(link)
  })
})

describe('RouteDetail ownership', () => {
  it('aborts the old request on a route change and ignores its later success', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID })
    const firstSignal = mockedGetRouteEvaluation.mock.calls[0]![0]!.signal!

    await detail.setProps({ routeId: OTHER_ID })

    expect(firstSignal.aborted).toBe(true)
    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(2)
    expect(mockedGetRouteEvaluation.mock.calls[1]![0]!.path).toEqual({ routeId: OTHER_ID })
    settlements[0]!(success(evaluationResponse()))
    await flushPromises()
    expect(detail.get('[role="status"]').text()).toBe(text.gl.loading)
    expectNoFacts(detail)

    settlements[1]!(success(evaluationResponse({ route: route({ id: OTHER_ID, name: { gl: 'Outra ruta' } }), publicationToken: OTHER_TOKEN })))
    await flushPromises()
    expect(detail.get('h1').text()).toBe('Outra ruta')
  })

  it.each([
    ['failure', (s: (r: EvaluationResult) => void) => s(failure(500))],
    ['404', (s: (r: EvaluationResult) => void) => s(failure(404))],
  ])('ignores an obsolete %s after the replacement settled', async (_, settleObsolete) => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID })
    await detail.setProps({ routeId: OTHER_ID })
    settlements[1]!(success(evaluationResponse({ route: route({ id: OTHER_ID, name: { gl: 'Outra ruta' } }) })))
    await flushPromises()

    settleObsolete(settlements[0]!)
    await flushPromises()

    expect(detail.get('h1').text()).toBe('Outra ruta')
    expect(detail.find('article > button').exists()).toBe(false)
  })

  it('ignores an obsolete rejection before the replacement settles', async () => {
    const { settlements, rejections } = deferredRequests()
    const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID })
    await detail.setProps({ routeId: OTHER_ID })

    rejections[0]!(new DOMException('aborted', 'AbortError'))
    await flushPromises()
    expect(detail.get('[role="status"]').text()).toBe(text.gl.loading)

    settlements[1]!(success(evaluationResponse({ route: route({ id: OTHER_ID, name: { gl: 'Outra ruta' } }) })))
    await flushPromises()
    expect(detail.get('h1').text()).toBe('Outra ruta')
  })

  it('switches to a matching static payload and clears facts from the previous route', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID })
    const firstSignal = mockedGetRouteEvaluation.mock.calls[0]![0]!.signal!

    const other = route({ id: OTHER_ID, name: { gl: 'Outra ruta' } })
    await detail.setProps({ routeId: OTHER_ID, initial: { route: other, publicationToken: OTHER_TOKEN } })

    expect(firstSignal.aborted).toBe(true)
    expect(mockedGetRouteEvaluation).toHaveBeenCalledTimes(2)
    expect(mockedGetRouteEvaluation.mock.calls[1]![0]!.path).toEqual({ routeId: OTHER_ID })
    expect(detail.get('h1').text()).toBe('Outra ruta')
    settlements[0]!(success(evaluationResponse()))
    await flushPromises()
    expect(detail.get('h1').text()).toBe('Outra ruta')
  })

  it('clears earlier facts when the next route is malformed', async () => {
    const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID, initial: { route: route(), publicationToken: TOKEN } })

    await detail.setProps({ routeId: 'bad', initial: undefined })

    expect(detail.get('[role="status"]').text()).toBe(text.gl.unavailable)
    expectNoFacts(detail)
  })

  it('does not focus the old route heading when the route changes during the post-retry render', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID })
    settlements[0]!(failure(503))
    await flushPromises()
    const button = detail.get('button')
    ;(button.element as HTMLButtonElement).focus()
    await button.trigger('click')

    settlements[1]!(success(evaluationResponse()))
    // Let the settlement run, then replace the route before the focus render.
    await Promise.resolve()
    await Promise.resolve()
    await detail.setProps({ routeId: OTHER_ID })
    await flushPromises()
    await nextTick()

    expect(detail.get('[role="status"]').text()).toBe(text.gl.loading)
    expect(document.activeElement).not.toBe(detail.get('h1').element)
    expectNoFacts(detail)
  })

  it('does not show the old route when the route changes just after its request settled', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID })

    settlements[0]!(success(evaluationResponse()))
    await Promise.resolve()
    await Promise.resolve()
    await detail.setProps({ routeId: OTHER_ID })
    await flushPromises()

    expect(detail.get('[role="status"]').text()).toBe(text.gl.loading)
    expectNoFacts(detail)
  })

  it('aborts on unmount and stays inert afterwards', async () => {
    const { settlements } = deferredRequests()
    const detail = mountDetail({ locale: 'gl', routeId: ROUTE_ID })
    const signal = mockedGetRouteEvaluation.mock.calls[0]![0]!.signal!

    detail.unmount()
    wrapper = undefined
    expect(signal.aborted).toBe(true)

    settlements[0]!(success(evaluationResponse()))
    await flushPromises()
    expect(document.activeElement).toBe(document.body)
  })
})
