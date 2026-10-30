import { describe, expect, it } from 'vitest'

import {
  addressLocationHash,
  hashWithoutDate,
  recognizeLocationLink,
  sharedLocationHash,
} from '../app/locationexperience/navigation-query'

const SANTIAGO = '#lat=42.8806&lon=-8.5457'

describe('recognizeLocationLink', () => {
  it.each([
    ['no fragment', ''],
    ['an empty fragment', '#'],
    ['only unknown entries', '#ref=feed&x'],
  ])('treats %s as a plain visit: no point, default duration, nothing to repair', (_case, hash) => {
    expect(recognizeLocationLink(hash)).toEqual({
      coordinate: undefined,
      durationHours: 2,
      date: undefined,
      corrections: [],
      repairedHash: undefined,
    })
  })

  it('recognizes a complete link without corrections or repair', () => {
    expect(recognizeLocationLink('#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22')).toEqual({
      coordinate: { latitude: 42.8806, longitude: -8.5457 },
      durationHours: 4,
      date: '2026-10-22',
      corrections: [],
      repairedHash: undefined,
    })
  })

  it('defaults an absent duration to 2 hours without a notice or repair', () => {
    const link = recognizeLocationLink(SANTIAGO)
    expect(link.durationHours).toBe(2)
    expect(link.corrections).toEqual([])
    expect(link.repairedHash).toBeUndefined()
  })

  it('keeps a well-formed point outside Galicia for the server to judge', () => {
    expect(recognizeLocationLink('#lat=40.4168&lon=-3.7038')).toMatchObject({
      coordinate: { latitude: 40.4168, longitude: -3.7038 },
      corrections: [],
      repairedHash: undefined,
    })
  })

  it('reads keys in any order and decodes percent-encoded keys and values', () => {
    expect(recognizeLocationLink('#durationHours=6&lon=%2D8.5457&l%61t=42.8806').coordinate)
      .toEqual({ latitude: 42.8806, longitude: -8.5457 })
  })

  it.each([
    ['the north limit', '#lat=90&lon=0', { latitude: 90, longitude: 0 }],
    ['the south limit with zero fractions', '#lat=-90.000000000000000&lon=0', { latitude: -90, longitude: 0 }],
    ['the east limit', '#lat=0&lon=180', { latitude: 0, longitude: 180 }],
    ['the west limit', '#lat=0&lon=-180.0', { latitude: 0, longitude: -180 }],
    ['fifteen fractional digits', '#lat=42.123456789012345&lon=-8.5', { latitude: 42.123456789012345, longitude: -8.5 }],
  ])('accepts %s', (_case, hash, coordinate) => {
    expect(recognizeLocationLink(hash).coordinate).toEqual(coordinate)
  })

  it.each([
    ['a latitude beyond 90', '#lat=90.5&lon=0'],
    ['a latitude whose written digits exceed 90 before rounding', '#lat=90.000000000000001&lon=0'],
    ['a longitude whose written digits exceed -180 before rounding', '#lat=0&lon=-180.000000000000001'],
    ['a three-digit latitude', '#lat=100&lon=0'],
    ['a longitude beyond 180', '#lat=0&lon=181'],
    ['a decimal comma', '#lat=42,8806&lon=-8.5457'],
    ['a plus sign', '#lat=%2B42.8806&lon=-8.5457'],
    ['a literal plus, decoded as a space', '#lat=+42.8806&lon=-8.5457'],
    ['an encoded space', '#lat=42.8806%20&lon=-8.5457'],
    ['exponent notation', '#lat=4.28806e1&lon=-8.5457'],
    ['Infinity', '#lat=Infinity&lon=-8.5457'],
    ['NaN', '#lat=NaN&lon=-8.5457'],
    ['hexadecimal', '#lat=0x2A&lon=-8.5457'],
    ['a trailing period', '#lat=42.&lon=-8.5457'],
    ['no integer digit', '#lat=.5&lon=-8.5457'],
    ['four integer digits', '#lat=0042.8&lon=-8.5457'],
    ['sixteen fractional digits', '#lat=42.1234567890123456&lon=-8.5457'],
    ['both axes in one value', '#lat=42.8806,-8.5457&lon=-8.5457'],
    ['an empty latitude', '#lat=&lon=-8.5457'],
    ['a valueless longitude', '#lat=42.8806&lon'],
    ['a repeated latitude', '#lat=42.8806&lat=42.8806&lon=-8.5457'],
    ['a missing longitude', '#lat=42.8806'],
    ['a missing latitude', '#lon=-8.5457'],
    ['a leading question mark on an axis key', '#?lat=42.8806&lon=-8.5457'],
  ])('rejects the whole point for %s', (_case, hash) => {
    const link = recognizeLocationLink(hash)
    expect(link.coordinate).toBeUndefined()
    expect(link.corrections).toContain('coordinate_invalid')
  })

  it('removes the point and its date but keeps a valid duration and unknown entries', () => {
    expect(recognizeLocationLink('#ref=a%20b&lat=42,88&lon=-8.5457&durationHours=4&date=2026-10-22&ref=c')).toEqual({
      coordinate: undefined,
      durationHours: 4,
      date: undefined,
      corrections: ['coordinate_invalid', 'date_without_point'],
      repairedHash: '#durationHours=4&ref=a%20b&ref=c',
    })
  })

  it('repairs an invalid duration alongside an invalid point', () => {
    expect(recognizeLocationLink('#lat=42.8806&durationHours=3')).toMatchObject({
      durationHours: 2,
      corrections: ['coordinate_invalid', 'duration_invalid'],
      repairedHash: '#durationHours=2',
    })
  })

  it('removes the whole fragment when a lone axis was its only content', () => {
    expect(recognizeLocationLink('#lat=42.8806').repairedHash).toBe('')
  })

  it.each([
    ['an unsupported value', '3'],
    ['zero-padded', '04'],
    ['a decimal', '4.0'],
    ['a unit suffix', '4h'],
    ['empty', ''],
  ])('repairs %s duration to 2 hours', (_case, value) => {
    expect(recognizeLocationLink(`${SANTIAGO}&durationHours=${value}`)).toMatchObject({
      coordinate: { latitude: 42.8806, longitude: -8.5457 },
      durationHours: 2,
      corrections: ['duration_invalid'],
      repairedHash: '#lat=42.8806&lon=-8.5457&durationHours=2',
    })
  })

  it.each([
    ['repeated', '#lat=42.8806&lon=-8.5457&durationHours=4&durationHours=6'],
    ['valueless', '#lat=42.8806&lon=-8.5457&durationHours'],
  ])('repairs a %s duration to 2 hours', (_case, hash) => {
    expect(recognizeLocationLink(hash)).toMatchObject({
      durationHours: 2,
      corrections: ['duration_invalid'],
      repairedHash: '#lat=42.8806&lon=-8.5457&durationHours=2',
    })
  })

  it('keeps a valid duration without a point as the initial duration, consulting nothing', () => {
    expect(recognizeLocationLink('#durationHours=6')).toEqual({
      coordinate: undefined,
      durationHours: 6,
      date: undefined,
      corrections: [],
      repairedHash: undefined,
    })
  })

  it('repairs an invalid duration without a point', () => {
    expect(recognizeLocationLink('#durationHours=3&ref=x')).toMatchObject({
      coordinate: undefined,
      durationHours: 2,
      corrections: ['duration_invalid'],
      repairedHash: '#durationHours=2&ref=x',
    })
  })

  it('removes a well-formed date that has no point, explaining why', () => {
    expect(recognizeLocationLink('#durationHours=4&date=2026-10-22')).toEqual({
      coordinate: undefined,
      durationHours: 4,
      date: undefined,
      corrections: ['date_without_point'],
      repairedHash: '#durationHours=4',
    })
  })

  it('reports a malformed date without a point as malformed', () => {
    expect(recognizeLocationLink('#date=2026-02-30')).toMatchObject({
      corrections: ['date_invalid'],
      repairedHash: '',
    })
  })

  it.each([
    ['a leap day in a leap year', '2024-02-29'],
    ['a leap day in a year divisible by 400', '2000-02-29'],
    ['the last day of a year', '2026-12-31'],
    ['a day in a year below 100', '0099-12-31'],
  ])('keeps %s pending the accepted availability', (_case, date) => {
    expect(recognizeLocationLink(`${SANTIAGO}&date=${date}`)).toMatchObject({
      date,
      corrections: [],
      repairedHash: undefined,
    })
  })

  it.each([
    ['a nonexistent day', '2026-02-30'],
    ['a leap day in a common year', '2025-02-29'],
    ['a leap day in a century year', '2100-02-29'],
    ['month 13', '2026-13-01'],
    ['day zero', '2026-10-00'],
    ['an unpadded month', '2026-1-05'],
    ['a two-digit year', '26-10-22'],
    ['a time of day', '2026-10-22T00:00'],
    ['slashes', '2026%2F10%2F22'],
    ['an empty value', ''],
  ])('removes %s while keeping the point and duration', (_case, date) => {
    expect(recognizeLocationLink(`${SANTIAGO}&durationHours=4&date=${date}`)).toMatchObject({
      coordinate: { latitude: 42.8806, longitude: -8.5457 },
      durationHours: 4,
      date: undefined,
      corrections: ['date_invalid'],
      repairedHash: '#lat=42.8806&lon=-8.5457&durationHours=4',
    })
  })

  it('removes a repeated date', () => {
    expect(recognizeLocationLink(`${SANTIAGO}&date=2026-10-22&date=2026-10-22`)).toMatchObject({
      date: undefined,
      corrections: ['date_invalid'],
      repairedHash: '#lat=42.8806&lon=-8.5457',
    })
  })

  it('writes owned fields first in canonical order and unknown entries verbatim after them', () => {
    expect(recognizeLocationLink('#x&lon=-8.54570&ref=a+b&lat=42.8806&ref=a%2Bb&durationHours=3&date=2026-10-22&?date=keep').repairedHash)
      .toBe('#lat=42.8806&lon=-8.5457&durationHours=2&date=2026-10-22&x&ref=a+b&ref=a%2Bb&?date=keep')
  })

  it('reports every correction in a stable order', () => {
    expect(recognizeLocationLink('#date=bad&durationHours=8&lon=1').corrections)
      .toEqual(['coordinate_invalid', 'duration_invalid', 'date_invalid'])
  })
})

