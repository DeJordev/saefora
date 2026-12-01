import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp, defineComponent, h, nextTick, onMounted, reactive } from 'vue'
import { renderToString } from 'vue/server-renderer'

import App from '../app/app.vue'
import GalicianEntryPage from '../app/pages/index.vue'
import SpanishEntryPage from '../app/pages/es/index.vue'
import SpanishLocationEntryPage from '../app/pages/es/localizaciones/index.vue'
import GalicianLocationEntryPage from '../app/pages/localizacions/index.vue'

const ROUTE_ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'
const SHELL_ID = '00000000-0000-0000-0000-000000000000'

type NavigationLink = { text: string, href: string | undefined, current: string | undefined }

let route: { path: string, fullPath: string, query: Record<string, string>, hash: string }
let pageMounts: number
let fetchSpy: ReturnType<typeof vi.fn>
let navigateTo: ReturnType<typeof vi.fn>

const runtimeConfig = { public: { routeMapStyleUrl: 'https://map-style.example/location.json' } }

// app.vue relies on Nuxt auto-imports, which plain Vitest does not inject.
beforeEach(() => {
  route = reactive({ path: '/', fullPath: '/', query: {}, hash: '' })
  pageMounts = 0
  fetchSpy = vi.fn()
  navigateTo = vi.fn()
  vi.stubGlobal('useRoute', () => route)
  vi.stubGlobal('useHead', () => {})
  vi.stubGlobal('navigateTo', navigateTo)
  vi.stubGlobal('useRuntimeConfig', () => runtimeConfig)
  vi.stubGlobal('onMounted', onMounted)
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

// A page with its own landmarks that counts mounts, standing in for NuxtPage.
const LandmarkPage = defineComponent({
  setup() {
    onMounted(() => {
      pageMounts += 1
    })
    return () => [
      h('header', 'Sae Fora'),
      h('main', [h('p', { id: 'page-content' }, 'Page content'), h('a', { href: '/rutas/?bbox=1,2,3,4' }, 'Volver')]),
      h('footer'),
    ]
  },
})

function visit(path: string, extra: Partial<typeof route> = {}) {
  Object.assign(route, { path, fullPath: path, query: {}, hash: '' }, extra)
}

function mountApp(page: object = LandmarkPage): VueWrapper {
  return mount(App, { global: { stubs: { NuxtPage: page, ClientOnly: true } } })
}

function navigationLinks(wrapper: VueWrapper): NavigationLink[] {
  return wrapper.get('nav').findAll('a').map((link) => ({
    text: link.text(),
    href: link.attributes('href'),
    current: link.attributes('aria-current'),
  }))
}

const galician = (current: string): NavigationLink[] => [
  { text: 'Rutas', href: '/rutas/', current },
  { text: 'Localizacións', href: '/localizacions/', current: undefined },
  { text: 'Metodoloxía', href: '/metodoloxia/', current: undefined },
  { text: 'Fontes e licenzas', href: '/fontes-e-licenzas/', current: undefined },
  { text: 'Privacidade e condicións', href: '/privacidade-e-condicions/', current: undefined },
  { text: 'Estado do servizo', href: '/estado-do-servizo/', current: undefined },
]

const spanish = (current: string): NavigationLink[] => [
  { text: 'Rutas', href: '/es/rutas/', current },
  { text: 'Localizaciones', href: '/es/localizaciones/', current: undefined },
  { text: 'Metodología', href: '/es/metodologia/', current: undefined },
  { text: 'Fuentes y licencias', href: '/es/fuentes-y-licencias/', current: undefined },
  { text: 'Privacidad y condiciones', href: '/es/privacidad-y-condiciones/', current: undefined },
  { text: 'Estado del servicio', href: '/es/estado-del-servicio/', current: undefined },
]

describe('route experience navigation', () => {
  it.each([
    ['/rutas/', 'Seccións', galician('page')],
    ['/rutas', 'Seccións', galician('page')],
    [`/rutas/${ROUTE_ID}/`, 'Seccións', galician('location')],
    [`/rutas/${ROUTE_ID}`, 'Seccións', galician('location')],
    [`/rutas/${SHELL_ID}/`, 'Seccións', galician('location')],
    ['/es/rutas/', 'Secciones', spanish('page')],
    ['/es/rutas', 'Secciones', spanish('page')],
    [`/es/rutas/${ROUTE_ID}/`, 'Secciones', spanish('location')],
    [`/es/rutas/${SHELL_ID}/`, 'Secciones', spanish('location')],
  ])('navigates from %s in its locale, marking Routes as current', (path, label, links) => {
    visit(path)
    const wrapper = mountApp()

    expect(wrapper.findAll('nav')).toHaveLength(1)
    expect(wrapper.get('nav').attributes('aria-label')).toBe(label)
    expect(navigationLinks(wrapper)).toEqual(links)
    expect(wrapper.findAll('nav [aria-current]')).toHaveLength(1)
  })

  it.each([
    '/',
    '/es/',
    '/es',
    '/rutasx/',
    '/rutas-galicia/',
    '/es/rutasx/',
    '/gl/rutas/',
    '/es/es/rutas/',
    '/rutas//',
    `/rutas/${ROUTE_ID}/extra/`,
    `/es/rutas/${ROUTE_ID}/extra/`,
    '/pagina-inexistente/',
  ])('adds no navigation on %s', (path) => {
    visit(path)
    const wrapper = mountApp()

    expect(wrapper.find('nav').exists()).toBe(false)
    expect(wrapper.find('#page-content').exists()).toBe(true)
  })

  it('links to experience entries without copying query, hash or detail identity', () => {
    visit(`/rutas/${ROUTE_ID}/`, {
      fullPath: `/rutas/${ROUTE_ID}/?bbox=1,2,3,4&maxDurationMinutes=240#mapa`,
      query: { bbox: '1,2,3,4', maxDurationMinutes: '240' },
      hash: '#mapa',
    })
    const wrapper = mountApp()

    expect(navigationLinks(wrapper)).toEqual(galician('location'))
  })

  it('keeps one set of page landmarks after the navigation and preserves the page content', () => {
    visit(`/es/rutas/${ROUTE_ID}/`)
    const wrapper = mountApp()

    expect(wrapper.findAll('header')).toHaveLength(1)
    expect(wrapper.findAll('main')).toHaveLength(1)
    expect(wrapper.findAll('footer')).toHaveLength(1)
    expect(wrapper.find('header nav').exists()).toBe(false)
    expect(wrapper.find('main nav').exists()).toBe(false)
    expect(wrapper.get('nav').element.nextElementSibling?.tagName).toBe('HEADER')
    expect(wrapper.get('main a').attributes('href')).toBe('/rutas/?bbox=1,2,3,4')
    expect(wrapper.get('#page-content').text()).toBe('Page content')
  })

  it('follows in-place path and locale changes without remounting the page', async () => {
    visit('/rutas/')
    const wrapper = mountApp()
    expect(navigationLinks(wrapper)).toEqual(galician('page'))

    visit(`/es/rutas/${ROUTE_ID}/`)
    await nextTick()
    expect(navigationLinks(wrapper)).toEqual(spanish('location'))

    visit('/es/')
    await nextTick()
    expect(wrapper.find('nav').exists()).toBe(false)

    visit(`/rutas/${ROUTE_ID}/`)
    await nextTick()
    expect(navigationLinks(wrapper)).toEqual(galician('location'))
    expect(pageMounts).toBe(1)
  })

  it('makes no requests', () => {
    visit('/rutas/')
    mountApp()

    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('renders working links in server output for visitors without scripting', async () => {
    visit('/es/rutas/')
    const app = createSSRApp(App)
    app.component('NuxtPage', LandmarkPage)

    const html = await renderToString(app)

    expect(html).toContain('<nav aria-label="Secciones"><ul>'
      + '<li><a href="/es/rutas/" aria-current="page">Rutas</a></li>'
      + '<li><a href="/es/localizaciones/">Localizaciones</a></li>'
      + '<li><a href="/es/metodologia/">Metodología</a></li>'
      + '<li><a href="/es/fuentes-y-licencias/">Fuentes y licencias</a></li>'
      + '<li><a href="/es/privacidad-y-condiciones/">Privacidad y condiciones</a></li><li><a href="/es/estado-del-servicio/">Estado del servicio</a></li></ul></nav>')
  })
})

describe('editorial navigation', () => {
  it.each([
    ['/metodoloxia/', 'Metodoloxía'],
    ['/fontes-e-licenzas/', 'Fontes e licenzas'],
    ['/privacidade-e-condicions/', 'Privacidade e condicións'],
    ['/estado-do-servizo/', 'Estado do servizo'],
    ['/es/estado-del-servicio/', 'Estado del servicio'],
    ['/es/metodologia/', 'Metodología'],
    ['/es/fuentes-y-licencias/', 'Fuentes y licencias'],
    ['/es/privacidad-y-condiciones/', 'Privacidad y condiciones'],
  ])('marks %s as the current page', (path, text) => {
    visit(path)
    const wrapper = mountApp()

    expect(wrapper.findAll('nav [aria-current]')).toHaveLength(1)
    expect(wrapper.get('nav [aria-current="page"]').text()).toBe(text)
    expect(wrapper.get('nav [aria-current="page"]').attributes('href')).toBe(path)
  })
})

describe('pages around the route experience', () => {
  it.each([
    ['/', GalicianEntryPage, '/rutas/'],
    ['/es/', SpanishEntryPage, '/es/rutas/'],
  ])('keeps the %s home without navigation, replacing it with its catalogue', async (path, page, catalogue) => {
    visit(path)
    const wrapper = mountApp(page)
    await nextTick()

    expect(wrapper.find('nav').exists()).toBe(false)
    expect(wrapper.get('main a').attributes('href')).toBe(catalogue)
    expect(navigateTo).toHaveBeenCalledExactlyOnceWith(catalogue, { replace: true })
  })

  it('composes the Galician location entry navigation before its landmarks', () => {
    visit('/localizacions/')
    const wrapper = mountApp(GalicianLocationEntryPage)

    expect(wrapper.findAll('nav')).toHaveLength(1)
    expect(wrapper.get('nav').attributes('aria-label')).toBe('Seccións')
    expect(wrapper.find('header nav').exists()).toBe(false)
  })

  it('gives the Spanish location entry only the shared navigation', () => {
    visit('/es/localizaciones/')
    const wrapper = mountApp(SpanishLocationEntryPage)

    expect(wrapper.findAll('nav')).toHaveLength(1)
    expect(wrapper.get('nav').attributes('aria-label')).toBe('Secciones')
    expect(wrapper.find('header nav').exists()).toBe(false)
  })
})
