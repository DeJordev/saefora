import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { requestLocationEvaluation } from '../app/locationexperience/location-request'
import type { CandidateWindow, LocationDurationHours, LocationEvaluationOutcome } from '../generated/types.gen'
import { consultedAt, evaluationRequest, fixedNow } from './support/location-answers'
import type { LocationAnswer } from './support/location-answers'
import {
  coordinateAnswer,
  coordinateRequest,
  essentialEvaluation,
  noFavourableEvaluation,
  oldPartialEvaluation,
  pointA,
  pointB,
  pointBEvaluation,
  refreshedAt,
  refreshedEvaluation,
  refreshedNoHorizonEvaluation,
  timeline,
} from './support/location-coordinate-answers'

const HOUR_MS = 3_600_000
const DURATIONS: LocationDurationHours[] = [2, 4, 6]
const TIMELINES = ['midnight', 'autumn', 'spring'] as const

let posted: unknown[]

/** Answers the next request as the scripted API would and records its payload. */
function answerWith(answer: LocationAnswer<unknown>) {
  vi.stubGlobal('fetch', async (request: Request) => {
    posted.push(await request.json())
    return new Response(JSON.stringify(answer.body), { status: answer.status, headers: { 'Content-Type': 'application/json' } })
  })
}

function consult({ latitude, longitude, durationHours } = coordinateRequest(pointA)) {
  return requestLocationEvaluation({ latitude, longitude }, new AbortController().signal, durationHours)
}

/** Candidates of a ready outcome; any other outcome is a test error. */
function candidatesOf(evaluation: LocationEvaluationOutcome): CandidateWindow[] {
  if (evaluation.status !== 'ready') {
    throw new Error(`expected a ready evaluation, got ${evaluation.status}`)
  }
  return evaluation.candidates
}

const starts = (candidates: CandidateWindow[]) => candidates.map((candidate) => candidate.start)

/** Wall-clock date, hour and UTC offset in Europe/Madrid, read from the platform's time zone data. */
function madrid(instant: string) {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Europe/Madrid',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    hourCycle: 'h23',
    timeZoneName: 'longOffset',
  }).formatToParts(new Date(instant))
  const part = (type: Intl.DateTimeFormatPartTypes) => parts.find((item) => item.type === type)!.value
  return { date: `${part('year')}-${part('month')}-${part('day')}`, hour: part('hour'), offset: part('timeZoneName') }
}

/** Great-circle distance in metres. */
function distanceMetres(a: { latitude: number, longitude: number }, b: { latitude: number, longitude: number }) {
  const radians = (degrees: number) => degrees * Math.PI / 180
  const dLat = radians(b.latitude - a.latitude)
  const dLon = radians(b.longitude - a.longitude)
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(radians(a.latitude)) * Math.cos(radians(b.latitude)) * Math.sin(dLon / 2) ** 2
  return 2 * 6_371_000 * Math.asin(Math.sqrt(h))
}