describe('hashWithoutDate', () => {
  it('drops the date and keeps every other entry as written', () => {
    expect(hashWithoutDate('#lat=42.8806&lon=-8.5457&durationHours=4&date=2026-10-22&ref=a%20b&x&?date=keep'))
      .toBe('#lat=42.8806&lon=-8.5457&durationHours=4&ref=a%20b&x&?date=keep')
  })

  it('removes the fragment when the date was its only entry', () => {
    expect(hashWithoutDate('#date=2026-10-22')).toBe('')
  })

  it('leaves a fragment without a date unchanged', () => {
    expect(hashWithoutDate('#lat=42.8806&lon=-8.5457')).toBe('#lat=42.8806&lon=-8.5457')
  })
})

describe('addressLocationHash', () => {
  const COMPOSTELA = { latitude: 42.8806, longitude: -8.5457 }

  it('writes a confirmed selection into an empty fragment without a date', () => {
    expect(addressLocationHash('', { coordinate: COMPOSTELA, durationHours: 2 }))
      .toBe('#lat=42.8806&lon=-8.5457&durationHours=2')
  })

  it('replaces every owned field and removes a previous date on confirmation', () => {
    expect(addressLocationHash('#lat=43.1&lon=-7.2&durationHours=6&date=2026-10-22', { coordinate: COMPOSTELA, durationHours: 4 }))
      .toBe('#lat=42.8806&lon=-8.5457&durationHours=4')
  })

  it('writes an explicit date after the other owned fields', () => {
    expect(addressLocationHash('#lat=42.8806&lon=-8.5457&durationHours=2', { coordinate: COMPOSTELA, durationHours: 2, date: '2026-10-23' }))
      .toBe('#lat=42.8806&lon=-8.5457&durationHours=2&date=2026-10-23')
  })

  it('keeps unrelated entries exactly as written after the owned fields', () => {
    expect(addressLocationHash('#x&ref=a+b&lat=1&ref=a%2Bb&?date=keep&note=', { coordinate: COMPOSTELA, durationHours: 6 }))
      .toBe('#lat=42.8806&lon=-8.5457&durationHours=6&x&ref=a+b&ref=a%2Bb&?date=keep&note=')
  })

  it.each([
    ['repeated', '#date=2026-10-22&date=2026-10-23&lat=1&lat=2'],
    ['valueless or empty', '#date&lon=&durationHours'],
    ['percent-encoded', '#%64ate=2026-10-22&l%61t=1&%6Con=2'],
    ['malformed', '#lat=1,5&lon=abc&durationHours=8&date=2026-02-30'],
    ['a lone axis', '#lon=-8.5'],
  ])('drops %s owned keys instead of duplicating them', (_, hash) => {
    expect(addressLocationHash(hash, { coordinate: COMPOSTELA, durationHours: 2 }))
      .toBe('#lat=42.8806&lon=-8.5457&durationHours=2')
  })

  it('writes the confirmed number as plain decimal text without rounding', () => {
    expect(addressLocationHash('#keep', { coordinate: { latitude: 1e-7, longitude: 179.12345678901235 }, durationHours: 2 }))
      .toBe('#lat=0.0000001&lon=179.12345678901235&durationHours=2&keep')
  })

  it('accepts a fragment without its leading hash', () => {
    expect(addressLocationHash('ref=1&date=2026-10-22', { coordinate: COMPOSTELA, durationHours: 2 }))
      .toBe('#lat=42.8806&lon=-8.5457&durationHours=2&ref=1')
  })

  it('round-trips through recognition without corrections', () => {
    const written = addressLocationHash('#ref=1', { coordinate: COMPOSTELA, durationHours: 4, date: '2026-10-23' })
    expect(recognizeLocationLink(written)).toMatchObject({
      coordinate: COMPOSTELA,
      durationHours: 4,
      date: '2026-10-23',
      corrections: [],
      repairedHash: undefined,
    })
  })
})

