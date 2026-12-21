import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp, type Component } from 'vue'
import { renderToString } from 'vue/server-renderer'

import App from '../app/app.vue'
import DefaultLayout from '../app/layouts/default.vue'
import GalicianLocationEntryPage from '../app/pages/localizacions/index.vue'
import SpanishLocationEntryPage from '../app/pages/es/localizaciones/index.vue'

type HeadInput = { title?: string, htmlAttrs?: Record<string, string> }

let heads: HeadInput[]
let fetchSpy: ReturnType<typeof vi.fn>

const runtimeConfig = { public: { routeMapStyleUrl: 'https://map-style.example/location.json' } }

// Pages rely on Nuxt auto-imports, which plain Vitest does not inject.
beforeEach(() => {
  heads = []
  fetchSpy = vi.fn()
  vi.stubGlobal('useHead', (input: HeadInput) => {
    heads.push(input)
  })
  vi.stubGlobal('useRuntimeConfig', () => runtimeConfig)
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

// Prerendered output: the app composes the page and ClientOnly renders nothing before hydration.
async function prerender(page: Component, path: string): Promise<string> {
  vi.stubGlobal('useRoute', () => ({ path, fullPath: path, query: {}, hash: '' }))
  const app = createSSRApp(App)
  app.component('NuxtLayout', DefaultLayout)
  app.component('NuxtPage', page)
  app.component('ClientOnly', { render: () => null })
  return renderToString(app)
}

// Text as a visitor without scripting reads it: tags removed, whitespace collapsed.
function visibleText(html: string): string {
  return html.replace(/<!--.*?-->/g, '').replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim()
}

describe.each([
  {
    locale: 'gl',
    page: GalicianLocationEntryPage,
    path: '/localizacions/',
    title: 'Localizacións · Sae Fora',
    navigation: '<li><a href="/localizacions/" aria-current="page">Localizacións</a></li>',
    explanation: [
      'Como valoramos as condicións',
      'precipitación, vento, temperatura e luz diúrna',
      'A condición menos favorable determina a categoría da xanela.',
      'Escolle un punto de Galicia para consultar as condicións para o sendeirismo',
      'A predición é unha estimación con incerteza, non unha observación.',
      'non garante o tempo futuro nin certifica que a actividade sexa segura nin que o lugar sexa practicable',
      'Tampouco indica ningunha ruta nin garante que se poida acceder ao lugar.',
      'Non se compara a cota de neve coa altitude do punto. Que non haxa aviso de neve non significa que non haxa neve.',
    ],
    noScript: '<noscript>A consulta dunha localización necesita JavaScript. Esta páxina explica igualmente como se valoran as condicións.</noscript>',
    appliedClaim: 'aplicou a política',
  },
  {
    locale: 'es',
    page: SpanishLocationEntryPage,
    path: '/es/localizaciones/',
    title: 'Localizaciones · Sae Fora',
    navigation: '<li><a href="/es/localizaciones/" aria-current="page">Localizaciones</a></li>',
    explanation: [
      'Cómo valoramos las condiciones',
      'precipitación, viento, temperatura y luz diurna',
      'La condición menos favorable determina la categoría de la ventana.',
      'Elige un punto de Galicia para consultar las condiciones para el senderismo',
      'La predicción es una estimación con incertidumbre, no una observación.',
      'no garantiza el tiempo futuro ni certifica que la actividad sea segura ni que el lugar sea practicable',
      'Tampoco indica ninguna ruta ni garantiza que se pueda acceder al lugar.',
      'No se compara la cota de nieve con la altitud del punto. Que no haya aviso de nieve no significa que no haya nieve.',
    ],
    noScript: '<noscript>La consulta de una localización necesita JavaScript. Esta página explica igualmente cómo se valoran las condiciones.</noscript>',
    appliedClaim: 'aplicó la política',
  },
])('prerendered $locale location entry', ({ locale, page, path, title, navigation, explanation, noScript, appliedClaim }) => {
  it('keeps the methodology, one-point interpretation and every essential limit', async () => {
    const text = visibleText(await prerender(page, path))

    for (const sentence of explanation) {
      expect(text).toContain(sentence)
    }
  })

  it('claims no applied policy and offers no working-looking consultation', async () => {
    const html = await prerender(page, path)

    expect(html).not.toContain(appliedClaim)
    expect(html).not.toContain('data-methodology')
    // The header's language menu is the one disclosure the page carries.
    const consultation = html.replace(/<details class="language-switch">.*?<\/details>/, '')
    expect(consultation).not.toMatch(/<(form|input|select|textarea|button|details|table)\b/)
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('keeps its navigation, metadata and noscript explanation', async () => {
    const html = await prerender(page, path)

    expect(html.match(/<nav\b/g)).toHaveLength(2)
    expect(html).toContain(navigation)
    expect(html).toContain(noScript)
    expect(heads.map((head) => [head.title, head.htmlAttrs?.lang])).toEqual([[title, locale]])
  })
})