beforeEach(() => {
  posted = []
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('coordinate scenario answers at the request boundary', () => {
  const scenarios = [
    ...DURATIONS.map((hours) => [`essential ${hours} h`, coordinateRequest(pointA, hours), () => essentialEvaluation(hours)] as const),
    ...DURATIONS.map((hours) => [`point B ${hours} h`, coordinateRequest(pointB, hours), () => pointBEvaluation(hours)] as const),
    ['old and partial', coordinateRequest(pointA), oldPartialEvaluation] as const,
    ['no favourable', coordinateRequest(pointA), noFavourableEvaluation] as const,
  ]

  it.each(scenarios)('the consultation accepts the %s answer', async (_name, request, evaluation) => {
    const answer = coordinateAnswer(request, evaluation())
    answerWith(answer)

    expect(await consult(request)).toEqual({ kind: 'evaluated', response: answer.body })
    expect(posted).toEqual([request])
  })

  it.each([
    ['ready', refreshedEvaluation],
    ['empty', refreshedNoHorizonEvaluation],
  ] as const)('the consultation accepts the %s refreshed answer', async (_name, evaluation) => {
    const answer = coordinateAnswer(coordinateRequest(pointA), evaluation(), refreshedAt)
    answerWith(answer)

    expect(await consult()).toEqual({ kind: 'evaluated', response: answer.body })
    expect(answer.body.consultedAt).toBe('2026-10-21T08:00:02Z')
  })

  it.each(TIMELINES)('the consultation accepts the %s timeline', async (name) => {
    const { request, answer } = timeline(name)
    answerWith(answer)

    expect(await consult(request)).toEqual({ kind: 'evaluated', response: answer.body })
    expect(posted).toEqual([request])
  })
})

describe('points and durations', () => {
  it('keeps point A as the established example and B a distinct coordinate', () => {
    const { latitude, longitude } = evaluationRequest()

    expect(pointA).toEqual({ latitude, longitude })
    expect(pointB).toEqual({ latitude: 43.0121, longitude: -7.5558 })
    expect(coordinateRequest(pointB, 4)).toEqual({ latitude: 43.0121, longitude: -7.5558, durationHours: 4 })
  })

  it.each([
    [2, ['2026-10-21', '2026-10-22']],
    [4, ['2026-10-21', '2026-10-22']],
    [6, ['2026-10-21']],
  ] as const)('offers the essential %i-hour windows on %j', (hours, days) => {
    const candidates = candidatesOf(essentialEvaluation(hours))

    expect([...new Set(starts(candidates).map((start) => start.slice(0, 10)))]).toEqual(days)
    for (const { start, end } of candidates) {
      expect(Date.parse(end) - Date.parse(start)).toBe(hours * HOUR_MS)
    }
  })

  it('answers B with its own point and weather, never A\'s', () => {
    const a = essentialEvaluation(2)
    const b = pointBEvaluation(2)
    const temperatures = (evaluation: LocationEvaluationOutcome) => candidatesOf(evaluation)
      .map(({ indicators: [, , temperature] }) => (
        temperature.worstObservation?.indicator === 'temperature' ? temperature.worstObservation.value : undefined
      ))

    expect(b.status === 'ready' && b.point.forecastCoordinate).toEqual(pointB)
    expect(starts(candidatesOf(b))).toEqual(['2026-10-22T09:00:00Z', '2026-10-22T11:00:00Z'])
    expect(temperatures(b)).toEqual([9.5, 10.5])
    expect(temperatures(a).filter((value) => temperatures(b).includes(value))).toEqual([])
    expect(starts(candidatesOf(a)).filter((start) => starts(candidatesOf(b)).includes(start))).toEqual([])
  })
})

describe('categories, availability and provenance', () => {
  it('presents every category from an old run at an adjusted, partially effective point', () => {
    const evaluation = oldPartialEvaluation()
    if (evaluation.status !== 'ready') {
      throw new Error('expected ready')
    }
    const { forecast, point, candidates } = evaluation

    expect(new Set(candidates.map((candidate) => candidate.category)))
      .toEqual(new Set(['favorable', 'mixed', 'unfavorable', 'incomplete']))
    expect(candidates.find((candidate) => candidate.category === 'incomplete')!.indicators[0].absences).toHaveLength(1)
    expect(forecast).toMatchObject({ referenceTime: '2026-10-19T12:00:00Z', runAgeSeconds: 154_802 })
    expect(forecast.warnings).toEqual([{ code: 'stale_run', ageSeconds: 154_802 }])
    expect(point.forecastCoordinate).not.toEqual(pointA)
    expect(distanceMetres(pointA, point.forecastCoordinate)).toBeLessThan(354)
    expect(point.effectivePoints.map((effective) => effective.variable)).toEqual(['air_temperature', 'wind_speed'])
  })

  it('lists candidates although none is favourable', () => {
    const categories = candidatesOf(noFavourableEvaluation()).map((candidate) => candidate.category)

    expect(categories).toEqual(['mixed', 'unfavorable', 'incomplete'])
  })

  it('refreshes from a newer run with only windows after the new consultation', () => {
    const ready = refreshedEvaluation()
    const empty = refreshedNoHorizonEvaluation()

    expect(Date.parse(refreshedAt)).toBeGreaterThan(Date.parse(consultedAt))
    for (const evaluation of [ready, empty]) {
      expect(evaluation.status !== 'no_forecast' || evaluation.reason === 'no_horizon').toBe(true)
      expect('forecast' in evaluation && evaluation.forecast).toMatchObject({
        referenceTime: '2026-10-21T06:00:00Z',
        runAgeSeconds: 7_202,
        warnings: [],
      })
    }
    expect(starts(candidatesOf(ready))).toEqual(starts(candidatesOf(essentialEvaluation(2))).slice(1))
    expect(empty).toMatchObject({ status: 'no_forecast', reason: 'no_horizon', candidates: [] })
  })
})

describe('local calendar timelines', () => {
  it.each(TIMELINES)('keeps the %s browser clock, consultation, run and windows coherent', (name) => {
    const { browserNow, answer } = timeline(name)
    const { consultedAt: consulted, evaluation } = answer.body
    const candidates = candidatesOf(evaluation)
    if (evaluation.status !== 'ready') {
      throw new Error('expected ready')
    }

    expect(Date.parse(consulted) - Date.parse(browserNow)).toBe(2_000)
    expect(Date.parse(evaluation.forecast.referenceTime)).toBeLessThan(Date.parse(consulted))
    expect(evaluation.forecast.runAgeSeconds * 1000).toBe(Date.parse(consulted) - Date.parse(evaluation.forecast.referenceTime))
    expect(Date.parse(candidates[0]!.start)).toBeGreaterThan(Date.parse(consulted))
    expect(madrid(candidates[0]!.start).date).toBe(madrid(consulted).date)
  })

  it('groups windows by the Madrid day, across local midnight and a crossing end date', () => {
    const candidates = candidatesOf(timeline('midnight').answer.body.evaluation)

    expect(timeline('midnight').browserNow).toBe(fixedNow)
    expect(starts(candidates)).toEqual(['2026-10-21T19:00:00Z', '2026-10-21T21:00:00Z', '2026-10-21T22:00:00Z', '2026-10-22T08:00:00Z'])
    expect(candidates.map((candidate) => madrid(candidate.start).date)).toEqual(['2026-10-21', '2026-10-21', '2026-10-22', '2026-10-22'])
    expect(madrid(candidates[1]!.end).date).toBe('2026-10-22')
  })

  it('offers the repeated autumn hour as two instants with distinct offsets', () => {
    const candidates = candidatesOf(timeline('autumn').answer.body.evaluation)
    const repeated = candidates.filter((candidate) => madrid(candidate.start).hour === '02')

    expect(repeated.map((candidate) => candidate.start)).toEqual(['2026-10-25T00:00:00Z', '2026-10-25T01:00:00Z'])
    expect(repeated.map((candidate) => madrid(candidate.start).offset)).toEqual(['GMT+02:00', 'GMT+01:00'])
    expect(repeated.map((candidate) => madrid(candidate.end).hour)).toEqual(['03', '04'])
  })

  it('skips the missing spring hour without inventing one', () => {
    const candidates = candidatesOf(timeline('spring').answer.body.evaluation)

    expect(starts(candidates).slice(0, 3)).toEqual(['2026-03-29T00:00:00Z', '2026-03-29T01:00:00Z', '2026-03-29T02:00:00Z'])
    expect(candidates.map((candidate) => madrid(candidate.start).hour)).toEqual(['01', '03', '04', '11'])
    expect(candidates.map((candidate) => madrid(candidate.start).offset))
      .toEqual(['GMT+01:00', 'GMT+02:00', 'GMT+02:00', 'GMT+02:00'])
  })

  it.each(TIMELINES)('orders the %s windows chronologically, each lasting its duration', (name) => {
    const { request, answer } = timeline(name)
    const instants = starts(candidatesOf(answer.body.evaluation)).map((start) => Date.parse(start))

    expect(instants).toEqual([...instants].sort((a, b) => a - b))
    expect(new Set(instants).size).toBe(instants.length)
    for (const { start, end } of candidatesOf(answer.body.evaluation)) {
      expect(Date.parse(end) - Date.parse(start)).toBe(request.durationHours * HOUR_MS)
    }
  })
})

describe('answer isolation', () => {
  const builders = {
    essential: () => coordinateAnswer(coordinateRequest(pointA, 6), essentialEvaluation(6)),
    pointB: () => coordinateAnswer(coordinateRequest(pointB), pointBEvaluation(2)),
    oldPartial: () => oldPartialEvaluation(),
    noFavourable: () => noFavourableEvaluation(),
    refreshed: () => coordinateAnswer(coordinateRequest(pointA), refreshedEvaluation(), refreshedAt),
    refreshedEmpty: () => refreshedNoHorizonEvaluation(),
    ...Object.fromEntries(TIMELINES.map((name) => [name, () => timeline(name)])),
  }

  it.each(Object.entries(builders))('builds an isolated %s on every call', (_name, build) => {
    const pristine = structuredClone(build())

    scribble(build())

    expect(build()).toEqual(pristine)
  })

  it('leaves the shared points untouched by a scribbled request', () => {
    scribble(coordinateRequest(pointA))

    expect(pointA).toEqual({ latitude: 42.8806, longitude: -8.5457 })
  })

  it('does not read the wall clock', () => {
    const before = Object.values(builders).map((build) => build())

    vi.useFakeTimers({ now: new Date('2031-03-04T05:06:07Z') })

    expect(Object.values(builders).map((build) => build())).toEqual(before)
  })
})

/** Overwrites every nested property, so shared structure between builds would show. */
function scribble(value: unknown) {
  if (typeof value !== 'object' || value === null) {
    return
  }
  const fields = value as Record<string, unknown>
  for (const key of Object.keys(fields)) {
    scribble(fields[key])
    fields[key] = 'scribbled'
  }
}
