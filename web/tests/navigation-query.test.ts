import { describe, expect, it } from 'vitest'

import {
  catalogueLocationQuery,
  cataloguePath,
  detailLocationQuery,
  detailPath,
  recognizeCatalogueQuery,
  recognizeDetailDate,
} from '../app/routeexperience/navigation-query'
import { messages } from '../app/i18n/messages'

describe('recognizeCatalogueQuery', () => {
  it('applies no filter and rejects nothing when the query is empty', () => {
    expect(recognizeCatalogueQuery({})).toEqual({ filters: {}, rejected: [] })
  })

  it('recognizes a west,south,east,north bbox and a supported duration', () => {
    expect(recognizeCatalogueQuery({ bbox: '-8.75,42.1,-8.2,42.9', maxDurationMinutes: '240' })).toEqual({
      filters: { bbox: [-8.75, 42.1, -8.2, 42.9], maxDurationMinutes: 240 },
      rejected: [],
    })
  })

  it('accepts the coordinate range limits and exponent notation the API accepts', () => {
    expect(recognizeCatalogueQuery({ bbox: '-180,-90,180,90' }).filters.bbox).toEqual([-180, -90, 180, 90])
    expect(recognizeCatalogueQuery({ bbox: '1e-7,0,.5,1.' }).filters.bbox).toEqual([1e-7, 0, 0.5, 1])
  })

  it('accepts leading zeros in a supported duration, as the API does', () => {
    expect(recognizeCatalogueQuery({ maxDurationMinutes: '0120' }).filters.maxDurationMinutes).toBe(120)
  })

  it.each([
    ['empty', ''],
    ['valueless', null],
    ['three numbers', '-8,42,-7'],
    ['five numbers', '-8,42,-7,43,1'],
    ['an empty bound', '-8,,-7,43'],
    ['non-numeric', '-8,42,east,43'],
    ['whitespace', '-8, 42,-7,43'],
    ['hexadecimal', '0x1,42,2,43'],
    ['infinite', '-Infinity,42,-7,43'],
    ['NaN', 'NaN,42,-7,43'],
    ['west equal to east', '-8,42,-8,43'],
    ['west east of east', '-7,42,-8,43'],
    ['south north of north', '-8,43,-7,42'],
    ['crossing the antimeridian', '179,42,-179,43'],
    ['longitude beyond 180', '-181,42,-7,43'],
    ['latitude beyond 90', '-8,42,-7,90.5'],
    ['repeated', ['-8,42,-7,43', '-8,42,-7,43']],
  ])('rejects a %s bbox without losing a valid duration', (_, bbox) => {
    expect(recognizeCatalogueQuery({ bbox, maxDurationMinutes: '360' })).toEqual({
      filters: { maxDurationMinutes: 360 },
      rejected: ['bbox'],
    })
  })

  it.each([
    ['empty', ''],
    ['valueless', null],
    ['unsupported', '300'],
    ['zero', '0'],
    ['signed', '+240'],
    ['negative', '-240'],
    ['fractional', '240.0'],
    ['padded', ' 240'],
    ['repeated', ['240', '240']],
  ])('rejects a %s duration without losing a valid bbox', (_, maxDurationMinutes) => {
    expect(recognizeCatalogueQuery({ bbox: '-8,42,-7,43', maxDurationMinutes })).toEqual({
      filters: { bbox: [-8, 42, -7, 43] },
      rejected: ['maxDurationMinutes'],
    })
  })

  it('rejects both filters independently', () => {
    expect(recognizeCatalogueQuery({ bbox: 'x', maxDurationMinutes: 'y' })).toEqual({
      filters: {},
      rejected: ['bbox', 'maxDurationMinutes'],
    })
  })

  it('never turns unknown keys into filters', () => {
    expect(recognizeCatalogueQuery({ cursor: 'abc', limit: '5', date: '2026-10-05', utm: 'x' })).toEqual({
      filters: {},
      rejected: [],
    })
  })
})

describe('catalogueLocationQuery', () => {
  it('serializes only applied documented filters and omits defaults', () => {
    expect(catalogueLocationQuery({}, { bbox: [-8.75, 42.1, -8.2, 42.9], maxDurationMinutes: 480 })).toEqual({
      bbox: '-8.75,42.1,-8.2,42.9',
      maxDurationMinutes: '480',
    })
    expect(catalogueLocationQuery({}, {})).toEqual({})
  })

  it('round-trips through recognition', () => {
    const filters = { bbox: [1e-7, -0.5, 179.999999, 89.25] as const, maxDurationMinutes: 120 as const }

    expect(recognizeCatalogueQuery(catalogueLocationQuery({}, filters)).filters).toEqual(filters)
  })

  it('replaces malformed or repeated owned keys while preserving unrelated parameters', () => {
    const current = { bbox: ['x', 'y'], maxDurationMinutes: '0240', ref: 'newsletter', tags: ['a', 'b'] }

    expect(catalogueLocationQuery(current, { maxDurationMinutes: 240 })).toEqual({
      maxDurationMinutes: '240',
      ref: 'newsletter',
      tags: ['a', 'b'],
    })
  })
})

describe('recognizeDetailDate', () => {
  it('reports no date and no rejection when absent', () => {
    expect(recognizeDetailDate({})).toEqual({ date: undefined, rejected: false })
  })

  it.each(['2026-10-05', '2028-02-29', '2026-12-31', '2026-03-29'])('recognizes the real calendar date %s', (date) => {
    expect(recognizeDetailDate({ date })).toEqual({ date, rejected: false })
  })

  it.each([
    ['empty', ''],
    ['valueless', null],
    ['non-leap 29 February', '2026-02-29'],
    ['day 31 in a 30-day month', '2026-04-31'],
    ['month 13', '2026-13-01'],
    ['day zero', '2026-10-00'],
    ['unpadded', '2026-1-5'],
    ['an instant', '2026-10-05T00:00:00Z'],
    ['a slash date', '05/10/2026'],
    ['repeated', ['2026-10-05', '2026-10-05']],
  ])('rejects a %s date', (_, date) => {
    expect(recognizeDetailDate({ date })).toEqual({ date: undefined, rejected: true })
  })
})

describe('detailLocationQuery', () => {
  it('serializes the selected date and preserves unrelated parameters', () => {
    expect(detailLocationQuery({ date: 'bad', ref: 'share' }, '2026-10-06')).toEqual({ date: '2026-10-06', ref: 'share' })
  })

  it('omits the date when none is selected', () => {
    expect(detailLocationQuery({ date: ['a', 'b'] }, undefined)).toEqual({})
  })
})

describe('locale paths', () => {
  it('keeps Galician unprefixed and Spanish under /es/ with trailing slashes', () => {
    expect(cataloguePath('gl')).toBe('/rutas/')
    expect(cataloguePath('es')).toBe('/es/rutas/')
  })

  it('encodes the route id inside the locale detail path', () => {
    const id = '0f8d6c1e-2b4a-4c7e-9a3d-5e6f7a8b9c0d'

    expect(detailPath('gl', id)).toBe(`/rutas/${id}/`)
    expect(detailPath('es', 'a/b')).toBe('/es/rutas/a%2Fb/')
  })
})

describe('link notices', () => {
  it.each(['gl', 'es'] as const)('localizes every rejectable catalogue filter in %s', (locale) => {
    const { rejected } = recognizeCatalogueQuery({ bbox: 'x', maxDurationMinutes: 'y' })

    for (const parameter of rejected) {
      expect(messages[locale].catalogue.linkNotices[parameter]).toMatch(/\S/)
    }
  })
})
