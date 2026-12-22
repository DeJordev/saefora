import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp, defineComponent, h, nextTick, onMounted, reactive } from 'vue'
import { renderToString } from 'vue/server-renderer'

import App from '../app/app.vue'
import DefaultLayout from '../app/layouts/default.vue'
import SpanishLocationEntryPage from '../app/pages/es/localizaciones/index.vue'
import GalicianLocationEntryPage from '../app/pages/localizacions/index.vue'
import {
  expectedSectionLinks,
  expectedServiceLinks,
  layoutStubs,
  navigationLabels,
  navigationLinks,
} from './support/site-chrome'

const ROUTE_ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'
const SHELL_ID = '00000000-0000-0000-0000-000000000000'

let route: { path: string, fullPath: string, query: Record<string, string>, hash: string }
let pageMounts: number
let fetchSpy: ReturnType<typeof vi.fn>

const runtimeConfig = { public: { routeMapStyleUrl: 'https://map-style.example/location.json' } }

// app.vue and the layout rely on Nuxt auto-imports, which plain Vitest does not inject.
beforeEach(() => {
  route = reactive({ path: '/', fullPath: '/', query: {}, hash: '' })
  pageMounts = 0
  fetchSpy = vi.fn()
  vi.stubGlobal('useRoute', () => route)
  vi.stubGlobal('useHead', () => {})
  vi.stubGlobal('useRuntimeConfig', () => runtimeConfig)
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

// A page with its main landmark that counts mounts, standing in for NuxtPage.
const LandmarkPage = defineComponent({
  setup() {
    onMounted(() => {
      pageMounts += 1
    })
    return () => h('main', { id: 'main-content' }, [h('p', { id: 'page-content' }, 'Page content'), h('a', { href: '/rutas/?bbox=1,2,3,4' }, 'Volver')])
  },
})

function visit(path: string, extra: Partial<typeof route> = {}) {
  Object.assign(route, { path, fullPath: path, query: {}, hash: '' }, extra)
}

function mountApp(page: object = LandmarkPage): VueWrapper {
  return mount(App, { global: { stubs: { ...layoutStubs, NuxtPage: page, ClientOnly: true } } })
}

const sections = (wrapper: VueWrapper, locale: 'gl' | 'es') => navigationLinks(wrapper, navigationLabels[locale].sections)
const service = (wrapper: VueWrapper, locale: 'gl' | 'es') => navigationLinks(wrapper, navigationLabels[locale].service)

describe('route experience navigation', () => {
  it.each([
    ['/rutas/', 'gl', 'page'],
    ['/rutas', 'gl', 'page'],
    [`/rutas/${ROUTE_ID}/`, 'gl', 'location'],
    [`/rutas/${ROUTE_ID}`, 'gl', 'location'],
    [`/rutas/${SHELL_ID}/`, 'gl', 'location'],
    ['/es/rutas/', 'es', 'page'],
    ['/es/rutas', 'es', 'page'],
    [`/es/rutas/${ROUTE_ID}/`, 'es', 'location'],
    [`/es/rutas/${SHELL_ID}/`, 'es', 'location'],
  ] as const)('navigates from %s in its locale, marking Routes as current', (path, locale, position) => {
    visit(path)
    const wrapper = mountApp()

    expect(wrapper.findAll('nav')).toHaveLength(2)
    expect(sections(wrapper, locale)).toEqual(expectedSectionLinks(locale, 'routes', position))
    expect(service(wrapper, locale)).toEqual(expectedServiceLinks(locale))
    expect(wrapper.findAll('nav [aria-current]')).toHaveLength(1)
  })

  it.each([
    ['/', 'gl'],
    ['/es/', 'es'],
    ['/es', 'es'],
    ['/rutasx/', 'gl'],
    ['/rutas-galicia/', 'gl'],
    ['/es/rutasx/', 'es'],
    ['/gl/rutas/', 'gl'],
    ['/es/es/rutas/', 'es'],
    ['/rutas//', 'gl'],
    [`/rutas/${ROUTE_ID}/extra/`, 'gl'],
    [`/es/rutas/${ROUTE_ID}/extra/`, 'es'],
    ['/pagina-inexistente/', 'gl'],
  ] as const)('marks no section as current on %s', (path, locale) => {
    visit(path)
    const wrapper = mountApp()

    expect(sections(wrapper, locale)).toEqual(expectedSectionLinks(locale))
    expect(service(wrapper, locale)).toEqual(expectedServiceLinks(locale))
    expect(wrapper.find('nav [aria-current]').exists()).toBe(false)
    expect(wrapper.find('#page-content').exists()).toBe(true)
  })

  it('links to section entries without copying query, hash or detail identity', () => {
    visit(`/rutas/${ROUTE_ID}/`, {
      fullPath: `/rutas/${ROUTE_ID}/?bbox=1,2,3,4&maxDurationMinutes=240#mapa`,
      query: { bbox: '1,2,3,4', maxDurationMinutes: '240' },
      hash: '#mapa',
    })
    const wrapper = mountApp()

    expect(sections(wrapper, 'gl')).toEqual(expectedSectionLinks('gl', 'routes', 'location'))
    expect(service(wrapper, 'gl')).toEqual(expectedServiceLinks('gl'))
  })

  it('surrounds one main landmark with the header and footer and preserves the page content', () => {
    visit(`/es/rutas/${ROUTE_ID}/`)
    const wrapper = mountApp()

    expect(wrapper.findAll('header, main, footer').map((landmark) => landmark.element.tagName)).toEqual(['HEADER', 'MAIN', 'FOOTER'])
    expect(wrapper.find('header nav').exists()).toBe(true)
    expect(wrapper.find('footer nav').exists()).toBe(true)
    expect(wrapper.find('main nav').exists()).toBe(false)
    expect(wrapper.get('main a').attributes('href')).toBe('/rutas/?bbox=1,2,3,4')
    expect(wrapper.get('#page-content').text()).toBe('Page content')
  })

  it('follows in-place path and locale changes without remounting the page', async () => {
    visit('/rutas/')
    const wrapper = mountApp()
    expect(sections(wrapper, 'gl')).toEqual(expectedSectionLinks('gl', 'routes'))

    visit(`/es/rutas/${ROUTE_ID}/`)
    await nextTick()
    expect(sections(wrapper, 'es')).toEqual(expectedSectionLinks('es', 'routes', 'location'))

    visit('/es/')
    await nextTick()
    expect(wrapper.find('nav [aria-current]').exists()).toBe(false)

    visit(`/rutas/${ROUTE_ID}/`)
    await nextTick()
    expect(sections(wrapper, 'gl')).toEqual(expectedSectionLinks('gl', 'routes', 'location'))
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
    app.component('NuxtLayout', DefaultLayout)
    app.component('NuxtPage', LandmarkPage)

    const html = await renderToString(app)

    expect(html).toContain('<header class="site-header"><a class="site-brand" href="/es/">'
      + '<svg viewBox="0 0 24 24" width="24" height="24" fill="none" aria-hidden="true" focusable="false" class="site-brand-mark"><circle cx="17" cy="6.8" r="2.2" class="site-brand-mark-sun"></circle><path d="M2.5 15.8 9.2 6.2 13.5 13 16.3 11.2 21.5 15.8Z" fill="currentColor"></path><line x1="2.5" y1="19.2" x2="21.5" y2="19.2" stroke-width="2.2" stroke-linecap="round" class="site-brand-mark-horizon"></line></svg>'
      + '<span>Sae Fora</span></a>'
      + '<nav aria-label="Secciones"><ul>'
      + '<li><a href="/es/rutas/" aria-current="page">Rutas</a></li>'
      + '<li><a href="/es/localizaciones/">Localizaciones</a></li>'
      + '<li><a href="/es/observaciones/">Observaciones</a></li></ul></nav>'
      + '<div class="site-header-controls"><details class="language-switch"><summary>'
      + '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M12 2a10 10 0 1 0 0 20 10 10 0 1 0 0-20M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20M2 12h20"></path></svg>'
      + '<span class="visually-hidden">Idioma: </span><span>ES</span>'
      + '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false" class="language-switch-chevron"><path d="m6 9 6 6 6-6"></path></svg>'
      + '</summary><ul><!--[--><li><a href="/rutas/" hreflang="gl" lang="gl">Galego</a></li><li><strong lang="es" aria-current="true">Español</strong></li><li><a href="/en/routes/" hreflang="en" lang="en">English</a></li><li><a href="/fr/itineraires/" hreflang="fr" lang="fr">Français</a></li><li><a href="/de/routen/" hreflang="de" lang="de">Deutsch</a></li><!--]--></ul></details>'
      + '<span class="site-header-theme-placeholder" aria-hidden="true"></span></div></header>')
    expect(html).toContain('<footer class="site-footer"><nav aria-label="Sobre el servicio"><ul>'
      + '<li><a href="/es/metodologia/">Metodología</a></li>'
      + '<li><a href="/es/fuentes-y-licencias/">Fuentes y licencias</a></li>'
      + '<li><a href="/es/privacidad-y-condiciones/">Privacidad y condiciones</a></li>'
      + '<li><a href="/es/estado-del-servicio/">Estado del servicio</a></li></ul></nav>'
      + '<div class="site-footer-meta"><p class="site-attribution"><a href="/es/fuentes-y-licencias/">Predicción: MeteoSIX (MeteoGalicia) · Observaciones: MeteoGalicia · Cartografía: IGN</a></p>'
      + '<p class="site-footer-brand">Sae Fora</p></div></footer>')
    expect(html).not.toMatch(/<button\b/)
  })

  it('mounts the theme toggle and accessible mobile navigation drawer after hydration', async () => {
    visit('/rutas/')
    const wrapper = mount(App, { attachTo: document.body, global: { stubs: { ...layoutStubs, NuxtPage: LandmarkPage, ClientOnly: true } } })
    try {
      await nextTick()
      const toggle = wrapper.get('header button[data-theme-preference]')
      expect(toggle.attributes('aria-label')).toContain('Tema:')

      const trigger = wrapper.get('header button.site-header-menu-trigger')
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()

      await trigger.trigger('click')
      const dialog = document.body.querySelector('[role="dialog"]')
      expect(dialog).not.toBeNull()
      const drawerLinks = [...dialog!.querySelectorAll('.site-drawer-links a')]
      expect(drawerLinks.map((link) => [link.textContent, link.getAttribute('href'), link.getAttribute('aria-current')])).toEqual([
        ['Rutas', '/rutas/', 'page'],
        ['Localizacións', '/localizacions/', null],
        ['Observacións', '/observacions/', null],
      ])
      expect(wrapper.findAll('nav')).toHaveLength(2)

      dialog!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await flushPromises()
      await nextTick()
      expect(document.body.querySelector('[role="dialog"]')?.getAttribute('data-state')).not.toBe('open')
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    } finally {
      wrapper.unmount()
    }
  })
})

describe('editorial navigation', () => {
  it.each([
    ['/metodoloxia/', 'gl', 'methodology'],
    ['/fontes-e-licenzas/', 'gl', 'sources'],
    ['/privacidade-e-condicions/', 'gl', 'privacy'],
    ['/estado-do-servizo/', 'gl', 'status'],
    ['/es/estado-del-servicio/', 'es', 'status'],
    ['/es/metodologia/', 'es', 'methodology'],
    ['/es/fuentes-y-licencias/', 'es', 'sources'],
    ['/es/privacidad-y-condiciones/', 'es', 'privacy'],
  ] as const)('marks %s as the current page in the footer', (path, locale, current) => {
    visit(path)
    const wrapper = mountApp()

    expect(service(wrapper, locale)).toEqual(expectedServiceLinks(locale, current))
    expect(sections(wrapper, locale)).toEqual(expectedSectionLinks(locale))
    expect(wrapper.findAll('nav [aria-current]')).toHaveLength(1)
    expect(wrapper.get('nav [aria-current="page"]').attributes('href')).toBe(path)
  })

  it.each([
    ['/observacions/', 'gl'],
    ['/es/observaciones/', 'es'],
  ] as const)('marks the observation archive %s as current in the banner', (path, locale) => {
    visit(path)

    expect(sections(mountApp(), locale)).toEqual(expectedSectionLinks(locale, 'observations'))
  })

  it('links the attribution line to the sources and licences page', () => {
    visit('/localizacions/')
    const attribution = mountApp().get('footer .site-attribution a')

    expect(attribution.text()).toBe('Predición: MeteoSIX (MeteoGalicia) · Observacións: MeteoGalicia · Cartografía: IGN')
    expect(attribution.attributes('href')).toBe('/fontes-e-licenzas/')
  })

  it.each([
    ['/metodoloxia/', '/'],
    ['/es/rutas/', '/es/'],
  ])('links the brand on %s to its home page', (path, home) => {
    visit(path)

    expect(mountApp().get('header .site-brand').attributes('href')).toBe(home)
  })
})

describe('pages around the route experience', () => {
  it('composes the Galician location entry between the header and footer', () => {
    visit('/localizacions/')
    const wrapper = mountApp(GalicianLocationEntryPage)

    expect(wrapper.findAll('nav')).toHaveLength(2)
    expect(sections(wrapper, 'gl')).toEqual(expectedSectionLinks('gl', 'locations'))
    expect(wrapper.find('main nav').exists()).toBe(false)
  })

  it('gives the Spanish location entry only the shared navigations', () => {
    visit('/es/localizaciones/')
    const wrapper = mountApp(SpanishLocationEntryPage)

    expect(wrapper.findAll('nav')).toHaveLength(2)
    expect(sections(wrapper, 'es')).toEqual(expectedSectionLinks('es', 'locations'))
    expect(wrapper.find('main nav').exists()).toBe(false)
  })
})
