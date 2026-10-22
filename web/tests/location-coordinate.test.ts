import { describe, expect, it } from 'vitest'

import { parseCoordinate, parseCoordinateField } from '../app/locationexperience/coordinate-input'

describe('parseCoordinateField', () => {
  it.each([
    ['42,8806', 'latitude', 42.8806],
    ['42.8806', 'latitude', 42.8806],
    ['-8,5457', 'longitude', -8.5457],
    ['  -8.5457\t', 'longitude', -8.5457],
    ['0', 'latitude', 0],
    ['7', 'longitude', 7],
    ['90', 'latitude', 90],
    ['-90', 'latitude', -90],
    ['90,000000000000000', 'latitude', 90],
    ['180', 'longitude', 180],
    ['-180.0', 'longitude', -180],
    ['-123,123456789012345', 'longitude', -123.123456789012345],
    ['042,5', 'latitude', 42.5],
  ] as const)('accepts %j as %s %d', (text, axis, value) => {
    expect(parseCoordinateField(text, axis)).toEqual({ ok: true, value })
  })

  it('reads a comma and a period as the same decimal separator', () => {
    expect(parseCoordinateField('42,123456789012345', 'latitude'))
      .toEqual(parseCoordinateField('42.123456789012345', 'latitude'))
  })

  it.each(['', '   ', '\t\n'])('reports an empty field for %j', (text) => {
    expect(parseCoordinateField(text, 'latitude')).toEqual({ ok: false, error: 'empty' })
  })

  it.each([
    '42,880.6',
    '42.880,6',
    '42,,8',
    '42..8',
    '1,234,5',
    '1.234.5',
    '4e1',
    '42E0',
    '+42',
    '--42',
    '- 42',
    '.5',
    ',5',
    '42.',
    '42,',
    '1234',
    '42,1234567890123456',
    '42°',
    "42°52'50\"N",
    '42 52 50',
    '42N',
    'NaN',
    'Infinity',
    '-Infinity',
    '0x2A',
    '٤٢',
    '42,8806 -8,5457',
  ])('rejects the malformed value %j', (text) => {
    expect(parseCoordinateField(text, 'latitude')).toEqual({ ok: false, error: 'malformed' })
  })

  it('bounds the trimmed value to twenty characters', () => {
    expect(parseCoordinateField('-123,1234567890123456', 'longitude')).toEqual({ ok: false, error: 'malformed' })
    expect(parseCoordinateField('   -123,123456789012345   ', 'longitude')).toEqual({ ok: true, value: -123.123456789012345 })
  })

  it.each([
    ['90,000000000000001', 'latitude'],
    ['-90.1', 'latitude'],
    ['91', 'latitude'],
    ['180,000000000000001', 'longitude'],
    ['-180.5', 'longitude'],
    ['999', 'longitude'],
  ] as const)('rejects %j outside the %s range', (text, axis) => {
    expect(parseCoordinateField(text, axis)).toEqual({ ok: false, error: 'out_of_range' })
  })

  it('applies the range of the named axis only', () => {
    expect(parseCoordinateField('120', 'longitude')).toEqual({ ok: true, value: 120 })
    expect(parseCoordinateField('120', 'latitude')).toEqual({ ok: false, error: 'out_of_range' })
  })
})

describe('parseCoordinate', () => {
  it('returns the confirmed coordinate when both fields are valid', () => {
    expect(parseCoordinate('42,8806', '-8,5457')).toEqual({
      ok: true,
      coordinate: { latitude: 42.8806, longitude: -8.5457 },
    })
  })

  it('never swaps axes or corrects signs', () => {
    // Syntactically valid; the server rejects it as outside Galicia.
    expect(parseCoordinate('-8,5457', '42,8806')).toEqual({
      ok: true,
      coordinate: { latitude: -8.5457, longitude: 42.8806 },
    })
    expect(parseCoordinate('42,8806', '8,5457')).toEqual({
      ok: true,
      coordinate: { latitude: 42.8806, longitude: 8.5457 },
    })
  })

  it('does not swap a longitude that only fits the latitude range', () => {
    expect(parseCoordinate('-8,5457', '142')).toEqual({ ok: true, coordinate: { latitude: -8.5457, longitude: 142 } })
    expect(parseCoordinate('142', '-8,5457')).toEqual({ ok: false, errors: { latitude: 'out_of_range' } })
  })

  it('reports each invalid field by its own identifier', () => {
    expect(parseCoordinate('', '4e1')).toEqual({ ok: false, errors: { latitude: 'empty', longitude: 'malformed' } })
    expect(parseCoordinate('42,8806', '')).toEqual({ ok: false, errors: { longitude: 'empty' } })
  })
})
