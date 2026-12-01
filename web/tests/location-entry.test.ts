import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp, nextTick, reactive } from 'vue'
import { renderToString } from 'vue/server-renderer'

import App from '../app/app.vue'
import GalicianLocationEntryPage from '../app/pages/localizacions/index.vue'

type HeadInput = {
  title?: string
  htmlAttrs?: Record<string, string>
  link?: Array<Record<string, string>>
  meta?: Array<Record<string, string>>
}

type NavigationLink = { text: string, href: string | undefined, current: string | undefined }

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

// The app composes the section navigation around the entry rendered as its page.
function mountComposed(clientOnly: object | boolean = true): VueWrapper {
  return mount(App, { global: { stubs: { NuxtPage: GalicianLocationEntryPage, ClientOnly: clientOnly } } })
}

function navigationLinks(wrapper: VueWrapper): NavigationLink[] {
  return wrapper.get('nav').findAll('a').map((link) => ({
    text: link.text(),
    href: link.attributes('href'),
    current: link.attributes('aria-current'),
  }))
}

const locationsCurrent: NavigationLink[] = [
  { text: 'Rutas', href: '/rutas/', current: undefined },
  { text: 'Localizacións', href: '/localizacions/', current: 'page' },
  { text: 'Metodoloxía', href: '/metodoloxia/', current: undefined },
  { text: 'Fontes e licenzas', href: '/fontes-e-licenzas/', current: undefined },
  { text: 'Privacidade e condicións', href: '/privacidade-e-condicions/', current: undefined },
  { text: 'Estado do servizo', href: '/estado-do-servizo/', current: undefined },
]

describe('Galician location entry', () => {
  it('declares Galician, its canonical URL, the Spanish alternate and a same-origin referrer', () => {
    mountEntry()

    expect(heads).toHaveLength(1)
    const head = heads[0]!
    expect(head.title).toBe('Localizacións · Sae Fora')
    expect(head.htmlAttrs).toEqual({ lang: 'gl' })
    expect(head.link).toEqual([
      { rel: 'canonical', href: 'https://saefora.com/localizacions/' },
      { rel: 'alternate', hreflang: 'es', href: 'https://saefora.com/es/localizaciones/' },
    ])
    expect(head.meta).toEqual([{ name: 'referrer', content: 'same-origin' }])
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
    expect(text).toContain('Valóranse as condicións para o sendeirismo nun único punto de Galicia')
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
  ])('renders one section navigation %s, marking Locations as the current page', (_, clientOnly) => {
    const wrapper = mountComposed(clientOnly)

    expect(wrapper.findAll('nav')).toHaveLength(1)
    expect(wrapper.get('nav').attributes('aria-label')).toBe('Seccións')
    expect(navigationLinks(wrapper)).toEqual(locationsCurrent)
    expect(wrapper.findAll('nav [aria-current]')).toHaveLength(1)
  })

  it('places the navigation before one set of page landmarks', () => {
    const wrapper = mountComposed(hydratedClientOnly)

    expect(wrapper.findAll('header')).toHaveLength(1)
    expect(wrapper.findAll('main')).toHaveLength(1)
    expect(wrapper.findAll('footer')).toHaveLength(1)
    expect(wrapper.find('header nav').exists()).toBe(false)
    expect(wrapper.find('main nav').exists()).toBe(false)
    expect(wrapper.get('nav').element.nextElementSibling?.tagName).toBe('HEADER')
    expect(wrapper.get('header').text()).toBe('Sae Fora')
  })

  it('offers no working-looking consultation, locale switch or external link before hydration', () => {
    const wrapper = mountComposed()

    expect(wrapper.findAll('form, input, select, textarea, button')).toHaveLength(0)
    const hrefs = wrapper.findAll('a').map((link) => link.attributes('href'))
    expect(hrefs).toEqual(['/rutas/', '/localizacions/', '/metodoloxia/', '/fontes-e-licenzas/', '/privacidade-e-condicions/', '/estado-do-servizo/'])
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
  ])('adds no navigation on the lookalike %s', (path) => {
    visit(path)
    const wrapper = mountComposed()

    expect(wrapper.find('nav').exists()).toBe(false)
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
    expect(navigationLinks(wrapper)).toEqual([
      { text: 'Rutas', href: '/rutas/', current: 'page' },
      { text: 'Localizacións', href: '/localizacions/', current: undefined },
      { text: 'Metodoloxía', href: '/metodoloxia/', current: undefined },
      { text: 'Fontes e licenzas', href: '/fontes-e-licenzas/', current: undefined },
      { text: 'Privacidade e condicións', href: '/privacidade-e-condicions/', current: undefined },
      { text: 'Estado do servizo', href: '/estado-do-servizo/', current: undefined },
    ])

    visit('/localizacions/')
    await nextTick()
    expect(navigationLinks(wrapper)).toEqual(locationsCurrent)
    expect(wrapper.findAll('nav')).toHaveLength(1)
  })

  it('mounts the hydrated consultation without requesting a forecast', () => {
    const wrapper = mountComposed(hydratedClientOnly)

    expect(wrapper.get('main [data-coordinate-form]').findAll('input')).toHaveLength(2)
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('renders the working navigation in server output for visitors without scripting', async () => {
    const app = createSSRApp(App)
    app.component('NuxtPage', GalicianLocationEntryPage)
    app.component('ClientOnly', { render: () => null })

    const html = await renderToString(app)

    expect(html.match(/<nav\b/g)).toHaveLength(1)
    expect(html).toContain('<nav aria-label="Seccións"><ul>'
      + '<li><a href="/rutas/">Rutas</a></li>'
      + '<li><a href="/localizacions/" aria-current="page">Localizacións</a></li>'
      + '<li><a href="/metodoloxia/">Metodoloxía</a></li>'
      + '<li><a href="/fontes-e-licenzas/">Fontes e licenzas</a></li>'
      + '<li><a href="/privacidade-e-condicions/">Privacidade e condicións</a></li><li><a href="/estado-do-servizo/">Estado do servizo</a></li></ul></nav>'
      + '<!--[--><header>Sae Fora</header>')
  })
})
