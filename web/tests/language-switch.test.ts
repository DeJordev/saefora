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
  it('shows «Galego · Español» outside the section navigation, marking the active language', () => {
    const wrapper = mountAt('/metodoloxia/')

    expect(switcher(wrapper).text()).toBe('Galego · Español')
    expect(switcher(wrapper).get('strong').text()).toBe('Galego')
    expect(switcher(wrapper).get('strong').attributes('lang')).toBe('gl')
    expect(wrapper.find('nav .language-switch').exists()).toBe(false)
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
    const link = switcher(wrapper).get('a')

    expect(link.attributes()).toMatchObject({ href: alternate, hreflang: language, lang: language })
    expect(switcher(wrapper).findAll('a')).toHaveLength(1)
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
