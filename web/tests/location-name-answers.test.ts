import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { requestLocationEvaluation } from '../app/locationexperience/location-request'
import { requestGeographicNameResolution } from '../app/locationexperience/name-resolution-request'
import { requestGeographicNameSearch } from '../app/locationexperience/name-search-request'
import type { Coordinate, GeographicNameCandidate, LocationDurationHours } from '../generated/types.gen'
import { consultedAt } from './support/location-answers'
import type { LocationAnswer } from './support/location-answers'
import { pointA, pointB } from './support/location-coordinate-answers'
import { nameChoices, namedEvaluation, nameResolution, nameSearch } from './support/location-name-answers'
import type { NameSearchScenario } from './support/location-name-answers'

const SCENARIOS: NameSearchScenario[] = ['essential', 'replacement', 'ambiguous', 'refined', 'empty', 'emptyIncomplete']
const DURATIONS: LocationDurationHours[] = [2, 4, 6]
// Families of Annex II of the NGBE memoria the server offers, and those it never offers.
const PERMITTED_FAMILIES = ['2.1.', '4.', '5.', '6.']
const EXCLUDED_FAMILIES = ['1.', '2.2.', '2.3.', '3.']
// A generous box around Galicia; admission itself is the server's.
const GALICIA_BOX = { south: 41.8, north: 43.8, west: -9.4, east: -6.7 }

let posted: unknown[]

/** Answers the next request as the scripted API would and records its payload. */
function answerWith(answer: LocationAnswer<unknown>) {
  vi.stubGlobal('fetch', async (request: Request) => {
    posted.push(await request.json())
    return new Response(JSON.stringify(answer.body), { status: answer.status, headers: { 'Content-Type': 'application/json' } })
  })
}

const signal = () => new AbortController().signal
const resultsOf = (scenario: NameSearchScenario) => nameSearch(scenario).answer.body.results
const identity = ({ source, id }: { source: string, id: string }) => `${source}:${id}`
const allChoices = () => SCENARIOS.flatMap(nameChoices)
const pointKey = ({ latitude, longitude }: Coordinate) => `${latitude},${longitude}`

function expectUsable({ latitude, longitude }: Coordinate) {
  expect(latitude === 0 && longitude === 0).toBe(false)
  expect(latitude).toBeGreaterThan(GALICIA_BOX.south)
  expect(latitude).toBeLessThan(GALICIA_BOX.north)
  expect(longitude).toBeGreaterThan(GALICIA_BOX.west)
  expect(longitude).toBeLessThan(GALICIA_BOX.east)
}

/** Everything a reader may use to tell one result from another. */
function description(result: GeographicNameCandidate): string {
  const point = result.source === 'ngbe' ? pointKey(result.coordinate) : ''
  return [result.name, result.municipality ?? '', result.province ?? '', result.source, point].join('|')
}

