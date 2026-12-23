import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import SpanishHomePage from '../app/pages/es/index.vue'
import GalicianHomePage from '../app/pages/index.vue'

type HeadInput = {
  title?: string
  htmlAttrs?: Record<string, string>
  link?: Array<Record<string, string>>
  meta?: Array<Record<string, string>>
  script?: Array<Record<string, string>>
}

let heads: HeadInput[]
let publicConfig: { hasTerritoryPages?: boolean }
let fetchSpy: ReturnType<typeof vi.fn>
let navigateTo: ReturnType<typeof vi.fn>

// Pages rely on Nuxt auto-imports, which plain Vitest does not inject.
beforeEach(() => {
  heads = []
  publicConfig = {}
  vi.stubGlobal('useRuntimeConfig', () => ({ public: publicConfig }))
  fetchSpy = vi.fn()
  navigateTo = vi.fn()
  vi.stubGlobal('useHead', (input: HeadInput) => {
    heads.push(input)
  })
  vi.stubGlobal('navigateTo', navigateTo)
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

const locales = [
  {
    name: 'Galician',
    page: GalicianHomePage,
    lang: 'gl',
    url: 'https://saefora.com/',
    title: 'Tempo para o sendeirismo en Galicia · Sae Fora',
    presentation: 'Consulta o tempo previsto para saír camiñar por Galicia e mira que condicións atoparás en cada tramo.',
    entries: [['Escoller unha ruta', '/rutas/'], ['Consultar un punto', '/localizacions/']],
    observations: ['Ver as observacións históricas', '/observacions/'],
    territory: ['Sendeirismo por provincias e concellos', '/sendeirismo/'],
    note: 'As valoracións axúdanche a ler a predición, pero non garanten o tempo nin que a saída sexa segura.',
    methodology: ['Como valoramos as condicións', '/metodoloxia/'],
  },
  {
    name: 'Spanish',
    page: SpanishHomePage,
    lang: 'es',
    url: 'https://saefora.com/es/',
    title: 'Tiempo para el senderismo en Galicia · Sae Fora',
    presentation: 'Consulta el tiempo previsto para salir a caminar por Galicia y mira qué condiciones encontrarás en cada tramo.',
    entries: [['Elegir una ruta', '/es/rutas/'], ['Consultar un punto', '/es/localizaciones/']],
    observations: ['Ver las observaciones históricas', '/es/observaciones/'],
    territory: ['Senderismo por provincias y municipios', '/es/senderismo/'],
    note: 'Las valoraciones te ayudan a leer la predicción, pero no garantizan el tiempo ni que la salida sea segura.',
    methodology: ['Cómo valoramos las condiciones', '/es/metodologia/'],
  },
]

describe.each(locales)('$name home page', (locale) => {
  it('presents the service with one heading and the two experience entries', () => {
    const main = mount(locale.page).get('main#main-content')

    expect(main.findAll('h1').map((heading) => heading.text())).toEqual(['Sae Fora'])
    expect(main.text()).toContain(locale.presentation)
    expect(main.findAll('.home-entries a').map((link) => [link.text(), link.attributes('href')])).toEqual(locale.entries)
  })

  it('uses fluid hero width and gap spacing instead of space-y utilities', () => {
    const wrapper = mount(locale.page)
    const html = wrapper.html()

    expect(wrapper.find('.home-hero .max-w-2xl').exists()).toBe(false)
    expect(html).not.toMatch(/\bspace-y-/)
  })

  it('offers the observation archive as a secondary entry and a note linked to the methodology', () => {
    const main = mount(locale.page).get('main')
    const links = main.findAll('a').map((link) => [link.text(), link.attributes('href')])

    expect(links).toContainEqual(locale.observations)
    expect(main.get('.home-note').text()).toContain(locale.note)
    expect(main.get('.home-note a').text()).toBe(locale.methodology[0])
    expect(main.get('.home-note a').attributes('href')).toBe(locale.methodology[1])
  })

  it('links the territory index only in a generation with territory pages', () => {
    const territoryLink = () => mount(locale.page).find(`a[href="${locale.territory[1]}"]`)

    expect(territoryLink().exists()).toBe(false)
    publicConfig.hasTerritoryPages = true
    expect(territoryLink().text()).toBe(locale.territory[0])
  })

  it('stays on the home page and never calls the API', async () => {
    const wrapper = mount(locale.page, { attachTo: document.body })
    await Promise.resolve()

    expect(navigateTo).not.toHaveBeenCalled()
    expect(fetchSpy).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('declares its own canonical, translated head and WebSite data', () => {
    mount(locale.page)

    expect(heads).toHaveLength(1)
    const [head] = heads
    expect(head?.title).toBe(locale.title)
    expect(head?.htmlAttrs).toEqual({ lang: locale.lang })
    expect(head?.link).toContainEqual({ rel: 'canonical', href: locale.url })
    expect(head?.link).toContainEqual({ rel: 'alternate', hreflang: 'x-default', href: 'https://saefora.com/' })
    expect(JSON.parse(head?.script?.[0]?.innerHTML ?? '{}')).toMatchObject({ '@type': 'WebSite', 'url': locale.url, 'inLanguage': locale.lang })
  })
})
