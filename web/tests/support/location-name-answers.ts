/**
 * Scenario answers of the name browser journeys: an essential population and
 * feature search, a second search that replaces it, ten same-name results of
 * a possibly incomplete search with a refinement, complete and incomplete
 * empty searches, the resolved point of every offered choice and the
 * evaluation of a resolved point. Every NGBE class belongs to a family the
 * server admits; no population result carries a point, so a placeholder can
 * never become a selected point. Every builder returns a new object and
 * never reads the wall clock; expected browser text belongs to the tests
 * that read the page.
 */
import type {
  Coordinate,
  GeographicNameCandidate,
  GeographicNameResolutionRequest,
  GeographicNameSearchRequest,
  GeographicNameSearchResponse,
  LocationDurationHours,
  LocationEvaluationRequest,
  LocationEvaluationResponse,
  ResolvedGeographicName,
} from '../../generated/types.gen'
import { readyEvaluation, searchAnswer } from './location-answers'
import type { LocationAnswer } from './location-answers'
import { coordinateAnswer, coordinateRequest } from './location-coordinate-answers'

/** The searches a name journey submits. */
export type NameSearchScenario = 'essential' | 'replacement' | 'ambiguous' | 'refined' | 'empty' | 'emptyIncomplete'

/** The submitted text of a search and the API's answer to it. */
export type NameSearch = {
  request: GeographicNameSearchRequest
  answer: LocationAnswer<GeographicNameSearchResponse>
}

type Place = Pick<GeographicNameCandidate, 'municipality' | 'province'>

const CORUNA = 'A Coruña'
const LUGO = 'Lugo'
const OURENSE = 'Ourense'
const PONTEVEDRA = 'Pontevedra'

function population(id: string, name: string, place: Place): GeographicNameCandidate {
  return { source: 'cartociudad_population', id, name, kind: { code: 'population' }, ...place }
}

function feature(id: string, name: string, ngbeCode: string, place: Place, coordinate: Coordinate): GeographicNameCandidate {
  return { source: 'ngbe', id, name, kind: { code: 'ngbe', ngbeCode }, ...place, coordinate }
}

/** Ten results named O Castro, told apart only by their place, source or point; one omits its province. */
function ambiguousResults(): GeographicNameCandidate[] {
  return [
    population('15017000301', 'O Castro', { municipality: 'Boiro', province: CORUNA }),
    population('27028000502', 'O Castro', { municipality: 'Lugo', province: LUGO }),
    population('32054000103', 'O Castro', { municipality: 'Ourense', province: OURENSE }),
    population('36038000704', 'O Castro', { municipality: 'Pontevedra', province: PONTEVEDRA }),
    population('27031000205', 'O Castro', { municipality: 'Monforte de Lemos' }),
    population('15030000906', 'O Castro', { municipality: 'Ferrol', province: CORUNA }),
    feature('0004511', 'O Castro', '2.1.8', { municipality: 'Boiro', province: CORUNA }, { latitude: 42.6489, longitude: -8.8857 }),
    feature('4512', 'O Castro', '4.1.2', { municipality: 'Boiro', province: CORUNA }, { latitude: 42.6612, longitude: -8.9034 }),
    feature('4513', 'O Castro', '5.1', { municipality: 'Ribadavia', province: OURENSE }, { latitude: 42.2876, longitude: -8.1431 }),
    feature('4514', 'O Castro', '6.2.1', { province: LUGO }, { latitude: 43.5402, longitude: -7.0431 }),
  ]
}

const SEARCHES: Record<NameSearchScenario, { text: string, results: () => GeographicNameCandidate[], mayBeIncomplete: boolean }> = {
  essential: {
    text: 'Pindo',
    mayBeIncomplete: false,
    results: () => [
      population('15019000401', 'O Pindo', { municipality: 'Carnota', province: CORUNA }),
      feature('2641210', 'Monte Pindo', '4.1.2', { province: CORUNA }, { latitude: 42.8905, longitude: -9.1247 }),
    ],
  },
  replacement: {
    text: 'Courel',
    mayBeIncomplete: false,
    results: () => [
      feature('2655034', 'Serra do Courel', '4.1.1', { municipality: 'Folgoso do Courel', province: LUGO }, { latitude: 42.6081, longitude: -7.1497 }),
      population('27018000302', 'Seoane do Courel', { municipality: 'Folgoso do Courel', province: LUGO }),
    ],
  },
  ambiguous: { text: 'Castro', mayBeIncomplete: true, results: ambiguousResults },
  refined: {
    text: 'Castro Boiro',
    mayBeIncomplete: false,
    results: () => ambiguousResults().filter((result) => result.municipality === 'Boiro'),
  },
  empty: { text: 'Xurés Vello', mayBeIncomplete: false, results: () => [] },
  emptyIncomplete: { text: 'Penedo Alto', mayBeIncomplete: true, results: () => [] },
}

