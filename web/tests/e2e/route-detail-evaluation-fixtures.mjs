// Fixture publications and evaluation answers for the generated route detail
// browser proof. Generation sees one catalogue; serving sees a later one in
// which some routes were withdrawn, published or replaced. Each evaluation
// request consumes the route's next answer; the last answer repeats.

const route = (id, name, description) => ({
  id: `00000000-0000-4000-8000-00000000000${id}`, name, shortDescription: description,
  distanceMeters: 8400, ascentMeters: 312, intendedDurationMinutes: 220,
  rights: { author: 'A', source: 'S', rightsBasis: 'license', publicAttribution: 'Trazado de proba, CC BY 4.0' },
  accessReviewedOn: '2026-09-05', evaluationPoints: [], track: { type: 'LineString', coordinates: [[-8.2, 42.6], [-8.1, 42.7]] },
})

// Static artifacts: the first without a Spanish review.
export const staticRoute = route(1, { gl: 'Fervenza estática' }, { gl: 'Camiño entre carballos.' })
export const replacedRoute = route(5, { gl: 'Ruta orixinal', es: 'Ruta original' }, { gl: 'Primeira revisión.', es: 'Primera revisión.' })
export const retryRoute = route(6, { gl: 'Ruta con reintento' }, { gl: 'A valoración falla unha vez.' })
export const noRunRoute = route(7, { gl: 'Ruta sen execución' }, { gl: 'Sen predición promovida.' })
// Withdrawn after generation.
export const withdrawn = route(2, { gl: 'Ruta retirada' }, { gl: 'Xa non se publica.' })
// Published after generation, so only the loading shell serves them.
export const recovering = route(3, { gl: 'Ruta nova', es: 'Ruta nueva' }, { gl: 'Publicada despois.', es: 'Publicada después.' })
export const vanishing = route(4, { gl: 'Ruta en revisión' }, { gl: 'Retirada durante a consulta.' })
export const noHorizonRoute = route(8, { gl: 'Ruta sen horizonte', es: 'Ruta sin horizonte' }, { gl: 'Predición esgotada.', es: 'Predicción agotada.' })

/** The serving revision of replacedRoute, under a new publication token. */
export const replacement = { ...replacedRoute, name: { gl: 'Ruta revisada', es: 'Ruta revisada' } }

const token = (letter) => letter.repeat(43)
export const tokens = {
  [staticRoute.id]: token('S'), [withdrawn.id]: token('W'), [recovering.id]: token('R'), [vanishing.id]: token('V'),
  [replacedRoute.id]: token('P'), [retryRoute.id]: token('T'), [noRunRoute.id]: token('N'), [noHorizonRoute.id]: token('H'),
}

/** Must never appear in generated output: forecast data stay live-only. */
export const FORECAST_SENTINELS = ['fixture-forecast-policy', '2026-10-05T08:00:00Z']

const evidence = {
  policyVersion: FORECAST_SENTINELS[0],
  forecast: { model: 'WRF', grid: '1km', referenceTime: '2026-10-05T00:00:00Z', runAgeSeconds: 3600, warnings: [] },
  points: [],
}
const indicators = ['precipitation', 'wind', 'temperature', 'daylight']
  .map((indicator) => ({ indicator, category: 'favorable', worstKnown: 'favorable', absences: [] }))
const window = (start, end, extra = {}) => ({
  start, end, category: 'favorable', indicators, snowAbsences: [], snowReadings: [], warnings: [], ...extra,
})

const firstDay = [
  window('2026-10-05T08:00:00Z', '2026-10-05T12:00:00Z'),
  window('2026-10-05T09:00:00Z', '2026-10-05T13:00:00Z', {
    category: 'mixed',
    limitingCondition: { indicator: 'wind', category: 'mixed', pointOrder: 1, instant: '2026-10-05T12:00:00Z', value: 38 },
  }),
]

const evaluations = {
  ready: { status: 'ready', ...evidence, candidates: firstDay },
  // A second Europe/Madrid start day, supplied out of order.
  twoDays: { status: 'ready', ...evidence, candidates: [window('2026-10-06T08:00:00Z', '2026-10-06T12:00:00Z'), ...firstDay] },
  temporary: { status: 'temporary_failure' },
  noRun: { status: 'no_forecast', reason: 'no_promoted_run' },
  noHorizon: { status: 'no_forecast', reason: 'no_horizon', ...evidence, candidates: [] },
}

const ok = (evaluation, overrides = {}) => ({ status: 200, evaluation, ...overrides })

/** Evaluation answers while generating and while serving, by route id. */
export function fixtureStates() {
  const generated = [staticRoute, withdrawn, replacedRoute, retryRoute, noRunRoute]
  return {
    generation: {
      listed: generated,
      answers: Object.fromEntries(generated.map((item) => [item.id, [ok(evaluations.ready)]])),
    },
    serving: {
      listed: [staticRoute, recovering, vanishing, replacedRoute, retryRoute, noRunRoute, noHorizonRoute],
      answers: {
        [staticRoute.id]: [ok(evaluations.twoDays)],
        [withdrawn.id]: [{ status: 404 }],
        [recovering.id]: [{ status: 503 }, ok(evaluations.ready)],
        [vanishing.id]: [{ status: 503 }, { status: 404 }],
        [replacedRoute.id]: [ok(evaluations.ready, { route: replacement, publicationToken: token('Q') })],
        [retryRoute.id]: [ok(evaluations.temporary), ok(evaluations.ready)],
        [noRunRoute.id]: [ok(evaluations.noRun)],
        [noHorizonRoute.id]: [ok(evaluations.noHorizon)],
      },
    },
  }
}

/**
 * Builds the evaluation response for one answer of a fixture route, or the
 * error status to send. Durations match the fixtures' 220 minutes.
 */
export function evaluationAnswer(item, answer) {
  if (answer.status !== 200) {
    return { status: answer.status, body: { code: 'fixture', message: 'fixture' } }
  }
  return {
    status: 200,
    body: {
      route: answer.route ?? item, publicationToken: answer.publicationToken ?? tokens[item.id],
      consultedAt: '2026-10-05T07:12:00Z', evaluationDurationHours: 4, evaluation: answer.evaluation,
    },
  }
}

/** Every fixture route, whatever the catalogue lists. */
export const allRoutes = [staticRoute, withdrawn, recovering, vanishing, replacedRoute, retryRoute, noRunRoute, noHorizonRoute]
