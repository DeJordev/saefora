import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp, nextTick, reactive } from 'vue'
import { renderToString } from 'vue/server-renderer'

import App from '../app/app.vue'
import DefaultLayout from '../app/layouts/default.vue'
import type { Locale } from '../app/i18n/messages'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'
import { locationMessages } from '../app/locationexperience/messages'
import SpanishLocationEntryPage from '../app/pages/es/localizaciones/index.vue'
import { expectedSectionLinks, expectedServiceLinks, layoutStubs, navigationLabels, navigationLinks } from './support/site-chrome'

const SELECTED = { latitude: 42.8806, longitude: -8.5457 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 40_320, warnings: [] }
const POINT = { forecastCoordinate: { latitude: 42.88, longitude: -8.55 }, effectivePoints: [] }
const RUN_BEARING = { policyVersion: 'hiking-2026-10', forecast: RUN, point: POINT, candidates: [] }

type Fields = Record<string, unknown>

function window(start: string, category: string, limitingCondition?: Fields, hours = 2): Fields {
  const end = new Date(Date.parse(start) + hours * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => ({ indicator, category, absences: [] }))
  return { start, end, category, indicators, snowAbsences: [], snowReadings: [], warnings: [], limitingCondition }
}

function limit(indicator: string, category: string): Fields {
  return { indicator, category, pointOrder: 1, instant: '2026-10-21T11:00:00Z', value: 40 }
}

function ready(candidates: Fields[], forecast: Fields = RUN): Fields {
  return { status: 'ready', policyVersion: 'hiking-2026-10', forecast, point: POINT, candidates }
}