/** The submitted text of `scenario` and its answer. */
export function nameSearch(scenario: NameSearchScenario): NameSearch {
  const { text, results, mayBeIncomplete } = SEARCHES[scenario]
  return { request: { text }, answer: searchAnswer({ results: results(), mayBeIncomplete }) }
}

/** The exact source and identifier of every result of `scenario`, in the server's order. */
export function nameChoices(scenario: NameSearchScenario): GeographicNameResolutionRequest[] {
  return SEARCHES[scenario].results().map(({ source, id }) => ({ source, id }) as GeographicNameResolutionRequest)
}

/**
 * What a resolution currently says about a choice, when it differs from the
 * search: a population gains its representative point; a feature may carry
 * a refined point or metadata of its current official item.
 */
const RESOLUTIONS: Record<string, Partial<ResolvedGeographicName> & { coordinate: Coordinate }> = {
  'cartociudad_population:15019000401': { coordinate: { latitude: 42.8231, longitude: -9.0903 } },
  'ngbe:2641210': { municipality: 'Carnota', coordinate: { latitude: 42.8891, longitude: -9.1244 } },
  'ngbe:2655034': { coordinate: { latitude: 42.6081, longitude: -7.1497 } },
  'cartociudad_population:27018000302': { coordinate: { latitude: 42.6262, longitude: -7.1798 } },
  'cartociudad_population:15017000301': { coordinate: { latitude: 42.6447, longitude: -8.8812 } },
  'cartociudad_population:27028000502': { coordinate: { latitude: 43.0302, longitude: -7.5243 } },
  'cartociudad_population:32054000103': { coordinate: { latitude: 42.3561, longitude: -7.8794 } },
  'cartociudad_population:36038000704': { coordinate: { latitude: 42.4508, longitude: -8.6127 } },
  'cartociudad_population:27031000205': { coordinate: { latitude: 42.5359, longitude: -7.5021 } },
  'cartociudad_population:15030000906': { coordinate: { latitude: 43.4934, longitude: -8.2286 } },
  'ngbe:0004511': { coordinate: { latitude: 42.6489, longitude: -8.8857 } },
  'ngbe:4512': { coordinate: { latitude: 42.6612, longitude: -8.9034 } },
  'ngbe:4513': { coordinate: { latitude: 42.2876, longitude: -8.1431 } },
  'ngbe:4514': { coordinate: { latitude: 43.5402, longitude: -7.0431 } },
}

const keyOf = ({ source, id }: GeographicNameResolutionRequest) => `${source}:${id}`

function offeredResult(selection: GeographicNameResolutionRequest): GeographicNameCandidate | undefined {
  return Object.values(SEARCHES)
    .flatMap(({ results }) => results())
    .find((result) => keyOf(result) === keyOf(selection))
}

/** The resolved point of an offered choice; any other selection is a test error. */
export function nameResolution(selection: GeographicNameResolutionRequest): LocationAnswer<ResolvedGeographicName> {
  const result = offeredResult(selection)
  const current = RESOLUTIONS[keyOf(selection)]
  if (result === undefined || current === undefined) {
    throw new Error(`no scripted geographic name for ${selection.source} ${selection.id}`)
  }
  const { coordinate, ...metadata } = current
  return { status: 200, body: { ...result, ...metadata, coordinate: { ...coordinate } } as ResolvedGeographicName }
}

/** The confirmation of a resolved choice for `durationHours` and its ready evaluation at that point. */
export function namedEvaluation(
  selection: GeographicNameResolutionRequest,
  durationHours: LocationDurationHours = 2,
): { request: LocationEvaluationRequest, answer: LocationAnswer<LocationEvaluationResponse> } {
  const point = nameResolution(selection).body.coordinate
  const request = coordinateRequest(point, durationHours)
  const evaluation = readyEvaluation(durationHours)
  evaluation.point = {
    forecastCoordinate: { ...point },
    effectivePoints: [{ variable: 'air_temperature', coordinate: { ...point } }],
  }
  return { request, answer: coordinateAnswer(request, evaluation) }
}
