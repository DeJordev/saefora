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
let fetchSpy: ReturnType<typeof vi.fn>
let navigateTo: ReturnType<typeof vi.fn>

// Pages rely on Nuxt auto-imports, which plain Vitest does not inject.
beforeEach(() => {
  heads = []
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
    presentation: 'Información meteorolóxica para escoller rutas de sendeirismo e entender as condicións previstas.',
    entries: [['Escoller unha ruta', '/rutas/'], ['Consultar un punto', '/localizacions/']],
    observations: ['Ver as observacións históricas', '/observacions/'],
    note: 'As valoracións explican as condicións previstas e non certifican que a actividade sexa segura.',
    methodology: ['Como valoramos as condicións', '/metodoloxia/'],
  },
  {
    name: 'Spanish',
    page: SpanishHomePage,
    lang: 'es',
    url: 'https://saefora.com/es/',
    title: 'Tiempo para el senderismo en Galicia · Sae Fora',
    presentation: 'Información meteorológica para elegir rutas de senderismo y entender las condiciones previstas.',
    entries: [['Elegir una ruta', '/es/rutas/'], ['Consultar un punto', '/es/localizaciones/']],
    observations: ['Ver las observaciones históricas', '/es/observaciones/'],
    note: 'Las valoraciones explican las condiciones previstas y no certifican que la actividad sea segura.',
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

  it('offers the observation archive as a secondary entry and a note linked to the methodology', () => {
    const main = mount(locale.page).get('main')
    const links = main.findAll('a').map((link) => [link.text(), link.attributes('href')])

    expect(links).toContainEqual(locale.observations)
    expect(main.get('.home-note').text()).toContain(locale.note)
    expect(main.get('.home-note a').text()).toBe(locale.methodology[0])
    expect(main.get('.home-note a').attributes('href')).toBe(locale.methodology[1])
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
