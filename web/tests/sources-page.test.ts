import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'

import SpanishSourcesPage from '../app/pages/es/fuentes-y-licencias/index.vue'
import GalicianSourcesPage from '../app/pages/fontes-e-licenzas/index.vue'

const locales = [
  {
    code: 'gl',
    page: GalicianSourcesPage,
    title: 'Fontes e licenzas',
    path: '/fontes-e-licenzas/',
    alternate: { code: 'es', path: '/es/fuentes-y-licencias/', name: 'Castellano' },
    routeDistinction: /ruta sincronizada.*ruta revisada manualmente.*sen documentar/s,
  },
  {
    code: 'es',
    page: SpanishSourcesPage,
    title: 'Fuentes y licencias',
    path: '/es/fuentes-y-licencias/',
    alternate: { code: 'gl', path: '/fontes-e-licenzas/', name: 'Galego' },
    routeDistinction: /ruta sincronizada.*ruta revisada manualmente.*sin documentar/s,
  },
]

afterEach(() => {
  vi.unstubAllGlobals()
})

describe.each(locales)('$code sources page', ({ code, page, title, path, alternate, routeDistinction }) => {
  it('identifies the page and links to the equivalent translation', () => {
    const useHead = vi.fn()
    vi.stubGlobal('useHead', useHead)
    const wrapper = mount(page)

    expect(wrapper.get('h1').text()).toBe(title)
    expect(useHead).toHaveBeenCalledWith({
      title: `${title} · Sae Fora`,
      htmlAttrs: { lang: code },
      link: [
        { rel: 'canonical', href: `https://saefora.com${path}` },
        { rel: 'alternate', hreflang: alternate.code, href: `https://saefora.com${alternate.path}` },
      ],
    })
    const language = wrapper.get('main a[hreflang]')
    expect(language.attributes()).toMatchObject({ href: alternate.path, lang: alternate.code, hreflang: alternate.code })
    expect(language.text()).toBe(alternate.name)
  })

  it('prerenders the uses, licence references and route limits in the relevant sections', async () => {
    vi.stubGlobal('useHead', vi.fn())
    const html = await renderToString(createSSRApp(page))
    const document = new DOMParser().parseFromString(html, 'text/html')
    const [weather, routes, geography, code] = document.querySelectorAll('main section')

    expect(weather?.textContent).toMatch(/MeteoGalicia.*WRF.*1 km.*MeteoSIX.*CC BY-SA 4.0/s)
    for (const id of ['0274/', '0114/estaciones-meteorologicas', '0689/datos-horarios-historicos-estaciones-meteorologicas']) {
      expect(weather?.querySelector(`a[href="https://abertos.xunta.gal/catalogo/medio-abiente/-/dataset/${id}"]`)).toBeTruthy()
    }
    expect(routes?.textContent).toMatch(/OpenStreetMap.*ODbL 1.0.*Turismo de Galicia.*CC BY-SA 4.0/s)
    expect(routes?.textContent).toMatch(routeDistinction)
    expect(routes?.querySelector('a[href="https://www.openstreetmap.org/copyright"]')).toBeTruthy()
    expect(routes?.querySelector('a[href*="/dataset/0049/"]')).toBeTruthy()
    expect(geography?.textContent).toMatch(/CartoCiudad.*NGBE Continua.*CC BY 4.0.*MDT25.*Obra derivada de BDLJE CC-BY 4.0 ign.es/s)
    expect(geography?.querySelector('a[href="https://www.scne.es/tablaProductos.html"]')).toBeTruthy()
    expect(code?.querySelector('a[href="https://www.gnu.org/licenses/agpl-3.0.html"]')).toBeTruthy()
    expect(document.querySelectorAll('main a[rel="noreferrer"]')).toHaveLength(11)
  })
})
