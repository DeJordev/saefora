import { describe, expect, it } from 'vitest'

import { isPresentedLocationEvidence } from '../app/locationexperience/location-condition-evidence'

// A location candidate whose evidence covers every optional field, all at the
// location's only evaluation point.
function evidence() {
  return {
    indicators: [
      {
        indicator: 'precipitation', category: 'incomplete', worstKnown: 'favorable',
        worstObservation: {
          indicator: 'precipitation', category: 'favorable', pointOrder: 1, instant: '2026-10-21T09:00:00Z', value: 0,
        },
        absences: [{ indicator: 'precipitation', pointOrder: 1, instant: '2026-10-21T10:00:00Z', cause: 'source_absent' }],
      },
      {
        indicator: 'wind', category: 'mixed', worstKnown: 'mixed',
        worstObservation: {
          indicator: 'wind', category: 'mixed', pointOrder: 1, instant: '2026-10-21T11:00:00Z',
          value: 38.5, windDirectionDegrees: 270,
        },
        absences: [],
      },
      {
        indicator: 'temperature', category: 'favorable', worstKnown: 'favorable',
        worstObservation: {
          indicator: 'temperature', category: 'favorable', pointOrder: 1, instant: '2026-10-21T08:00:00.5Z', value: -2.5,
        },
        absences: [],
      },
      {
        indicator: 'daylight', category: 'mixed', worstKnown: 'mixed',
        worstObservation: {
          indicator: 'daylight', category: 'mixed', pointOrder: 1, instant: '2026-10-21T18:00:00Z',
          sunrise: '2026-10-21T07:21:00Z', sunset: '2026-10-21T18:24:00Z',
        },
        absences: [{ indicator: 'daylight', pointOrder: 1, solarDate: '2026-10-22', cause: 'not_attempted' }],
      },
    ],
    limitingCondition: {
      indicator: 'wind', category: 'mixed', pointOrder: 1, instant: '2026-10-21T11:00:00Z',
      value: 38.5, windDirectionDegrees: 270,
    },
    snowAbsences: [{ indicator: 'snow_level', pointOrder: 1, instant: '2026-10-21T09:00:00Z', cause: 'attempt_failed' }],
    snowReadings: [{ pointOrder: 1, instant: '2026-10-21T10:00:00Z', levelMeters: 1450 }],
    warnings: [{ code: 'snow_level_near_point', pointOrder: 1, instant: '2026-10-21T10:00:00Z', lowestLevelMeters: 1200 }],
  }
}

type Evidence = ReturnType<typeof evidence>
type Indicator = Evidence['indicators'][number]
type Fields = Record<string, unknown>

function withIndicator(index: number, change: (indicator: Indicator) => Fields) {
  const value = evidence()
  return { ...value, indicators: value.indicators.map((item, i) => (i === index ? change(item) : item)) }
}

function withWorst(index: number, change: Fields) {
  return withIndicator(index, (item) => ({ ...item, worstObservation: { ...item.worstObservation, ...change } }))
}

function withAbsence(index: number, change: Fields) {
  return withIndicator(index, (item) => ({ ...item, absences: [{ ...item.absences[0], ...change }] }))
}

function withEvidence(change: Partial<Record<keyof Evidence, unknown>>) {
  return { ...evidence(), ...change }
}

function withFirst(field: 'snowAbsences' | 'snowReadings' | 'warnings', change: Fields) {
  const value = evidence()
  return { ...value, [field]: [{ ...value[field][0], ...change }] }
}

