import { afterEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'

import SpanishPrivacyPage from '../app/pages/es/privacidad-y-condiciones/index.vue'
import GalicianPrivacyPage from '../app/pages/privacidade-e-condicions/index.vue'

const locales = [
  {
    code: 'gl',
    page: GalicianPrivacyPage,
    title: 'Privacidade e condicións',
    path: '/privacidade-e-condicions/',
    alternate: { code: 'es', path: '/es/privacidad-y-condiciones/' },
    sources: '/fontes-e-licenzas/',
    disclosures: [
      /texto da busca.*CartoCiudad.*NGBE.*identificador.*non garda/s,
      /coordenada exacta.*MeteoSIX.*centro da cela de 500 m.*caché.*puntos efectivos.*non garda esa coordenada/s,
      /IGN.*teselas.*enderezo de rede.*non envían.*cookies de Sae Fora/s,
      /Estación máis próxima.*só ao premelo.*permiso.*posición.*no navegador.*non a garda nin a envía.*identificador da estación.*data/s,
      /coordenada confirmada.*duración.*data.*fragmento.*non o envía.*JavaScript.*API/s,
      /rexistros da aplicación.*almacenamento local só garda a preferencia visual de tema.*claro.*escuro.*ningunha consulta.*telemetría.*probas locais.*despregamento quedan fóra/s,
      /medios dispoñibles.*xanela favorable non garante.*seguridade.*acceso.*ruta sincronizada.*sen revisión individual.*revisión editorial/s,
    ],
  },
  {
    code: 'es',
    page: SpanishPrivacyPage,
    title: 'Privacidad y condiciones',
    path: '/es/privacidad-y-condiciones/',
    alternate: { code: 'gl', path: '/privacidade-e-condicions/' },
    sources: '/es/fuentes-y-licencias/',
    disclosures: [
      /texto de la búsqueda.*CartoCiudad.*NGBE.*identificador.*no guarda/s,
      /coordenada exacta.*MeteoSIX.*centro de la celda de 500 m.*caché.*puntos efectivos.*no guarda esa coordenada/s,
      /IGN.*teselas.*dirección de red.*no envían.*cookies de Sae Fora/s,
      /Estación más cercana.*solo al pulsarlo.*permiso.*posición.*en el navegador.*no la guarda ni la envía.*identificador de la estación.*fecha/s,
      /coordenada confirmada.*duración.*fecha.*fragmento.*no lo envía.*JavaScript.*API/s,
      /registros de la aplicación.*almacenamiento local solo guarda la preferencia visual de tema.*claro.*oscuro.*ninguna consulta.*telemetría.*pruebas locales.*despliegue quedan fuera/s,
      /medios disponibles.*ventana favorable no garantiza.*seguridad.*acceso.*ruta sincronizada.*sin revisión individual.*revisión editorial/s,
    ],
  },
]

afterEach(() => {
  vi.unstubAllGlobals()
})

describe.each(locales)('$code privacy and terms', ({ code, page, title, path, alternate, sources, disclosures }) => {
  it('identifies the static document and its equivalent translation', async () => {
    const useHead = vi.fn()
    vi.stubGlobal('useHead', useHead)
    const html = await renderToString(createSSRApp(page))
    const document = new DOMParser().parseFromString(html, 'text/html')

    expect(document.querySelector('main h1')?.textContent).toBe(title)
    expect(useHead).toHaveBeenCalledWith(expect.objectContaining({
      title: `${title} · Sae Fora`,
      htmlAttrs: { lang: code },
      link: expect.arrayContaining([
        { rel: 'canonical', href: `https://saefora.com${path}` },
        { rel: 'alternate', hreflang: alternate.code, href: `https://saefora.com${alternate.path}` },
      ]),
      meta: expect.arrayContaining([{ name: 'description', content: expect.stringMatching(/\S/) }]),
    }))
    // The language switch lives in the site header (tests/language-switch.test.ts).
    expect(document.querySelector('main a[hreflang]')).toBeNull()
    expect(document.querySelector(`main a[href="${sources}"]`)).toBeTruthy()
  })

  it('includes the data disclosures and service limitations in server-rendered sections', async () => {
    vi.stubGlobal('useHead', vi.fn())
    const html = await renderToString(createSSRApp(page))
    const document = new DOMParser().parseFromString(html, 'text/html')
    const sections = [...document.querySelectorAll('main section')]

    expect(sections).toHaveLength(disclosures.length)
    for (const [index, section] of sections.entries()) {
      expect(section.querySelector('h2')?.textContent).toBeTruthy()
      expect(section.textContent).toMatch(disclosures[index]!)
    }
    expect(html).not.toMatch(/\bspace-y-/)
  })
})
