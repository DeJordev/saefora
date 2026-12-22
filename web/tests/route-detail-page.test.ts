import { describe, expect, it, vi } from 'vitest'

import { detailHead, readStaticPublication, routeIdParam } from '../app/routeexperience/detail-page'
import { locales } from '../app/i18n/locales'
import type { RouteDetail as PublicRoute } from '../generated/types.gen'

const ROUTE_ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'
const TOKEN = 'A'.repeat(42) + '_'

function route(overrides: Partial<PublicRoute> = {}): PublicRoute {
  return {
    id: ROUTE_ID,
    name: { gl: 'Fervenza do Toxa', es: 'Cascada del Toxa' },
    shortDescription: { gl: 'Camiño.', es: 'Camino.' },
    distanceMeters: 12345,
    ascentMeters: 846,
    intendedDurationMinutes: 220,
    rights: { author: 'A', source: 'S', rightsBasis: 'license', publicAttribution: 'CC BY 4.0' },
    accessReviewedOn: '2026-09-05',
    evaluationPoints: [{ order: 1, latitude: 42.69, longitude: -8.21 }],
    track: { type: 'LineString', coordinates: [[-8.21, 42.69], [-8.2, 42.7]] },
    ...overrides,
  }
}

describe('routeIdParam', () => {
  it.each([
    [ROUTE_ID, ROUTE_ID],
    [['a', 'b'], ''],
    [undefined, ''],
  ])('reads %j as %j', (param, expected) => {
    expect(routeIdParam(param)).toBe(expected)
  })
})

describe('detailHead', () => {
  it.each([
    ['gl', 'Ruta de sendeirismo · Sae Fora'],
    ['es', 'Ruta de senderismo · Sae Fora'],
  ] as const)('describes the generic %s shell without route identity', (locale, title) => {
    expect(detailHead(locale, undefined)).toEqual({ title, htmlAttrs: { lang: locale }, link: [], meta: [], script: [] })
  })

  it('names the Galician route with its canonical path, every alternate and x-default', () => {
    const head = detailHead('gl', { route: route(), publicationToken: TOKEN })

    expect(head.title).toBe('Fervenza do Toxa · Ruta de sendeirismo · 12,3 km · Sae Fora')
    expect(head.htmlAttrs).toEqual({ lang: 'gl' })
    expect(head.link).toEqual([
      { rel: 'canonical', href: `https://saefora.com/rutas/${ROUTE_ID}/` },
      { rel: 'alternate', hreflang: 'gl', href: `https://saefora.com/rutas/${ROUTE_ID}/` },
      { rel: 'alternate', hreflang: 'es', href: `https://saefora.com/es/rutas/${ROUTE_ID}/` },
      { rel: 'alternate', hreflang: 'en', href: `https://saefora.com/en/routes/${ROUTE_ID}/` },
      { rel: 'alternate', hreflang: 'fr', href: `https://saefora.com/fr/itineraires/${ROUTE_ID}/` },
      { rel: 'alternate', hreflang: 'de', href: `https://saefora.com/de/routen/${ROUTE_ID}/` },
      { rel: 'alternate', hreflang: 'x-default', href: `https://saefora.com/rutas/${ROUTE_ID}/` },
    ])
    expect(head.script.map(({ innerHTML }) => JSON.parse(innerHTML).itemListElement)).toEqual([[
      { '@type': 'ListItem', 'position': 1, 'name': 'Rutas', 'item': 'https://saefora.com/rutas/' },
      { '@type': 'ListItem', 'position': 2, 'name': 'Fervenza do Toxa', 'item': `https://saefora.com/rutas/${ROUTE_ID}/` },
    ]])
  })

  it('tells routes that share a name apart by their distance, and every locale apart', () => {
    const titles = locales.flatMap((locale) => [12345, 8000].map((distanceMeters) => (
      detailHead(locale, { route: route({ name: { gl: 'Ruta do Río' }, distanceMeters }), publicationToken: TOKEN }).title)))

    expect(new Set(titles).size).toBe(titles.length)
  })

  it('writes a name that looks like a placeholder or replacement pattern as it is', () => {
    const head = detailHead('gl', { route: route({ name: { gl: 'Ruta {distance} $&' } }), publicationToken: TOKEN })

    expect(head.meta[0]!.content).toMatch(/^Ruta \{distance\} \$&\. Ruta de sendeirismo\. 12,3 km/)
  })

  it('describes the route by name in a translated description shared with Open Graph', () => {
    const head = detailHead('gl', { route: route(), publicationToken: TOKEN })
    const meta = Object.fromEntries(head.meta.map((item) => ['name' in item ? item.name : item.property, item.content]))

    expect(meta).toMatchObject({
      'description': 'Fervenza do Toxa. Ruta de sendeirismo. 12,3 km de distancia, 846 m de desnivel positivo e 3 h 40 min de duración prevista. Tramos horarios valorados coa predición meteorolóxica.',
      'og:title': 'Fervenza do Toxa · Ruta de sendeirismo · 12,3 km · Sae Fora',
      'og:url': `https://saefora.com/rutas/${ROUTE_ID}/`,
      'og:locale': 'gl_ES',
    })
    expect(meta['og:description']).toBe(meta.description)
  })

  it('names the Spanish route with reviewed text or the Galician fallback', () => {
    const reviewed = detailHead('es', { route: route(), publicationToken: TOKEN })
    const fallback = detailHead('es', { route: route({ name: { gl: 'Fervenza do Toxa' } }), publicationToken: TOKEN })

    expect(reviewed.title).toBe('Cascada del Toxa · Ruta de senderismo · 12,3 km · Sae Fora')
    expect(fallback.title).toBe('Fervenza do Toxa · Ruta de senderismo · 12,3 km · Sae Fora')
    expect(reviewed.link[0]).toEqual({ rel: 'canonical', href: `https://saefora.com/es/rutas/${ROUTE_ID}/` })
    expect(reviewed.meta).toContainEqual({
      name: 'description',
      content: 'Cascada del Toxa. Ruta de senderismo. 12,3 km de distancia, 846 m de desnivel positivo y 3 h 40 min de duración prevista. Tramos horarios valorados con la predicción meteorológica.',
    })
  })
})

describe('readStaticPublication', () => {
  it('returns the validated public publication of the requested route', async () => {
    const read = vi.fn(async () => JSON.stringify({ route: route(), publicationToken: TOKEN }))

    await expect(readStaticPublication(ROUTE_ID, read)).resolves.toEqual({ route: route(), publicationToken: TOKEN })
    expect(read).toHaveBeenCalledWith(ROUTE_ID)
  })

  it('reads nothing for a malformed id, so no path is built from it', async () => {
    const read = vi.fn(async () => undefined)

    await expect(readStaticPublication('../secret', read)).resolves.toBeNull()
    await expect(readStaticPublication(ROUTE_ID.toUpperCase(), read)).resolves.toBeNull()
    expect(read).not.toHaveBeenCalled()
  })

  it('renders the generic shell when the route has no generation input', async () => {
    await expect(readStaticPublication(ROUTE_ID, async () => undefined)).resolves.toBeNull()
  })

  it.each([
    ['malformed JSON', '{'],
    ['another route', JSON.stringify({ route: route({ id: '7e9d1c3b-5a2f-4e6d-8c0b-1a3f5e7d9b22' }), publicationToken: TOKEN })],
    ['a malformed token', JSON.stringify({ route: route(), publicationToken: 'x' })],
  ])('fails generation on %s', async (_, content) => {
    await expect(readStaticPublication(ROUTE_ID, async () => content)).rejects.toThrow(ROUTE_ID)
  })
})
