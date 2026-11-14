import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { requestLocationEvaluation } from '../app/locationexperience/location-request'
import { requestGeographicNameResolution } from '../app/locationexperience/name-resolution-request'
import { requestGeographicNameSearch } from '../app/locationexperience/name-search-request'
import type { LocationDurationHours } from '../generated/types.gen'
import {
  consultedAt,
  emptySearchAnswer,
  evaluationAnswer,
  evaluationRefusal,
  evaluationRequest,
  fixedNow,
  insufficientHorizonEvaluation,
  nameSelections,
  noHorizonEvaluation,
  noUsableRunEvaluation,
  readyEvaluation,
  resolutionAnswer,
  resolutionRefusal,
  searchAnswer,
  searchRefusal,
  searchRequest,
  temporaryFailureEvaluation,
} from './support/location-answers'
import type { LocationAnswer } from './support/location-answers'

const HOUR_MS = 3_600_000
const DURATIONS: LocationDurationHours[] = [2, 4, 6]

let posted: unknown[]

/** Answers the next request as the scripted API would and records its payload. */
function answerWith(answer: LocationAnswer<unknown>) {
  vi.stubGlobal('fetch', async (request: Request) => {
    posted.push(await request.json())
    return new Response(JSON.stringify(answer.body), { status: answer.status, headers: { 'Content-Type': 'application/json' } })
  })
}

const signal = () => new AbortController().signal

function consult(request = evaluationRequest()) {
  const { latitude, longitude, durationHours } = request
  return requestLocationEvaluation({ latitude, longitude }, signal(), durationHours)
}

beforeEach(() => {
  posted = []
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('location evaluation answers', () => {
  it.each(DURATIONS)('answers a %i-hour request with a ready evaluation the consultation accepts', async (durationHours) => {
    const request = evaluationRequest(durationHours)
    const answer = evaluationAnswer(request)
    answerWith(answer)

    expect(await consult(request)).toEqual({ kind: 'evaluated', response: answer.body })
    expect(posted).toEqual([request])
  })

  it('offers every category over two calendar days after the consultation', () => {
    const { candidates } = readyEvaluation(2)

    expect(new Set(candidates.map((candidate) => candidate.category)))
      .toEqual(new Set(['favorable', 'mixed', 'unfavorable', 'incomplete']))
    expect(new Set(candidates.map((candidate) => candidate.start.slice(0, 10))).size).toBe(2)
    expect(Date.parse(candidates[0]!.start)).toBeGreaterThan(Date.parse(consultedAt))
  })

  it.each(DURATIONS)('keeps the same starts for %i hours, lasting exactly that long', (durationHours) => {
    const candidates = readyEvaluation(durationHours).candidates

    expect(candidates.map((candidate) => candidate.start)).toEqual(readyEvaluation(2).candidates.map((candidate) => candidate.start))
    for (const { start, end } of candidates) {
      expect(Date.parse(end) - Date.parse(start)).toBe(durationHours * HOUR_MS)
    }
  })

  it.each([
    ['no usable run', noUsableRunEvaluation, { status: 'no_forecast', reason: 'no_usable_run' }],
    ['no horizon', noHorizonEvaluation, { status: 'no_forecast', reason: 'no_horizon' }],
    ['insufficient horizon', insufficientHorizonEvaluation, { status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration' }],
    ['temporary failure', temporaryFailureEvaluation, { status: 'temporary_failure' }],
  ] as const)('answers %s as an accepted, distinct availability outcome', async (_name, build, expected) => {
    const answer = evaluationAnswer(evaluationRequest(), build())
    answerWith(answer)

    const outcome = await consult()

    expect(outcome).toEqual({ kind: 'evaluated', response: answer.body })
    expect(answer.body.evaluation).toMatchObject(expected)
  })

  it.each(['invalid_request', 'outside_galicia', 'eligibility_unavailable', 'busy'] as const)(
    'answers %s as a refusal the consultation recognizes',
    async (code) => {
      answerWith(evaluationRefusal(code))

      expect(await consult()).toEqual({ kind: 'refused', code })
    },
  )
})

describe('geographic name search answers', () => {
  it('answers the example search with one result per source', async () => {
    const answer = searchAnswer()
    answerWith(answer)

    expect(await requestGeographicNameSearch(searchRequest().text, signal())).toEqual({ kind: 'found', response: answer.body })
    expect(posted).toEqual([searchRequest()])
    expect(answer.body.results.map((result) => result.source)).toEqual(['cartociudad_population', 'ngbe'])
    expect(answer.body.mayBeIncomplete).toBe(false)
  })

  it('answers an empty search and a possibly incomplete one distinctly', async () => {
    answerWith(emptySearchAnswer())
    expect(await requestGeographicNameSearch(searchRequest().text, signal()))
      .toEqual({ kind: 'found', response: { results: [], mayBeIncomplete: false } })

    const partial = searchAnswer({ mayBeIncomplete: true })
    answerWith(partial)
    expect(await requestGeographicNameSearch(searchRequest().text, signal())).toEqual({ kind: 'found', response: partial.body })
    expect(partial.body.mayBeIncomplete).toBe(true)
  })

  it.each(['invalid_request', 'source_unavailable', 'busy'] as const)('answers %s as a search refusal', async (code) => {
    answerWith(searchRefusal(code))

    expect(await requestGeographicNameSearch(searchRequest().text, signal())).toEqual({ kind: 'refused', code })
  })
})

describe('geographic name resolution answers', () => {
  it.each(['population', 'ngbe'] as const)('resolves the %s selection of the example search to its point', async (source) => {
    const selection = nameSelections()[source]
    const answer = resolutionAnswer(selection)
    answerWith(answer)

    expect(await requestGeographicNameResolution(selection, signal())).toEqual({ kind: 'resolved', name: answer.body })
    expect(posted).toEqual([selection])
    expect(searchAnswer().body.results).toContainEqual(expect.objectContaining(selection))
  })

  it.each(['invalid_request', 'result_unavailable', 'source_unavailable', 'busy'] as const)(
    'answers %s as a resolution refusal',
    async (code) => {
      answerWith(resolutionRefusal(code))

      expect(await requestGeographicNameResolution(nameSelections().ngbe, signal())).toEqual({ kind: 'refused', code })
    },
  )
})

describe('answer determinism', () => {
  const builders = {
    evaluation: () => evaluationAnswer(evaluationRequest()),
    noHorizon: () => evaluationAnswer(evaluationRequest(), noHorizonEvaluation()),
    search: () => searchAnswer(),
    resolution: () => resolutionAnswer(nameSelections().population),
    refusal: () => evaluationRefusal('busy'),
    selections: () => nameSelections(),
  }

  it.each(Object.entries(builders))('builds an isolated %s on every call', (_name, build) => {
    const pristine = structuredClone(build())
    const scribbled = build()

    scribble(scribbled)

    expect(build()).toEqual(pristine)
  })

  it('does not read the wall clock', () => {
    const before = Object.values(builders).map((build) => build())

    vi.useFakeTimers({ now: new Date('2031-03-04T05:06:07Z') })

    expect(Object.values(builders).map((build) => build())).toEqual(before)
  })

  it('consults shortly after the fixed browser instant, on the first candidate day', () => {
    const answer = evaluationAnswer(evaluationRequest())

    expect(answer.body.consultedAt).toBe(consultedAt)
    expect(Date.parse(consultedAt)).toBeGreaterThanOrEqual(Date.parse(fixedNow))
    expect(readyEvaluation(2).candidates[0]!.start.slice(0, 10)).toBe(fixedNow.slice(0, 10))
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