beforeEach(() => {
  posted = []
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('name scenario recognition', () => {
  it.each(SCENARIOS)('answers the %s search with a response the browser recognizes', async (scenario) => {
    const { request, answer } = nameSearch(scenario)
    answerWith(answer)

    expect(await requestGeographicNameSearch(request.text, signal())).toEqual({ kind: 'found', response: answer.body })
    expect(posted).toEqual([request])
  })

  it.each(allChoices().map((choice) => [identity(choice), choice] as const))(
    'resolves %s to the offered result the browser recognizes',
    async (_identity, choice) => {
      const answer = nameResolution(choice)
      answerWith(answer)

      expect(await requestGeographicNameResolution(choice, signal())).toEqual({ kind: 'resolved', name: answer.body })
      expect(posted).toEqual([choice])
    },
  )

  it.each(DURATIONS)('answers the %i-hour confirmation of a resolved point with an evaluation of that point', async (durationHours) => {
    const choice = nameChoices('essential')[1]!
    const point = nameResolution(choice).body.coordinate
    const { request, answer } = namedEvaluation(choice, durationHours)
    answerWith(answer)

    const outcome = await requestLocationEvaluation(point, signal(), durationHours)

    expect(outcome).toEqual({ kind: 'evaluated', response: answer.body })
    expect(posted).toEqual([{ ...point, durationHours }])
    expect(request).toEqual({ ...point, durationHours })
    expect(answer.body.selected).toEqual(point)
    expect(answer.body.consultedAt).toBe(consultedAt)
    expect(answer.body.evaluation).toMatchObject({ status: 'ready', point: { forecastCoordinate: point } })
  })

  it('refuses to script a choice no search offered', () => {
    expect(() => nameResolution({ source: 'ngbe', id: '999999' })).toThrow('no scripted geographic name for ngbe 999999')
    expect(() => nameResolution({ source: 'cartociudad_population', id: '2641210' })).toThrow()
  })
})

describe('name scenario data', () => {
  it('gives every search a distinct submittable text', () => {
    const texts = SCENARIOS.map((scenario) => nameSearch(scenario).request.text)

    expect(new Set(texts).size).toBe(SCENARIOS.length)
    for (const text of texts) {
      expect(text).toBe(text.trim())
      expect([...text].length).toBeGreaterThanOrEqual(2)
    }
  })

  it.each(SCENARIOS)('offers each %s identity once', (scenario) => {
    const identities = resultsOf(scenario).map(identity)

    expect(new Set(identities).size).toBe(identities.length)
    expect(nameChoices(scenario).map(identity)).toEqual(identities)
  })

  it('describes an identity shared by two searches identically', () => {
    const byIdentity = new Map<string, GeographicNameCandidate>()
    for (const result of SCENARIOS.flatMap(resultsOf)) {
      expect(byIdentity.get(identity(result)) ?? result).toEqual(result)
      byIdentity.set(identity(result), result)
    }
  })

  it('never gives a population result a point, so no placeholder can be selected', () => {
    const results = SCENARIOS.flatMap(resultsOf)

    expect(results.filter((result) => result.source === 'cartociudad_population')).not.toHaveLength(0)
    for (const result of results) {
      expect('coordinate' in result).toBe(result.source === 'ngbe')
      if (result.source === 'ngbe') {
        expectUsable(result.coordinate)
      }
    }
  })

  it('uses only admitted NGBE classes', () => {
    const codes = SCENARIOS.flatMap(resultsOf).flatMap((result) => (result.source === 'ngbe' ? [result.kind.ngbeCode] : []))

    expect(codes).not.toHaveLength(0)
    for (const code of codes) {
      expect(PERMITTED_FAMILIES.some((family) => code.startsWith(family))).toBe(true)
      expect(EXCLUDED_FAMILIES.some((family) => code.startsWith(family))).toBe(false)
    }
  })

  it('resolves every choice to its own usable point, apart from the coordinate journeys', () => {
    const points = allChoices().map((choice) => nameResolution(choice).body.coordinate)
    const distinct = new Set(points.map(pointKey))

    points.forEach(expectUsable)
    expect(distinct.size).toBe(new Set(allChoices().map(identity)).size)
    expect(distinct.has(pointKey(pointA))).toBe(false)
    expect(distinct.has(pointKey(pointB))).toBe(false)
  })

  it('keeps the selected identity, kind and name in every resolution', () => {
    for (const choice of allChoices()) {
      const offered = SCENARIOS.flatMap(resultsOf).find((result) => identity(result) === identity(choice))!
      const resolved = nameResolution(choice).body

      expect(resolved).toMatchObject({ source: offered.source, id: offered.id, kind: offered.kind, name: offered.name })
    }
  })
})

describe('name journeys', () => {
  it('offers a population first and a feature second in the essential search', () => {
    expect(resultsOf('essential').map((result) => result.source)).toEqual(['cartociudad_population', 'ngbe'])
    expect(nameSearch('essential').answer.body.mayBeIncomplete).toBe(false)
  })

  it('resolves the essential feature to a current point and metadata the search did not show', () => {
    const [, offered] = resultsOf('essential')
    const resolved = nameResolution(nameChoices('essential')[1]!).body

    expect(offered).toMatchObject({ source: 'ngbe' })
    expect(offered!.municipality).toBeUndefined()
    expect(resolved.municipality).toBe('Carnota')
    expect(offered!.source === 'ngbe' && pointKey(offered!.coordinate)).not.toBe(pointKey(resolved.coordinate))
  })

  it('replaces the essential search with one that shares no identity or point', () => {
    const essential = new Set(nameChoices('essential').map(identity))
    const essentialPoints = new Set(nameChoices('essential').map((choice) => pointKey(nameResolution(choice).body.coordinate)))

    expect(nameChoices('replacement').map(identity).filter((key) => essential.has(key))).toEqual([])
    for (const choice of nameChoices('replacement')) {
      expect(essentialPoints.has(pointKey(nameResolution(choice).body.coordinate))).toBe(false)
    }
    expect(resultsOf('replacement').map((result) => result.source)).toEqual(['ngbe', 'cartociudad_population'])
  })

  it('answers ten same-name results that are possibly incomplete yet each distinguishable', () => {
    const { results, mayBeIncomplete } = nameSearch('ambiguous').answer.body

    expect(results).toHaveLength(10)
    expect(mayBeIncomplete).toBe(true)
    expect(new Set(results.map((result) => result.name))).toEqual(new Set(['O Castro']))
    expect(new Set(results.map(description)).size).toBe(10)
    expect(new Set(results.map((result) => result.source))).toEqual(new Set(['cartociudad_population', 'ngbe']))
    expect(results.some((result) => result.province === undefined)).toBe(true)
    expect(results.some((result) => result.municipality === undefined)).toBe(true)
    expect(results.every((result) => result.municipality !== '' && result.province !== '')).toBe(true)
  })

  it('refines the ambiguous search to a smaller complete subset', () => {
    const ambiguous = resultsOf('ambiguous')
    const refined = nameSearch('refined').answer.body

    expect(refined.mayBeIncomplete).toBe(false)
    expect(refined.results.length).toBeGreaterThan(1)
    expect(refined.results.length).toBeLessThan(ambiguous.length)
    expect(ambiguous).toEqual(expect.arrayContaining(refined.results))
  })

  it('distinguishes a complete empty search from a possibly incomplete one only by that flag', () => {
    expect(nameSearch('empty').answer.body).toEqual({ results: [], mayBeIncomplete: false })
    expect(nameSearch('emptyIncomplete').answer.body).toEqual({ results: [], mayBeIncomplete: true })
  })
})

describe('name answer determinism', () => {
  const builders = {
    search: () => nameSearch('ambiguous'),
    choices: () => nameChoices('essential'),
    population: () => nameResolution(nameChoices('essential')[0]!),
    feature: () => nameResolution(nameChoices('essential')[1]!),
    evaluation: () => namedEvaluation(nameChoices('replacement')[0]!),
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
