import { describe, expect, it } from 'vitest'

import { readStaticListing } from '../app/routeexperience/static-listing'

const FIRST = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'
const SECOND = '7e9d1c3b-5a2f-4e6d-8c0b-1a3f5e7d9b22'

function input(id: string, name: object) {
  return JSON.stringify({
    route: {
      id,
      name,
      shortDescription: { gl: 'Descrición privada do listado' },
      distanceMeters: 12345,
      ascentMeters: 846,
      intendedDurationMinutes: 220,
      rights: { author: 'A', source: 'S', rightsBasis: 'license', publicAttribution: 'Atribución' },
      accessReviewedOn: '2026-09-05',
      evaluationPoints: [],
      track: { type: 'LineString', coordinates: [[-8.21, 42.69], [-8.2, 42.7]] },
    },
    publicationToken: 'A'.repeat(43),
  })
}

describe('readStaticListing', () => {
  it('keeps only the identity, name and magnitudes of every route in the given order', async () => {
    const inputs = new Map([[FIRST, input(FIRST, { gl: 'Fervenza', es: 'Cascada' })], [SECOND, input(SECOND, { gl: 'Muíños' })]])

    expect(await readStaticListing(async () => inputs)).toEqual([
      { id: FIRST, name: { gl: 'Fervenza', es: 'Cascada' }, distanceMeters: 12345, ascentMeters: 846, intendedDurationMinutes: 220 },
      { id: SECOND, name: { gl: 'Muíños' }, distanceMeters: 12345, ascentMeters: 846, intendedDurationMinutes: 220 },
    ])
  })

  it('keeps the readable name of a stage beside the source name, without its Camiño', async () => {
    const stage = JSON.parse(input(FIRST, { text: 'A_RÚA-QUIROGA', lang: 'und' }))
    const licensed = { license: 'L', licenseUrl: 'https://license.example', attribution: 'A' }
    Object.assign(stage.route, {
      origin: 'synced',
      displayName: 'A Rúa – Quiroga',
      camino: 'inverno',
      source: {
        ...licensed, provider: 'xunta', url: 'https://source.example', attributionUrl: 'https://source.example',
        extractedOn: '2026-11-20', updatedOn: '2026-11-20', updatedOnKind: 'extraction', durationKind: 'estimated',
        elevationSource: { ...licensed, model: 'M' },
      },
    })

    expect(await readStaticListing(async () => new Map([[FIRST, JSON.stringify(stage)]]))).toEqual([{
      id: FIRST, name: { text: 'A_RÚA-QUIROGA', lang: 'und' }, displayName: 'A Rúa – Quiroga',
      distanceMeters: 12345, ascentMeters: 846, intendedDurationMinutes: 220,
    }])
  })

  it('has no listing without generation input or routes', async () => {
    expect(await readStaticListing(async () => undefined)).toBeNull()
    expect(await readStaticListing(async () => new Map())).toBeNull()
  })

  it.each([['malformed JSON', '{'], ['another route', input(SECOND, { gl: 'Outra' })]])('fails generation on %s', async (_, content) => {
    await expect(readStaticListing(async () => new Map([[FIRST, content]]))).rejects.toThrow(`invalid route detail generation input for ${FIRST}`)
  })
})