describe('isPresentedLocationEvidence', () => {
  it('recognizes complete single-point evidence without changing it', () => {
    const value = evidence()

    expect(isPresentedLocationEvidence(value)).toBe(true)
    expect(value).toEqual(evidence())
  })

  it('recognizes indicators without worst category or observation, and empty arrays', () => {
    const value = withEvidence({
      indicators: ['precipitation', 'wind', 'temperature', 'daylight']
        .map((indicator) => ({ indicator, category: 'incomplete', absences: [] })),
      limitingCondition: undefined,
      snowAbsences: [], snowReadings: [], warnings: [],
    })

    expect(isPresentedLocationEvidence(value)).toBe(true)
  })

  it.each(['favorable', 'mixed', 'unfavorable', 'incomplete'])('recognizes a %s indicator category', (category) => {
    expect(isPresentedLocationEvidence(withIndicator(1, (item) => ({ ...item, category })))).toBe(true)
  })

  it('recognizes an unfavourable daylight observation that reaches the next UTC date without solar times', () => {
    const value = withWorst(3, { category: 'unfavorable', sunrise: undefined, sunset: undefined })

    expect(isPresentedLocationEvidence(value)).toBe(true)
  })

  it.each([
    ['a precipitation worst observation', withWorst(0, { pointOrder: 2 })],
    ['a wind worst observation', withWorst(1, { pointOrder: 3 })],
    ['a temperature worst observation', withWorst(2, { pointOrder: 4 })],
    ['a daylight worst observation', withWorst(3, { pointOrder: 5 })],
    ['a precipitation absence', withAbsence(0, { pointOrder: 2 })],
    ['a wind absence', withIndicator(1, (item) => ({
      ...item, absences: [{ indicator: 'wind', pointOrder: 2, instant: '2026-10-21T10:00:00Z', cause: 'missing' }],
    }))],
    ['a daylight absence', withAbsence(3, { pointOrder: 2 })],
    ['the principal limit', withEvidence({ limitingCondition: { ...evidence().limitingCondition, pointOrder: 2 } })],
    ['a snow absence', withFirst('snowAbsences', { pointOrder: 2 })],
    ['a snow reading', withFirst('snowReadings', { pointOrder: 2 })],
    ['a snow warning', withFirst('warnings', { pointOrder: 2 })],
    ['a later item of a supplied list', withEvidence({
      snowReadings: [...evidence().snowReadings, { pointOrder: 2, instant: '2026-10-21T11:00:00Z', levelMeters: 1500 }],
    })],
  ])('refuses %s at a second point', (_, value) => {
    expect(isPresentedLocationEvidence(value)).toBe(false)
  })

  it.each([
    ['point zero', withWorst(0, { pointOrder: 0 })],
    ['a fractional point', withFirst('snowReadings', { pointOrder: 1.5 })],
    ['a textual point', withFirst('warnings', { pointOrder: '1' })],
    ['a missing point', withAbsence(0, { pointOrder: undefined })],
  ])('refuses %s', (_, value) => {
    expect(isPresentedLocationEvidence(value)).toBe(false)
  })

  it.each([
    ['a missing indicator', withEvidence({ indicators: evidence().indicators.slice(0, 3) })],
    ['an extra indicator', withEvidence({ indicators: [...evidence().indicators, evidence().indicators[0]] })],
    ['reordered indicators', withEvidence({ indicators: [...evidence().indicators].reverse() })],
    ['non-array indicators', withEvidence({ indicators: {} })],
    ['missing indicators', withEvidence({ indicators: undefined })],
    ['an unknown indicator category', withIndicator(0, (item) => ({ ...item, category: 'good' }))],
    ['an unknown worst category', withIndicator(1, (item) => ({ ...item, worstKnown: 'incomplete' }))],
    ['an unknown observation category', withWorst(1, { category: 'incomplete' })],
    ['an unknown absence cause', withAbsence(0, { cause: 'offline' })],
    ['a missing absence list', withIndicator(1, (item) => ({ ...item, absences: undefined }))],
    ['an observation of another indicator', withWorst(0, { indicator: 'wind' })],
    ['an absence of another indicator', withAbsence(0, { indicator: 'temperature' })],
    ['a limit of an unknown indicator', withEvidence({ limitingCondition: { ...evidence().limitingCondition, indicator: 'snow_level' } })],
    ['a snow absence of another owner', withFirst('snowAbsences', { indicator: 'wind' })],
    ['an unknown warning code', withFirst('warnings', { code: 'snow' })],
    ['an infinite value', withWorst(0, { value: Number.POSITIVE_INFINITY })],
    ['a NaN wind direction', withWorst(1, { windDirectionDegrees: Number.NaN })],
    ['a textual temperature', withWorst(2, { value: '-2.5' })],
    ['an infinite snow level', withFirst('snowReadings', { levelMeters: Number.NEGATIVE_INFINITY })],
    ['a NaN warning level', withFirst('warnings', { lowestLevelMeters: Number.NaN })],
    ['an impossible instant', withWorst(0, { instant: '2026-02-30T09:00:00Z' })],
    ['a local instant', withAbsence(0, { instant: '2026-10-21T12:00:00+02:00' })],
    ['an invalid sunrise', withWorst(3, { sunrise: '07:21' })],
    ['a daylight observation with only a sunset', withWorst(3, { sunrise: undefined })],
    ['a mixed daylight observation without solar times', withWorst(3, { sunrise: undefined, sunset: undefined })],
    ['an impossible solar date', withAbsence(3, { solarDate: '2026-02-30' })],
    ['a solar instant instead of a date', withAbsence(3, { solarDate: '2026-10-22T00:00:00Z' })],
    ['missing snow absences', withEvidence({ snowAbsences: undefined })],
    ['non-array snow readings', withEvidence({ snowReadings: null })],
    ['missing warnings', withEvidence({ warnings: undefined })],
    ['a non-object snow reading', withEvidence({ snowReadings: [1450] })],
  ])('refuses %s', (_, value) => {
    expect(isPresentedLocationEvidence(value)).toBe(false)
  })
})