function evaluated(evaluation: Fields, durationHours = 2): Response {
  const body = { selected: SELECTED, durationHours, consultedAt: '2026-10-21T09:12:00Z', evaluation }
  return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

function refused(status: number, code: string): Response {
  return new Response(JSON.stringify({ code }), { status, headers: { 'Content-Type': 'application/json' } })
}

let fetchSpy: ReturnType<typeof vi.fn<(request: Request) => Promise<Response>>>
let wrapper: VueWrapper | undefined

beforeEach(() => {
  fetchSpy = vi.fn()
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

function mountConsultation(locale?: Locale): VueWrapper {
  wrapper = mount(LocationConsultation, { attachTo: document.body, props: locale === undefined ? {} : { locale } })
  return wrapper
}

async function confirm(view: VueWrapper, latitude = '42,8806', longitude = '-8,5457') {
  await view.get('#location-latitude').setValue(latitude)
  await view.get('#location-longitude').setValue(longitude)
  await view.get('[data-coordinate-form]').trigger('submit')
  await flushPromises()
}

const status = (view: VueWrapper) => view.get('[data-consultation-status]').text()
const candidateRow = '#candidates-heading ~ [data-candidate-master-detail] ol > li > button'
/** A row's visible summary, excluding any nested condition disclosure. */
const summaryText = (row: Element) => (row.textContent ?? '').trim()
const rows = (view: VueWrapper) => view.findAll(candidateRow).map((row) => summaryText(row.element).replace(/\s+/g, ' '))
/** Every string leaf of a resource tree, keyed by its dotted path. */
function leaves(node: unknown, path = ''): Record<string, string> {
  if (typeof node === 'string') {
    return { [path]: node }
  }
  return Object.assign({}, ...Object.entries(node as object).map(([key, value]) => leaves(value, path === '' ? key : `${path}.${key}`)))
}

const placeholders = (text: string) => [...text.matchAll(/\{(\w+)\}/g)].map((match) => match[1]).sort()
const placeholderShape = (resources: object) => Object.fromEntries(Object.entries(leaves(resources)).map(([path, text]) => [path, placeholders(text)]))

describe('location resources', () => {
  it('give Spanish exactly the Galician keys and interpolation placeholders', () => {
    expect(Object.keys(locationMessages).sort()).toEqual(['de', 'en', 'es', 'fr', 'gl'])
    expect(placeholderShape(locationMessages.es)).toEqual(placeholderShape(locationMessages.gl))
  })

  it('translate every Spanish string rather than repeating the Galician one', () => {
    const spanish = leaves(locationMessages.es)
    const repeated = Object.entries(leaves(locationMessages.gl)).filter(([path, text]) => spanish[path] === text).map(([path]) => path)
    // These phrases are spelled identically in both languages.
    expect(repeated.sort()).toEqual(['consultation.duration.option', 'consultation.heading', 'consultation.refresh', 'consultation.retry'])
  })
})

describe('LocationConsultation locale', () => {
  it.each([
    ['en' as const, 'Check a point', 'Latitude', 'Check this point'],
    ['fr' as const, 'Consulter un point', 'Latitude', 'Consulter ce point'],
    ['de' as const, 'Einen Punkt abfragen', 'Breitengrad', 'Diesen Punkt abfragen'],
  ])('presents its own copy when the locale is %s', (locale, heading, latitude, confirm) => {
    const text = mountConsultation(locale).text()

    expect(text).toContain(heading)
    expect(text).toContain(latitude)
    expect(text).toContain(confirm)
  })

  it.each([
    ['omitted', undefined],
    ['Galician', 'gl' as const],
  ])('presents Galician when the locale is %s', (_, locale) => {
    const view = mountConsultation(locale)

    expect(view.get('h2').text()).toBe('Consultar un punto')
    expect(view.get('label[for="location-latitude"]').text()).toBe('Latitude')
    expect(view.get('[data-coordinate-form] button[type="submit"]').text()).toBe('Consultar o punto')
  })

  it('labels the Spanish fields, hints, durations and confirmation', () => {
    const view = mountConsultation('es')

    expect(view.get('h2').text()).toBe('Consultar un punto')
    expect(view.get('label[for="location-latitude"]').text()).toBe('Latitud')
    expect(view.get('#location-latitude-hint').text()).toBe('Grados decimales WGS 84, por ejemplo 42,8806.')
    expect(view.get('label[for="location-longitude"]').text()).toBe('Longitud')
    expect(view.get('#location-longitude-hint').text()).toBe('Grados decimales WGS 84, por ejemplo -8,5457.')
    expect(view.get('label[for="location-duration"]').text()).toBe('Duración de las ventanas')
    expect(view.findAll('option').map((option) => option.text())).toEqual(['2 horas', '4 horas', '6 horas'])
    expect(view.get('[data-coordinate-form] button[type="submit"]').text()).toBe('Consultar el punto')
    expect(status(view)).toBe('')
  })

  it.each([
    ['', '-8,5457', 'latitude', 'Escribe la latitud.'],
    ['42°52\'', '-8,5457', 'latitude', 'Escribe grados decimales con una coma o un punto, sin grados, minutos ni segundos.'],
    ['91', '-8,5457', 'latitude', 'La latitud debe estar entre -90 y 90.'],
    ['42,8806', '', 'longitude', 'Escribe la longitud.'],
    ['42,8806', '8 W', 'longitude', 'Escribe grados decimales con una coma o un punto, sin grados, minutos ni segundos.'],
    ['42,8806', '-181', 'longitude', 'La longitud debe estar entre -180 y 180.'],
  ])('describes Spanish field error for %j, %j without a request', async (latitude, longitude, axis, message) => {
    const view = mountConsultation('es')

    await confirm(view, latitude, longitude)

    expect(view.get(`#location-${axis}-error`).text()).toBe(message)
    expect(view.get(`#location-${axis}`).attributes('aria-describedby')).toBe(`location-${axis}-hint location-${axis}-error`)
    expect(document.activeElement).toBe(view.get(`#location-${axis}`).element)
    expect(status(view)).toBe('Revisa los campos marcados.')
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it.each([
    ['gl' as const, 2], ['es' as const, 2],
    ['gl' as const, 4], ['es' as const, 4],
    ['gl' as const, 6], ['es' as const, 6],
  ])('sends the same %s body for a %i-hour consultation', async (locale, hours) => {
    fetchSpy.mockResolvedValue(evaluated({ status: 'temporary_failure' }, hours))
    const view = mountConsultation(locale)
    await view.get('#location-duration').setValue(String(hours))

    await confirm(view)

    expect(fetchSpy).toHaveBeenCalledTimes(1)
    expect(await fetchSpy.mock.calls[0]![0].json()).toEqual({ ...SELECTED, durationHours: hours })
  })

  it('announces Spanish loading for the confirmed point without moving focus', async () => {
    fetchSpy.mockImplementation(() => new Promise(() => {}))
    const view = mountConsultation('es')
    const submit = view.get('[data-coordinate-form] button[type="submit"]').element as HTMLButtonElement
    submit.focus()

    await confirm(view)

    expect(status(view)).toBe('Consultando la valoración meteorológica del punto.')
    expect(view.get('[data-confirmed-point]').text()).toBe('Punto consultado: latitud 42,8806, longitud -8,5457')
    expect(document.activeElement).toBe(submit)
  })

  it.each([
    ['no usable run', () => evaluated({ status: 'no_forecast', reason: 'no_usable_run' }), 'Aún no hay predicción para este punto. No podemos valorar los tramos.', false],
    ['no horizon', () => evaluated({ status: 'no_forecast', reason: 'no_horizon', ...RUN_BEARING }), 'La predicción solo cubre horas que ya han pasado. No quedan tramos por valorar.', false],
    ['an insufficient horizon', () => evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...RUN_BEARING }), 'La predicción no alcanza para valorar un tramo completo de 2 horas.', false],
    ['a temporary failure', () => evaluated({ status: 'temporary_failure' }), 'No ha sido posible valorar la predicción en este momento. Inténtalo de nuevo.', true],
    ['a point outside Galicia', () => refused(422, 'outside_galicia'), 'El punto está fuera de Galicia. Sae Fora solo valora puntos situados en Galicia.', false],
    ['unavailable eligibility', () => refused(503, 'eligibility_unavailable'), 'No ha sido posible comprobar si el punto está en Galicia. Inténtalo de nuevo.', true],
    ['a busy service', () => refused(503, 'busy'), 'El servicio está ocupado en este momento. Inténtalo de nuevo en unos segundos.', true],
    ['a rejected request', () => refused(400, 'invalid_request'), 'El servicio no ha aceptado la consulta.', false],
    ['an unexpected response', () => new Response('nope', { status: 500 }), 'No ha sido posible interpretar la respuesta del servicio. Inténtalo de nuevo.', true],
    ['a network error', () => { throw new TypeError('offline') }, 'No ha sido posible conectar con el servicio. Inténtalo de nuevo.', true],
  ])('announces %s in Spanish, without windows', async (_, response, message, retryable) => {
    fetchSpy.mockImplementation(async () => response())
    const view = mountConsultation('es')

    await confirm(view)

    expect(status(view)).toBe(message)
    expect(view.find('ol').exists()).toBe(false)
    expect(view.find('[data-retry]').exists()).toBe(retryable)
    if (retryable) {
      expect(view.get('[data-retry]').text()).toBe('Reintentar')
    }
  })

  it('announces a Spanish timeout and keeps the retry focused while it loads', async () => {
    vi.useFakeTimers()
    fetchSpy.mockImplementation((request) => new Promise((_, reject) => {
      request.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
    }))
    const view = mountConsultation('es')
    await confirm(view)

    await vi.advanceTimersByTimeAsync(10_000)
    expect(status(view)).toBe('El servicio ha tardado demasiado en responder. Inténtalo de nuevo.')
    const retry = view.get('[data-retry]').element as HTMLButtonElement
    retry.focus()
    await view.get('[data-retry]').trigger('click')

    expect(status(view)).toBe('Consultando la valoración meteorológica del punto.')
    expect(document.activeElement).toBe(retry)
    expect(await fetchSpy.mock.calls[1]![0].json()).toEqual({ ...SELECTED, durationHours: 2 })
  })

  it('lists Spanish categories and only the supplied limiters in Europe/Madrid time', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([
      window('2026-10-21T10:00:00Z', 'favorable'),
      window('2026-10-21T11:00:00Z', 'mixed', limit('wind', 'mixed')),
      window('2026-10-21T12:00:00Z', 'unfavorable', limit('precipitation', 'unfavorable')),
      window('2026-10-21T13:00:00Z', 'incomplete'),
      window('2026-10-21T14:00:00Z', 'unfavorable', limit('temperature', 'unfavorable')),
      window('2026-10-21T15:00:00Z', 'mixed', { ...limit('daylight', 'mixed'), sunrise: '2026-10-21T07:05:00Z', sunset: '2026-10-21T17:40:00Z' }),
    ])))
    const view = mountConsultation('es')

    await confirm(view)

    expect(status(view)).toBe('Valoración cargada: 6 ventanas candidatas en total.')
    expect(view.get('#candidates-heading').text()).toBe('Tramos del día 2 h')
    expect(rows(view)).toEqual([
      '12:00–14:00 Favorable',
      '13:00–15:00 Mixta Factor limitante: viento',
      '14:00–16:00 Desfavorable Factor limitante: precipitación',
      '15:00–17:00 Valoración incompleta',
      '16:00–18:00 Desfavorable Factor limitante: temperatura',
      '17:00–19:00 Mixta Factor limitante: luz diurna',
    ])
  })

  it('announces one Spanish candidate in the singular', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([window('2026-10-21T10:00:00Z', 'favorable')])))
    const view = mountConsultation('es')

    await confirm(view)

    expect(status(view)).toBe('Valoración cargada: 1 ventana candidata en total.')
  })

  it('explains in Spanish that no candidate is favourable while listing them all', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([
      window('2026-10-21T10:00:00Z', 'unfavorable', limit('wind', 'unfavorable')),
      window('2026-10-21T11:00:00Z', 'incomplete'),
    ])))
    const view = mountConsultation('es')

    await confirm(view)

    expect(status(view)).toBe('No hay tramos favorables. Elige un día para ver la valoración de cada tramo.')
    expect(rows(view)).toHaveLength(2)
  })

  it('shows the Spanish consultation time, literal run identity, age and stale-run notice', async () => {
    const run = { ...RUN, warnings: [{ code: 'stale_run', ageSeconds: 40_320 }] }
    fetchSpy.mockResolvedValue(evaluated(ready([window('2026-10-21T10:00:00Z', 'favorable')], run)))
    const view = mountConsultation('es')

    await confirm(view)

    const context = view.get('[data-consultation-context]').text()
    expect(context).toContain('Consulta realizada el miércoles, 21/10/2026, 11:12 (UTC+02:00).')
    expect(context).toContain('Predicción WRF 1km de la ejecución del miércoles, 21/10/2026, 02:00 (UTC+02:00), con 11 h de antigüedad.')
    expect(context).toContain('Esta ejecución es antigua: debería existir una más reciente.')
  })

  it('names Spanish weekdays across midnight and tells repeated autumn wall times apart by offset', async () => {
    fetchSpy.mockResolvedValue(evaluated(ready([
      window('2026-10-24T21:00:00Z', 'favorable'),
      window('2026-10-25T00:00:00Z', 'favorable'),
      window('2026-10-25T01:00:00Z', 'favorable'),
    ])))
    const view = mountConsultation('es')

    await confirm(view)

    expect(rows(view)).toEqual(['23:00–01:00 (día siguiente) Favorable'])
    await view.get('#location-day button[data-day-date="2026-10-25"]').trigger('click')
    expect(rows(view)).toEqual([
      '02:00 (UTC+02:00)–03:00 (UTC+01:00) Favorable',
      '02:00 (UTC+01:00)–04:00 (UTC+01:00) Favorable',
    ])
  })

  it.each([4, 6])('presents a Spanish %i-hour heading and horizon text', async (hours) => {
    fetchSpy.mockResolvedValueOnce(evaluated(ready([window('2026-10-21T10:00:00Z', 'favorable', undefined, hours)]), hours))
    fetchSpy.mockResolvedValueOnce(evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...RUN_BEARING }, hours))
    const view = mountConsultation('es')
    await view.get('#location-duration').setValue(String(hours))

    await confirm(view)
    expect(view.get('#candidates-heading').text()).toBe(`Tramos del día ${hours} h`)
    await confirm(view)

    expect(status(view)).toBe(`La predicción no alcanza para valorar un tramo completo de ${hours} horas.`)
  })
})

