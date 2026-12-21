import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp, nextTick, reactive } from 'vue'
import { renderToString } from 'vue/server-renderer'

import App from '../app/app.vue'
import DefaultLayout from '../app/layouts/default.vue'
import GalicianLocationEntryPage from '../app/pages/localizacions/index.vue'
import { expectedSectionLinks, expectedServiceLinks, layoutStubs, navigationLabels, navigationLinks as linksOf } from './support/site-chrome'

type HeadInput = {
  title?: string
  htmlAttrs?: Record<string, string>
  link?: Array<Record<string, string>>
  meta?: Array<Record<string, string>>
}

let heads: HeadInput[]
let fetchSpy: ReturnType<typeof vi.fn>
let route: { path: string, fullPath: string, query: Record<string, string>, hash: string }

const runtimeConfig = { public: { routeMapStyleUrl: 'https://map-style.example/location.json' } }

// Pages rely on Nuxt auto-imports, which plain Vitest does not inject.
beforeEach(() => {
  heads = []
  fetchSpy = vi.fn()
  route = reactive({ path: '/localizacions/', fullPath: '/localizacions/', query: {}, hash: '' })
  vi.stubGlobal('useHead', (input: HeadInput) => {
    heads.push(input)
  })
  vi.stubGlobal('useRoute', () => route)
  vi.stubGlobal('useRuntimeConfig', () => runtimeConfig)
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

// Prerendered HTML: ClientOnly renders nothing before hydration.
function mountEntry() {
  return mount(GalicianLocationEntryPage, { global: { stubs: { ClientOnly: true } } })
}

const hydratedClientOnly = { template: '<div><slot /></div>' }

function mountHydrated() {
  return mount(GalicianLocationEntryPage, { global: { stubs: { ClientOnly: hydratedClientOnly } } })
}

function visit(path: string, extra: Partial<typeof route> = {}) {
  Object.assign(route, { path, fullPath: path, query: {}, hash: '' }, extra)
}

// The app's layout composes the site chrome around the entry rendered as its page.
function mountComposed(clientOnly: object | boolean = true): VueWrapper {
  return mount(App, { global: { stubs: { ...layoutStubs, NuxtPage: GalicianLocationEntryPage, ClientOnly: clientOnly } } })
}

const navigationLinks = (wrapper: VueWrapper) => linksOf(wrapper, navigationLabels.gl.sections)
const locationsCurrent = expectedSectionLinks('gl', 'locations')

describe('Galician location entry', () => {
  it('declares Galician, its canonical URL, per-locale and x-default alternates, a description and a same-origin referrer', () => {
    mountEntry()

    expect(heads).toHaveLength(1)
    const head = heads[0]!
    expect(head.title).toBe('Localizacións · Sae Fora')
    expect(head.htmlAttrs).toEqual({ lang: 'gl' })
    expect(head.link).toEqual([
      { rel: 'canonical', href: 'https://saefora.com/localizacions/' },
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
      content: 'Valoración das condicións para o sendeirismo nun punto de Galicia, en xanelas de dúas, catro ou seis horas coa predición meteorolóxica.',
    })
    expect(head.meta).toContainEqual({ property: 'og:url', content: 'https://saefora.com/localizacions/' })
    expect(head.script).toEqual([])
  })

  it('has one meaningful heading inside the main content', () => {
    const wrapper = mountEntry()

    const headings = wrapper.findAll('h1')
    expect(headings).toHaveLength(1)
    expect(wrapper.find('main h1').text()).toBe('Consultar o tempo nunha localización')
  })

  it('explains the one-point hiking interpretation and its limitations', () => {
    const wrapper = mountEntry()

    const text = wrapper.get('main').text()
    expect(text).toContain('Escolle un punto de Galicia para consultar as condicións para o sendeirismo')
    expect(text).toContain('A predición é unha estimación con incerteza, non unha observación.')
    expect(text).toContain('non garante o tempo futuro nin certifica que a actividade sexa segura nin que o lugar sexa practicable')
    expect(text).toContain('Non se compara a cota de neve coa altitude do punto. Que non haxa aviso de neve non significa que non haxa neve.')
  })

  it('summarises the methodology under its own heading', () => {
    const wrapper = mountEntry()

    const section = wrapper.get('section[aria-labelledby="methodology-heading"]')
    expect(section.get('h2#methodology-heading').text()).toBe('Como valoramos as condicións')
    expect(section.text()).toContain('precipitación, vento, temperatura e luz diúrna')
    expect(section.text()).toContain('A condición menos favorable determina a categoría')
  })

  it('tells visitors without scripting that the consultation needs JavaScript', () => {
    const wrapper = mountEntry()

    expect(wrapper.get('noscript').text()).toBe('A consulta dunha localización necesita JavaScript. Esta páxina explica igualmente como se valoran as condicións.')
  })

  it('leaves the section navigation to the app', () => {
    const wrapper = mountEntry()

    expect(wrapper.find('nav').exists()).toBe(false)
    expect(wrapper.findAll('a')).toHaveLength(0)
  })

  it('requests no forecast', () => {
    mountEntry()

    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('mounts the coordinate consultation after hydration without requesting a forecast', () => {
    const wrapper = mountHydrated()

    expect(wrapper.get('main [data-coordinate-form]').findAll('input')).toHaveLength(2)
    expect(wrapper.get('main h2#consultation-heading').text()).toBe('Consultar un punto')
    expect(fetchSpy).not.toHaveBeenCalled()
  })
})

describe('Galician location entry composed by the app', () => {
  it.each([
    ['before hydration', true],
    ['after hydration', hydratedClientOnly],
  ])('renders the site navigations %s, marking Locations as the current page', (_, clientOnly) => {
    const wrapper = mountComposed(clientOnly)

    expect(wrapper.findAll('nav')).toHaveLength(2)
    expect(navigationLinks(wrapper)).toEqual(locationsCurrent)
    expect(linksOf(wrapper, navigationLabels.gl.service)).toEqual(expectedServiceLinks('gl'))
    expect(wrapper.findAll('nav [aria-current]')).toHaveLength(1)
  })

  it('places the entry between the header and footer of the site chrome', () => {
    const wrapper = mountComposed(hydratedClientOnly)

    expect(wrapper.findAll('header, main, footer').map((landmark) => landmark.element.tagName)).toEqual(['HEADER', 'MAIN', 'FOOTER'])
    expect(wrapper.find('header nav').exists()).toBe(true)
    expect(wrapper.find('main nav').exists()).toBe(false)
    expect(wrapper.get('header .site-brand').text()).toBe('Sae Fora')
  })

  it('offers no working-looking consultation or external link before hydration, only the same-origin site chrome', () => {
    const wrapper = mountComposed()

    expect(wrapper.findAll('form, input, select, textarea, button')).toHaveLength(0)
    const hrefs = wrapper.findAll('a').map((link) => link.attributes('href'))
    expect(hrefs).toEqual([
      '#main-content', '/', '/rutas/', '/localizacions/', '/observacions/', '/es/localizaciones/', '/en/locations/', '/fr/lieux/', '/de/orte/',
      '/metodoloxia/', '/fontes-e-licenzas/', '/privacidade-e-condicions/', '/estado-do-servizo/', '/fontes-e-licenzas/',
    ])
  })

  it('recognizes the entry without its trailing slash', () => {
    visit('/localizacions')
    const wrapper = mountComposed()

    expect(navigationLinks(wrapper)).toEqual(locationsCurrent)
  })

  it.each([
    '/localizacionsx/',
    '/localizacions//',
    '/localizacions/extra/',
    '/gl/localizacions/',
    '/es/localizacions/',
  ])('marks no section as current on the lookalike %s', (path) => {
    visit(path)
    const wrapper = mountComposed()

    expect(wrapper.find('nav [aria-current]').exists()).toBe(false)
  })

  it('links to experience entries without copying query, hash or coordinates', () => {
    visit('/localizacions/', {
      fullPath: '/localizacions/?lat=42.88&lon=-8.54#resultado',
      query: { lat: '42.88', lon: '-8.54' },
      hash: '#resultado',
    })
    const wrapper = mountComposed(hydratedClientOnly)

    expect(navigationLinks(wrapper)).toEqual(locationsCurrent)
  })

  it('follows navigation away from and back to the entry', async () => {
    const wrapper = mountComposed(hydratedClientOnly)

    visit('/rutas/')
    await nextTick()
    expect(navigationLinks(wrapper)).toEqual(expectedSectionLinks('gl', 'routes'))

    visit('/localizacions/')
    await nextTick()
    expect(navigationLinks(wrapper)).toEqual(locationsCurrent)
    expect(wrapper.findAll('nav')).toHaveLength(2)
  })

  it('mounts the hydrated consultation without requesting a forecast', () => {
    const wrapper = mountComposed(hydratedClientOnly)

    expect(wrapper.get('main [data-coordinate-form]').findAll('input')).toHaveLength(2)
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('renders the working navigation in server output for visitors without scripting', async () => {
    const app = createSSRApp(App)
    app.component('NuxtLayout', DefaultLayout)
    app.component('NuxtPage', GalicianLocationEntryPage)
    app.component('ClientOnly', { render: () => null })

    const html = await renderToString(app)

    expect(html.match(/<nav\b/g)).toHaveLength(2)
    expect(html).toContain('<nav aria-label="Seccións"><ul>'
      + '<li><a href="/rutas/">Rutas</a></li>'
      + '<li><a href="/localizacions/" aria-current="page">Localizacións</a></li>'
      + '<li><a href="/observacions/">Observacións</a></li></ul></nav>'
      + '<div class="site-header-controls"><details class="language-switch"><summary>'
      + '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M12 2a10 10 0 1 0 0 20 10 10 0 1 0 0-20M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20M2 12h20"></path></svg>'
      + '<span class="visually-hidden">Idioma: </span><span>GL</span>'
      + '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false" class="language-switch-chevron"><path d="m6 9 6 6 6-6"></path></svg>'
      + '</summary><ul><!--[--><li><strong lang="gl" aria-current="true">Galego</strong></li><li><a href="/es/localizaciones/" hreflang="es" lang="es">Español</a></li><li><a href="/en/locations/" hreflang="en" lang="en">English</a></li><li><a href="/fr/lieux/" hreflang="fr" lang="fr">Français</a></li><li><a href="/de/orte/" hreflang="de" lang="de">Deutsch</a></li><!--]--></ul></details><span class="site-header-theme-placeholder" aria-hidden="true"></span></div></header><!--[--><main id="main-content">')
  })
})
