import { describe, expect, it, vi } from 'vitest'

import { detailHead, readStaticPublication, routeIdParam } from '../app/routeexperience/detail-page'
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
    expect(detailHead(locale, undefined)).toEqual({ title, htmlAttrs: { lang: locale }, link: [] })
  })

  it('names the Galician route with its canonical path and Spanish alternative', () => {
    expect(detailHead('gl', { route: route(), publicationToken: TOKEN })).toEqual({
      title: 'Fervenza do Toxa · Sae Fora',
      htmlAttrs: { lang: 'gl' },
      link: [
        { rel: 'canonical', href: `https://saefora.com/rutas/${ROUTE_ID}/` },
        { rel: 'alternate', hreflang: 'es', href: `https://saefora.com/es/rutas/${ROUTE_ID}/` },
      ],
    })
  })

  it('names the Spanish route with reviewed text or the Galician fallback', () => {
    const reviewed = detailHead('es', { route: route(), publicationToken: TOKEN })
    const fallback = detailHead('es', { route: route({ name: { gl: 'Fervenza do Toxa' } }), publicationToken: TOKEN })

    expect(reviewed.title).toBe('Cascada del Toxa · Sae Fora')
    expect(fallback.title).toBe('Fervenza do Toxa · Sae Fora')
    expect(reviewed.link).toEqual([
      { rel: 'canonical', href: `https://saefora.com/es/rutas/${ROUTE_ID}/` },
      { rel: 'alternate', hreflang: 'gl', href: `https://saefora.com/rutas/${ROUTE_ID}/` },
    ])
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
