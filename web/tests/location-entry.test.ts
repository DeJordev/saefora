import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import GalicianLocationEntryPage from '../app/pages/localizacions/index.vue'

type HeadInput = {
  title?: string
  htmlAttrs?: Record<string, string>
  link?: Array<Record<string, string>>
  meta?: Array<Record<string, string>>
}

let heads: HeadInput[]
let fetchSpy: ReturnType<typeof vi.fn>

// Pages rely on Nuxt auto-imports, which plain Vitest does not inject.
beforeEach(() => {
  heads = []
  fetchSpy = vi.fn()
  vi.stubGlobal('useHead', (input: HeadInput) => {
    heads.push(input)
  })
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

// Prerendered HTML: ClientOnly renders nothing before hydration.
function mountEntry() {
  return mount(GalicianLocationEntryPage, { global: { stubs: { ClientOnly: true } } })
}

function mountHydrated() {
  return mount(GalicianLocationEntryPage, { global: { stubs: { ClientOnly: { template: '<div><slot /></div>' } } } })
}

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

  it('navigates to Routes and marks the Locations entry as the current page', () => {
    const wrapper = mountEntry()

    const nav = wrapper.get('nav')
    expect(nav.attributes('aria-label')).toBe('Seccións')
    const links = nav.findAll('a').map((link) => ({
      text: link.text(),
      href: link.attributes('href'),
      current: link.attributes('aria-current'),
    }))
    expect(links).toEqual([
      { text: 'Rutas', href: '/rutas/', current: undefined },
      { text: 'Localizacións', href: '/localizacions/', current: 'page' },
    ])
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

  it('offers no working-looking consultation, locale switch or external link', () => {
    const wrapper = mountEntry()

    expect(wrapper.findAll('form, input, select, textarea, button')).toHaveLength(0)
    const hrefs = wrapper.findAll('a').map((link) => link.attributes('href'))
    expect(hrefs).toEqual(['/rutas/', '/localizacions/'])
  })

  it('requests no forecast', () => {
    mountEntry()

    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('mounts the coordinate consultation after hydration without requesting a forecast', () => {
    const wrapper = mountHydrated()

    expect(wrapper.get('main form').findAll('input')).toHaveLength(2)
    expect(wrapper.get('main h2#consultation-heading').text()).toBe('Consultar un punto')
    expect(fetchSpy).not.toHaveBeenCalled()
  })
})