describe('sharedLocationHash', () => {
  it('serializes the point and duration in canonical order', () => {
    expect(sharedLocationHash({ coordinate: { latitude: 42.8806, longitude: -8.5457 }, durationHours: 4 }))
      .toBe('#lat=42.8806&lon=-8.5457&durationHours=4')
  })

  it('appends a displayed day', () => {
    expect(sharedLocationHash({ coordinate: { latitude: 42.8806, longitude: -8.5457 }, durationHours: 2, date: '2026-10-22' }))
      .toBe('#lat=42.8806&lon=-8.5457&durationHours=2&date=2026-10-22')
  })

  it.each([
    [1e-7, '0.0000001'],
    [-1e-15, '-0.000000000000001'],
    [-0.00000123, '-0.00000123'],
    [90, '90'],
    [-180, '-180'],
    [179.12345678901235, '179.12345678901235'],
  ])('writes %d as plain decimal text with a period', (latitude, text) => {
    expect(sharedLocationHash({ coordinate: { latitude, longitude: 0 }, durationHours: 2 }))
      .toBe(`#lat=${text}&lon=0&durationHours=2`)
  })

  it.each([
    '0.000000000000001',
    '-0.0000001',
    '89.999999999999999',
    '-179.123456789012345',
    '42.880600000000001',
    '-8.1',
  ])('round-trips the confirmed number for %s', (text) => {
    const confirmed = Number(text)
    const shared = sharedLocationHash({ coordinate: { latitude: 0.5, longitude: confirmed }, durationHours: 6 })
    expect(recognizeLocationLink(shared)).toMatchObject({
      coordinate: { latitude: 0.5, longitude: confirmed },
      durationHours: 6,
      corrections: [],
    })
  })
})
