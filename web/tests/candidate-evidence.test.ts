import { describe, expect, it } from 'vitest'

import { isPresentedEvidence } from '../app/hikingevaluation/candidate-evidence'

// A candidate whose presented evidence covers every optional field and every
// discriminated observation and absence the contract defines.
function evidence() {
  return {
    indicators: [
      {
        indicator: 'precipitation', category: 'incomplete', worstKnown: 'favorable',
        worstObservation: {
          indicator: 'precipitation', category: 'favorable', pointOrder: 1, instant: '2026-10-04T09:00:00Z', value: 0,
        },
        absences: [{ indicator: 'precipitation', pointOrder: 2, instant: '2026-10-04T10:00:00Z', cause: 'source_absent' }],
      },
      {
        indicator: 'wind', category: 'mixed', worstKnown: 'mixed',
        worstObservation: {
          indicator: 'wind', category: 'mixed', pointOrder: 5, instant: '2026-10-04T11:00:00Z',
          value: 38.5, windDirectionDegrees: 270,
        },
        absences: [],
      },
      {
        indicator: 'temperature', category: 'favorable', worstKnown: 'favorable',
        worstObservation: {
          indicator: 'temperature', category: 'favorable', pointOrder: 1, instant: '2026-10-04T08:00:00.5Z', value: -2.5,
        },
        absences: [],
      },
      {
        indicator: 'daylight', category: 'incomplete',
        absences: [{ indicator: 'daylight', pointOrder: 1, solarDate: '2026-10-04', cause: 'not_attempted' }],
      },
    ],
    limitingCondition: {
      indicator: 'daylight', category: 'mixed', pointOrder: 1, instant: '2026-10-04T18:00:00Z',
      sunrise: '2026-10-04T06:30:00Z', sunset: '2026-10-04T18:10:00Z',
    },
    snowAbsences: [{ indicator: 'snow_level', pointOrder: 3, instant: '2026-10-04T09:00:00Z', cause: 'attempt_failed' }],
    snowReadings: [{ pointOrder: 3, instant: '2026-10-04T10:00:00Z', levelMeters: 1450 }],
    warnings: [{ code: 'snow_level_near_point', pointOrder: 3, instant: '2026-10-04T10:00:00Z', lowestLevelMeters: 1200 }],
  }
}

type Evidence = ReturnType<typeof evidence>
type Indicator = Evidence['indicators'][number]

function withIndicator(index: number, change: (indicator: Indicator) => Record<string, unknown>) {
  const value = evidence()
  return { ...value, indicators: value.indicators.map((item, i) => (i === index ? change(item) : item)) }
}

function withWorst(index: number, change: Record<string, unknown>) {
  return withIndicator(index, (item) => ({ ...item, worstObservation: { ...item.worstObservation, ...change } }))
}

function withAbsence(index: number, change: Record<string, unknown>) {
  return withIndicator(index, (item) => ({ ...item, absences: [{ ...item.absences[0], ...change }] }))
}

function withEvidence(change: Partial<Record<keyof Evidence, unknown>>) {
  return { ...evidence(), ...change }
}

