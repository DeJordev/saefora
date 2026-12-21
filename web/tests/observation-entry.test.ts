import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import SpanishObservationArchivePage from '../app/pages/es/observaciones/index.vue'
import GalicianObservationArchivePage from '../app/pages/observacions/index.vue'

type HeadInput = {
  title?: string
  htmlAttrs?: Record<string, string>
  link?: Array<Record<string, string>>
  meta?: Array<Record<string, string>>
  script?: unknown[]
}

let heads: HeadInput[]

// Pages rely on Nuxt's auto-imported useHead, which plain Vitest does not inject.
beforeEach(() => {
  heads = []
  vi.stubGlobal('useHead', (input: HeadInput) => {
    heads.push(input)
  })
  vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})))
})

afterEach(() => vi.unstubAllGlobals())

const alternates = [
  { rel: 'alternate', hreflang: 'gl', href: 'https://saefora.com/observacions/' },
  { rel: 'alternate', hreflang: 'es', href: 'https://saefora.com/es/observaciones/' },
  { rel: 'alternate', hreflang: 'en', href: 'https://saefora.com/en/observations/' },
  { rel: 'alternate', hreflang: 'fr', href: 'https://saefora.com/fr/observations/' },
  { rel: 'alternate', hreflang: 'de', href: 'https://saefora.com/de/beobachtungen/' },
  { rel: 'alternate', hreflang: 'x-default', href: 'https://saefora.com/observacions/' },
]

it.each([
  [
    'gl', GalicianObservationArchivePage, 'Observacións históricas · Sae Fora', 'https://saefora.com/observacions/',
    'Arquivo de observacións das estacións de MeteoGalicia: resumo diario, detalle horario e comparación coa mesma data doutros anos.',
  ],
  [
    'es', SpanishObservationArchivePage, 'Observaciones históricas · Sae Fora', 'https://saefora.com/es/observaciones/',
    'Archivo de observaciones de las estaciones de MeteoGalicia: resumen diario, detalle horario y comparación con la misma fecha de otros años.',
  ],
] as const)('declares the %s archive head: title, canonical, per-locale and x-default alternates, description and Open Graph', (locale, page, title, url, description) => {
  const wrapper = mount(page)

  expect(heads).toHaveLength(1)
  const head = heads[0]!
  expect(head.title).toBe(title)
  expect(head.htmlAttrs).toEqual({ lang: locale })
  expect(head.link).toEqual([{ rel: 'canonical', href: url }, ...alternates])
  expect(head.meta).toContainEqual({ name: 'description', content: description })
  expect(head.meta).toContainEqual({ property: 'og:url', content: url })
  expect(head.script).toEqual([])
  expect(wrapper.findAll('h1')).toHaveLength(1)
  wrapper.unmount()
})