describe('Spanish location entry', () => {
  let heads: Fields[]
  let route: { path: string, fullPath: string, query: Record<string, string>, hash: string }

  const runtimeConfig = { public: { routeMapStyleUrl: 'https://map-style.example/location.json' } }

  // Pages rely on Nuxt auto-imports, which plain Vitest does not inject.
  beforeEach(() => {
    heads = []
    route = reactive({ path: '/es/localizaciones/', fullPath: '/es/localizaciones/', query: {}, hash: '' })
    vi.stubGlobal('useHead', (input: Fields) => {
      heads.push(input)
    })
    vi.stubGlobal('useRoute', () => route)
    vi.stubGlobal('useRuntimeConfig', () => runtimeConfig)
  })

  // Prerendered HTML: ClientOnly renders nothing before hydration.
  const mountEntry = () => mount(SpanishLocationEntryPage, { global: { stubs: { ClientOnly: true } } })
  const hydrated = { template: '<div><slot /></div>' }

  it('declares Spanish, its canonical URL, per-locale and x-default alternates, a description and a same-origin referrer', () => {
    mountEntry()

    expect(heads).toHaveLength(1)
    const head = heads[0]!
    expect(head.title).toBe('Localizaciones · Sae Fora')
    expect(head.htmlAttrs).toEqual({ lang: 'es' })
    expect(head.link).toEqual([
      { rel: 'canonical', href: 'https://saefora.com/es/localizaciones/' },
      { rel: 'alternate', hreflang: 'gl', href: 'https://saefora.com/localizacions/' },
      { rel: 'alternate', hreflang: 'es', href: 'https://saefora.com/es/localizaciones/' },
      { rel: 'alternate', hreflang: 'en', href: 'https://saefora.com/en/locations/' },
      { rel: 'alternate', hreflang: 'fr', href: 'https://saefora.com/fr/lieux/' },
      { rel: 'alternate', hreflang: 'de', href: 'https://saefora.com/de/orte/' },
      { rel: 'alternate', hreflang: 'x-default', href: 'https://saefora.com/localizacions/' },
    ])
    expect(head.meta).toContainEqual({ name: 'referrer', content: 'same-origin' })
    expect(head.meta).toContainEqual({
      name: 'description',
      content: 'Valoración de las condiciones para el senderismo en un punto de Galicia, en ventanas de dos, cuatro o seis horas con la predicción meteorológica.',
    })
    expect(head.meta).toContainEqual({ property: 'og:locale', content: 'es_ES' })
  })

  it('leaves the section navigation to the app', () => {
    const page = mountEntry()

    expect(page.find('nav').exists()).toBe(false)
    expect(page.findAll('a')).toHaveLength(0)
  })

  it('explains the one-point interpretation, its limitations and the methodology in Spanish', () => {
    const page = mountEntry()

    expect(page.findAll('h1').map((heading) => heading.text())).toEqual(['Consultar el tiempo en una localización'])
    const main = page.get('main').text()
    expect(main).toContain('Elige un punto de Galicia para consultar las condiciones para el senderismo')
    expect(main).toContain('La predicción es una estimación con incertidumbre, no una observación.')
    expect(main).toContain('no garantiza el tiempo futuro ni certifica que la actividad sea segura ni que el lugar sea practicable')
    expect(main).toContain('No se compara la cota de nieve con la altitud del punto. Que no haya aviso de nieve no significa que no haya nieve.')
    const methodology = page.get('section[aria-labelledby="methodology-heading"]')
    expect(methodology.get('h2#methodology-heading').text()).toBe('Cómo valoramos las condiciones')
    expect(methodology.text()).toContain('precipitación, viento, temperatura y luz diurna')
    expect(methodology.text()).toContain('La condición menos favorable determina la categoría')
  })

  it('explains without scripting and offers no consultation control or request before hydration', () => {
    const page = mountEntry()

    expect(page.get('noscript').text()).toBe('La consulta de una localización necesita JavaScript. Esta página explica igualmente cómo se valoran las condiciones.')
    expect(page.findAll('form, input, select, textarea, button')).toHaveLength(0)
    // The header and footer belong to the layout's site chrome, checked below.
    expect(page.findAll('header, main, footer').map((landmark) => landmark.element.tagName)).toEqual(['MAIN'])
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('mounts the Spanish consultation after hydration without requesting a forecast', () => {
    wrapper = mount(SpanishLocationEntryPage, { global: { stubs: { ClientOnly: hydrated } } })

    const form = wrapper.get('main [data-coordinate-form]')
    expect(form.get('label[for="location-latitude"]').text()).toBe('Latitud')
    expect(form.get('button[type="submit"]').text()).toBe('Consultar el punto')
    expect(fetchSpy).not.toHaveBeenCalled()
  })
  describe('composed by the app', () => {
    const locationsCurrent = expectedSectionLinks('es', 'locations')

    const visit = (path: string, extra: Partial<typeof route> = {}) => Object.assign(route, { path, fullPath: path, query: {}, hash: '' }, extra)
    const mountComposed = (clientOnly: object | boolean = true) => mount(App, { global: { stubs: { ...layoutStubs, NuxtPage: SpanishLocationEntryPage, ClientOnly: clientOnly } } })
    const links = (view: VueWrapper) => navigationLinks(view, navigationLabels.es.sections)

    it.each([
      ['before hydration', true],
      ['after hydration', hydrated],
    ])('renders the Spanish site navigations %s around the page landmark', (_, clientOnly) => {
      const view = mountComposed(clientOnly)

      expect(view.findAll('nav')).toHaveLength(2)
      expect(links(view)).toEqual(locationsCurrent)
      expect(navigationLinks(view, navigationLabels.es.service)).toEqual(expectedServiceLinks('es'))
      expect(view.findAll('header, main, footer').map((landmark) => landmark.element.tagName)).toEqual(['HEADER', 'MAIN', 'FOOTER'])
      expect(view.get('header .site-brand').text()).toBe('Sae Fora')
    })

    it('recognizes the entry without its trailing slash and ignores query, hash and coordinates', () => {
      visit('/es/localizaciones', { fullPath: '/es/localizaciones?lat=42.88&lon=-8.54#resultado', query: { lat: '42.88', lon: '-8.54' }, hash: '#resultado' })

      expect(links(mountComposed(hydrated))).toEqual(locationsCurrent)
    })

    it.each([
      '/es/localizacionesx/',
      '/es/localizaciones//',
      '/es/localizaciones/extra/',
      '/localizaciones/',
      '/es/es/localizaciones/',
    ])('marks no section as current on the lookalike %s', (path) => {
      visit(path)

      expect(mountComposed().find('nav [aria-current]').exists()).toBe(false)
    })

    it('follows navigation to the Spanish routes and back without remounting the consultation', async () => {
      const view = mountComposed(hydrated)
      const form = view.get('main [data-coordinate-form]').element

      visit('/es/rutas/')
      await nextTick()
      expect(links(view)).toEqual(expectedSectionLinks('es', 'routes'))

      visit('/es/localizaciones/')
      await nextTick()
      expect(links(view)).toEqual(locationsCurrent)
      expect(view.get('main [data-coordinate-form]').element).toBe(form)
      expect(fetchSpy).not.toHaveBeenCalled()
    })

    it('renders the working Spanish navigation in server output for visitors without scripting', async () => {
      const app = createSSRApp(App)
      app.component('NuxtLayout', DefaultLayout)
      app.component('NuxtPage', SpanishLocationEntryPage)
      app.component('ClientOnly', { render: () => null })

      const html = await renderToString(app)

      expect(html.match(/<nav\b/g)).toHaveLength(2)
      expect(html).toContain('<nav aria-label="Secciones"><ul>'
        + '<li><a href="/es/rutas/">Rutas</a></li>'
        + '<li><a href="/es/localizaciones/" aria-current="page">Localizaciones</a></li>'
        + '<li><a href="/es/observaciones/">Observaciones</a></li></ul></nav>'
        + '<div class="site-header-controls"><details class="language-switch"><summary>'
        + '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M12 2a10 10 0 1 0 0 20 10 10 0 1 0 0-20M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20M2 12h20"></path></svg>'
        + '<span class="visually-hidden">Idioma: </span><span>ES</span>'
        + '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false" class="language-switch-chevron"><path d="m6 9 6 6 6-6"></path></svg>'
        + '</summary><ul><!--[--><li><a href="/localizacions/" hreflang="gl" lang="gl">Galego</a></li><li><strong lang="es" aria-current="true">Español</strong></li><li><a href="/en/locations/" hreflang="en" lang="en">English</a></li><li><a href="/fr/lieux/" hreflang="fr" lang="fr">Français</a></li><li><a href="/de/orte/" hreflang="de" lang="de">Deutsch</a></li><!--]--></ul></details><span class="site-header-theme-placeholder" aria-hidden="true"></span></div></header><!--[--><main id="main-content">')
    })
  })
})
