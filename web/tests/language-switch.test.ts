import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { h } from 'vue'

import DefaultLayout from '../app/layouts/default.vue'

const ROUTE_ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'

afterEach(() => {
  vi.unstubAllGlobals()
})

// The layout relies on Nuxt's auto-imported useRoute, which plain Vitest does
// not inject. The address bar is set separately, as the browser holds it.
function mountAt(path: string, address = path): VueWrapper {
  vi.stubGlobal('useRoute', () => ({ path }))
  history.replaceState(null, '', address)
  return mount(DefaultLayout, {
    attachTo: document.body,
    slots: { default: () => h('main', { id: 'main-content' }, 'Contido') },
  })
}

const switcher = (wrapper: VueWrapper) => wrapper.get('header .language-switch')

describe('language switch', () => {
  it('offers a closed native disclosure outside the section navigation, showing the active code', () => {
    const wrapper = mountAt('/metodoloxia/')
    const details = switcher(wrapper)

    expect(details.element.tagName).toBe('DETAILS')
    expect(details.attributes('open')).toBeUndefined()
    expect(details.get('summary').text().replace(/\s+/g, ' ')).toBe('Idioma: GL')
    expect(details.findAll('li').map(item => item.text())).toEqual(['Galego', 'Español', 'English', 'Français', 'Deutsch'])
    expect(details.get('[aria-current="true"]').text()).toBe('Galego')
    expect(details.get('[aria-current="true"]').attributes('lang')).toBe('gl')
    expect(wrapper.find('nav .language-switch').exists()).toBe(false)
    wrapper.unmount()
  })

  const opened = () => {
    const wrapper = mountAt('/es/metodologia/')
    const details = switcher(wrapper).element as HTMLDetailsElement
    details.open = true
    return { wrapper, details }
  }

  it('closes on Escape and returns focus to its summary', () => {
    const { wrapper, details } = opened()
    switcher(wrapper).get('a').element.focus()

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))

    expect(details.open).toBe(false)
    expect(document.activeElement).toBe(details.querySelector('summary'))
    wrapper.unmount()
  })

  it('closes on a click outside, not on a click inside', () => {
    const { wrapper, details } = opened()

    details.querySelector('ul')?.click()
    expect(details.open).toBe(true)
    wrapper.get('main').element.click()

    expect(details.open).toBe(false)
    wrapper.unmount()
  })

  it('leaves focus alone on Escape while closed', () => {
    const wrapper = mountAt('/')
    const before = document.activeElement

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))

    expect(document.activeElement).toBe(before)
    wrapper.unmount()
  })

  it.each([
    ['/', '/es/', 'es'],
    ['/es/', '/', 'gl'],
    ['/rutas/', '/es/rutas/', 'es'],
    ['/es/localizaciones/', '/localizacions/', 'gl'],
    ['/observacions/', '/es/observaciones/', 'es'],
    ['/metodoloxia/', '/es/metodologia/', 'es'],
    ['/es/fuentes-y-licencias/', '/fontes-e-licenzas/', 'gl'],
    ['/privacidade-e-condicions/', '/es/privacidad-y-condiciones/', 'es'],
    ['/es/estado-del-servicio/', '/estado-do-servizo/', 'gl'],
    [`/rutas/${ROUTE_ID}/`, `/es/rutas/${ROUTE_ID}/`, 'es'],
    [`/es/rutas/${ROUTE_ID}`, `/rutas/${ROUTE_ID}/`, 'gl'],
    ['/pagina-inexistente/', '/es/', 'es'],
  ])('links %s to its equivalent page %s', (path, alternate, language) => {
    const wrapper = mountAt(path)
    const link = switcher(wrapper).get(`a[hreflang="${language}"]`)

    expect(link.attributes()).toMatchObject({ href: alternate, hreflang: language, lang: language })
    expect(switcher(wrapper).findAll('a')).toHaveLength(4)
    wrapper.unmount()
  })

  it.each([
    ['/metodoloxia/', ['/es/metodologia/', '/en/methodology/', '/fr/methodologie/', '/de/methodik/']],
    [`/de/routen/${ROUTE_ID}/`, [`/rutas/${ROUTE_ID}/`, `/es/rutas/${ROUTE_ID}/`, `/en/routes/${ROUTE_ID}/`, `/fr/itineraires/${ROUTE_ID}/`]],
  ])('links %s to every other language', (path, alternates) => {
    const wrapper = mountAt(path)

    expect(switcher(wrapper).findAll('a').map((link) => link.attributes('href'))).toEqual(alternates)
    wrapper.unmount()
  })

  it.each([
    ['/rutas/', '/rutas/?maxDurationMinutes=240&bbox=1,2,3,4#mapa', '/es/rutas/?maxDurationMinutes=240&bbox=1,2,3,4#mapa'],
    ['/es/rutas/', '/es/rutas/?maxDurationMinutes=120', '/rutas/?maxDurationMinutes=120'],
    ['/localizacions/', '/localizacions/#lat=42.8806&lon=-8.5457&durationHours=4', '/es/localizaciones/#lat=42.8806&lon=-8.5457&durationHours=4'],
  ])('carries the current query and fragment of %s once hydrated', async (path, address, expected) => {
    const wrapper = mountAt(path, address)
    const link = switcher(wrapper).get('a')

    expect(link.attributes('href')).toBe(expected.replace(/[?#].*$/, ''))
    await link.trigger('focus')

    expect(link.attributes('href')).toBe(expected)
    wrapper.unmount()
  })

  it('reads the address when the link is used, after the page rewrote its fragment', async () => {
    const wrapper = mountAt('/es/localizaciones/', '/es/localizaciones/')
    history.replaceState(null, '', '/es/localizaciones/#lat=43.0121&lon=-7.5558&durationHours=2')
    const link = switcher(wrapper).get('a')

    await link.trigger('click')

    expect(link.attributes('href')).toBe('/localizacions/#lat=43.0121&lon=-7.5558&durationHours=2')
    wrapper.unmount()
  })

  it.each([
    [`/rutas/${ROUTE_ID}/`, `/rutas/${ROUTE_ID}/?from=catalogue#mapa`, `/es/rutas/${ROUTE_ID}/`],
    ['/metodoloxia/', '/metodoloxia/?x=1#seccion', '/es/metodologia/'],
    ['/observacions/', '/observacions/?station=1', '/es/observaciones/'],
    ['/', '/?x=1', '/es/'],
  ])('keeps the plain equivalent page on %s, which carries no consultation', async (path, address, expected) => {
    const wrapper = mountAt(path, address)
    const link = switcher(wrapper).get('a')

    await link.trigger('click')

    expect(link.attributes('href')).toBe(expected)
    wrapper.unmount()
  })
})