describe('isPresentedEvidence', () => {
  it('recognizes complete evidence with every optional field', () => {
    expect(isPresentedEvidence(evidence())).toBe(true)
  })

  it('recognizes indicators without worst category or observation, and empty arrays', () => {
    const value = withEvidence({
      indicators: ['precipitation', 'wind', 'temperature', 'daylight']
        .map((indicator) => ({ indicator, category: 'incomplete', absences: [] })),
      limitingCondition: undefined,
      snowAbsences: [], snowReadings: [], warnings: [],
    })

    expect(isPresentedEvidence(value)).toBe(true)
  })

  it('recognizes every absence cause', () => {
    for (const cause of [
      'missing', 'source_absent', 'target_error', 'normalization_rejected', 'unprocessed', 'attempt_failed', 'not_attempted',
    ]) {
      expect(isPresentedEvidence(withAbsence(0, { cause }))).toBe(true)
    }
  })

  it('recognizes a wind observation without direction', () => {
    const value = withIndicator(1, (item) => ({
      ...item,
      worstObservation: Object.fromEntries(Object.entries(item.worstObservation!).filter(([key]) => key !== 'windDirectionDegrees')),
    }))

    expect(isPresentedEvidence(value)).toBe(true)
  })

  it('recognizes unfavourable daylight evidence without solar times, which the contract allows for the next UTC date', () => {
    const value = withEvidence({
      limitingCondition: { indicator: 'daylight', category: 'unfavorable', pointOrder: 1, instant: '2026-10-05T02:00:00Z' },
    })

    expect(isPresentedEvidence(value)).toBe(true)
  })

  it.each([
    ['a missing indicator list', withEvidence({ indicators: undefined })],
    ['three indicators', withEvidence({ indicators: evidence().indicators.slice(0, 3) })],
    ['five indicators', withEvidence({ indicators: [...evidence().indicators, evidence().indicators[0]] })],
    ['a duplicated indicator', withIndicator(1, () => evidence().indicators[0]!)],
    ['indicators out of contract order', withEvidence({ indicators: [...evidence().indicators].reverse() })],
    ['a non-object indicator', withIndicator(0, () => null as never)],
    ['an unknown indicator category', withIndicator(0, (item) => ({ ...item, category: 'stormy' }))],
    ['an incomplete worst category', withIndicator(0, (item) => ({ ...item, worstKnown: 'incomplete' }))],
    ['a null worst category', withIndicator(0, (item) => ({ ...item, worstKnown: null }))],
    ['a non-object worst observation', withIndicator(0, (item) => ({ ...item, worstObservation: 'heavy' }))],
    ['a worst observation of another indicator', withWorst(0, { indicator: 'wind' })],
    ['an observation with an incomplete category', withWorst(0, { category: 'incomplete' })],
    ['an observation point below 1', withWorst(0, { pointOrder: 0 })],
    ['an observation point above 5', withWorst(0, { pointOrder: 6 })],
    ['a fractional observation point', withWorst(0, { pointOrder: 1.5 })],
    ['an observation instant with an offset', withWorst(0, { instant: '2026-10-04T11:00:00+02:00' })],
    ['an impossible observation instant', withWorst(0, { instant: '2026-02-30T09:00:00Z' })],
    ['a textual observation value', withWorst(0, { value: '0' })],
    ['a missing observation value', withWorst(2, { value: undefined })],
    ['a non-finite observation value', withWorst(1, { value: Number.POSITIVE_INFINITY })],
    ['a non-finite wind direction', withWorst(1, { windDirectionDegrees: Number.NaN })],
    ['a textual wind direction', withWorst(1, { windDirectionDegrees: '270' })],
    ['a missing absence list', withIndicator(1, (item) => ({ ...item, absences: undefined }))],
    ['a non-object absence', withIndicator(0, (item) => ({ ...item, absences: [null] }))],
    ['an unknown absence cause', withAbsence(0, { cause: 'unknown' })],
    ['an absence of another indicator', withAbsence(0, { indicator: 'wind' })],
    ['a snow-level absence in a scored indicator', withAbsence(0, { indicator: 'snow_level' })],
    ['an absence point above 5', withAbsence(0, { pointOrder: 6 })],
    ['a malformed absence instant', withAbsence(0, { instant: 'later' })],
    ['a daylight absence without a solar date', withAbsence(3, { solarDate: undefined })],
    ['a daylight absence with an instant for a solar date', withAbsence(3, { solarDate: '2026-10-04T00:00:00Z' })],
    ['an impossible solar date', withAbsence(3, { solarDate: '2026-02-30' })],
    ['a missing principal sunset', withEvidence({ limitingCondition: { ...evidence().limitingCondition, sunset: undefined } })],
    ['a favourable principal daylight without solar times', withEvidence({
      limitingCondition: { indicator: 'daylight', category: 'favorable', pointOrder: 1, instant: '2026-10-04T18:00:00Z' },
    })],
    ['an unfavourable principal daylight with only a sunrise', withEvidence({
      limitingCondition: { indicator: 'daylight', category: 'unfavorable', pointOrder: 1, instant: '2026-10-05T02:00:00Z',
        sunrise: '2026-10-04T06:30:00Z' },
    })],
    ['a malformed principal sunrise', withEvidence({ limitingCondition: { ...evidence().limitingCondition, sunrise: '06:30' } })],
    ['a principal limit of an unknown indicator', withEvidence({ limitingCondition: { ...evidence().limitingCondition, indicator: 'snow' } })],
    ['a principal limit without its value', withEvidence({
      limitingCondition: { indicator: 'wind', category: 'mixed', pointOrder: 1, instant: '2026-10-04T09:00:00Z' },
    })],
    ['a non-object principal limit', withEvidence({ limitingCondition: 'wind' })],
    ['a missing snow-absence list', withEvidence({ snowAbsences: undefined })],
    ['a snow absence of a scored indicator', withEvidence({ snowAbsences: [{ ...evidence().snowAbsences[0], indicator: 'wind' }] })],
    ['a snow absence with an unknown cause', withEvidence({ snowAbsences: [{ ...evidence().snowAbsences[0], cause: 'snowed' }] })],
    ['a missing snow-reading list', withEvidence({ snowReadings: undefined })],
    ['a snow reading without a level', withEvidence({ snowReadings: [{ pointOrder: 3, instant: '2026-10-04T10:00:00Z' }] })],
    ['a snow reading with a point above 5', withEvidence({ snowReadings: [{ ...evidence().snowReadings[0], pointOrder: 6 }] })],
    ['a snow reading with a malformed instant', withEvidence({ snowReadings: [{ ...evidence().snowReadings[0], instant: 'x' }] })],
    ['a missing warning list', withEvidence({ warnings: undefined })],
    ['an unknown warning code', withEvidence({ warnings: [{ ...evidence().warnings[0], code: 'avalanche' }] })],
    ['a warning with a non-finite level', withEvidence({ warnings: [{ ...evidence().warnings[0], lowestLevelMeters: Number.NaN }] })],
    ['a warning with a fractional point', withEvidence({ warnings: [{ ...evidence().warnings[0], pointOrder: 2.5 }] })],
  ])('rejects %s', (_, value) => {
    expect(isPresentedEvidence(value as Record<string, unknown>)).toBe(false)
  })
})
