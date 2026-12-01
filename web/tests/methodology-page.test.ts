import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'

import SpanishMethodologyPage from '../app/pages/es/metodologia/index.vue'
import GalicianMethodologyPage from '../app/pages/metodoloxia/index.vue'

type HeadInput = {
  title?: string
  htmlAttrs?: Record<string, string>
  link?: Array<Record<string, string>>
}

let heads: HeadInput[]

// Pages rely on Nuxt auto-imports, which plain Vitest does not inject.
beforeEach(() => {
  heads = []
  vi.stubGlobal('useHead', (input: HeadInput) => {
    heads.push(input)
  })
})

afterEach(() => {
  vi.unstubAllGlobals()
})

const locales = [
  {
    code: 'gl',
    page: GalicianMethodologyPage,
    title: 'Metodoloxía · Sae Fora',
    canonical: 'https://saefora.com/metodoloxia/',
    alternate: { hreflang: 'es', href: 'https://saefora.com/es/metodologia/' },
    language: { text: 'Castellano', href: '/es/metodologia/', lang: 'es' },
    archive: { text: 'Consultar observacións históricas', href: '/observacions/' },
    content: [/precipitación.*vento medio.*temperatura do aire.*luz diúrna/s, /3 mm.*desfavorable/s, /incompleta/, /informativos/, /interpolado/, /distancia.*altitude/s, /calidade.*cobertura/s],
  },
  {
    code: 'es',
    page: SpanishMethodologyPage,
    title: 'Metodología · Sae Fora',
    canonical: 'https://saefora.com/es/metodologia/',
    alternate: { hreflang: 'gl', href: 'https://saefora.com/metodoloxia/' },
    language: { text: 'Galego', href: '/metodoloxia/', lang: 'gl' },
    archive: { text: 'Consultar observaciones históricas', href: '/es/observaciones/' },
    content: [/precipitación.*viento medio.*temperatura del aire.*luz diurna/s, /3 mm.*desfavorable/s, /incompleta/, /informativos/, /interpolado/, /distancia.*altitud/s, /calidad.*cobertura/s],
  },
] as const

describe.each(locales)('$code methodology page', (locale) => {
  it('declares its language, canonical URL and equivalent alternate', () => {
    mount(locale.page)

    expect(heads).toEqual([{
      title: locale.title,
      htmlAttrs: { lang: locale.code },
      link: [
        { rel: 'canonical', href: locale.canonical },
        { rel: 'alternate', ...locale.alternate },
      ],
    }])
  })

  it('links to the equivalent page in the other language and to the station archive', () => {
    const wrapper = mount(locale.page)

    const language = wrapper.get(`main a[hreflang="${locale.language.lang}"]`)
    expect(language.text()).toBe(locale.language.text)
    expect(language.attributes()).toMatchObject({ href: locale.language.href, lang: locale.language.lang })
    const archive = wrapper.get(`main a[href="${locale.archive.href}"]`)
    expect(archive.text()).toBe(locale.archive.text)
  })

  it('prerenders the policy version, both examples, notices and comparison limits', async () => {
    const html = await renderToString(createSSRApp(locale.page))

    expect(html.match(/<h1\b/g)).toHaveLength(1)
    expect(html).toMatch(/<code[^>]*>hiking-v1<\/code>/)
    for (const content of locale.content) {
      expect(html).toMatch(content)
    }
    expect(html).not.toMatch(/<(form|input|button|noscript)\b/)
  })
})
