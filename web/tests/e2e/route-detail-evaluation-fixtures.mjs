// Fixture publications and evaluation answers for the generated route detail
// browser proof. Generation sees one catalogue; serving sees a later one in
// which some routes were withdrawn, published or replaced. Each evaluation
// request consumes the route's next answer; the last answer repeats.

// Every name is unique: generation refuses route pages that share a title.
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
// Refreshed by hand: a failed update, then a recovery under a new token.
export const refreshRoutes = {
  gl: route(9, { gl: 'Ruta actualizada' }, { gl: 'Consúltase de novo.' }),
  es: route('a', { gl: 'Ruta consultada de novo', es: 'Ruta consultada de nuevo' }, { gl: 'Consúltase de novo.', es: 'Se consulta de nuevo.' }),
}
// Withdrawn between opening and a manual refresh.
export const withdrawnOnRefresh = {
  gl: route('b', { gl: 'Ruta retirada ao actualizar' }, { gl: 'Retírase despois de abrir.' }),
  es: route('c', { gl: 'Ruta retirada ao recargar', es: 'Ruta retirada al actualizar' }, { gl: 'Retírase despois de abrir.', es: 'Se retira después de abrir.' }),
}
// Explained under hiking-v1 while a refresh first fails and then succeeds.
export const methodologyRoutes = {
  gl: route('d', { gl: 'Ruta explicada' }, { gl: 'Valórase con hiking-v1.' }),
  es: route('e', { gl: 'Ruta razoada', es: 'Ruta razonada' }, { gl: 'Valórase con hiking-v1.', es: 'Se valora con hiking-v1.' }),
}

// Its 760 minutes round above the 12-hour evaluation limit.
export const longRoute = {
  ...route('f', { gl: 'Travesía longa', es: 'Travesía larga' }, { gl: 'Atravesa a serra.', es: 'Atraviesa la sierra.' }),
  intendedDurationMinutes: 760,
}

/** The serving revision of replacedRoute, under a new publication token. */
export const replacement = { ...replacedRoute, name: { gl: 'Ruta revisada', es: 'Ruta revisada' } }

const token = (letter) => letter.repeat(43)
export const tokens = {
  [staticRoute.id]: token('S'), [withdrawn.id]: token('W'), [recovering.id]: token('R'), [vanishing.id]: token('V'),
  [replacedRoute.id]: token('P'), [retryRoute.id]: token('T'), [noRunRoute.id]: token('N'), [noHorizonRoute.id]: token('H'),
  [refreshRoutes.gl.id]: token('G'), [refreshRoutes.es.id]: token('E'),
  [withdrawnOnRefresh.gl.id]: token('B'), [withdrawnOnRefresh.es.id]: token('C'),
  [methodologyRoutes.gl.id]: token('D'), [methodologyRoutes.es.id]: token('F'),
  [longRoute.id]: token('L'),
}

/** The consultation instants of an opening and of a later manual refresh. */
export const CONSULTED = { opening: '2026-10-05T07:12:00Z', refresh: '2026-10-05T08:30:00Z' }

/** Must never appear in generated output: forecast data stay live-only. */
export const FORECAST_SENTINELS = ['fixture-forecast-policy', '2026-10-05T08:00:00Z', CONSULTED.opening]

const evidence = {
  policyVersion: FORECAST_SENTINELS[0],
  forecast: { model: 'WRF', grid: '1km', referenceTime: '2026-10-05T00:00:00Z', runAgeSeconds: 3600, warnings: [] },
  points: [],
}
const favorable = (indicator, worstObservation) => ({
  indicator, category: 'favorable', worstKnown: 'favorable', ...(worstObservation && { worstObservation }), absences: [],
})
const indicators = ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => favorable(indicator))
const window = (start, end, extra = {}) => ({
  start, end, category: 'favorable', indicators, snowAbsences: [], snowReadings: [], warnings: [], ...extra,
})

// Condition evidence the expanded candidates present; snow stays informational.
const observed = (indicator, pointOrder, instant, extra) => ({ indicator, category: 'favorable', pointOrder, instant, ...extra })
const windLimit = { indicator: 'wind', category: 'mixed', pointOrder: 1, instant: '2026-10-05T12:00:00Z', value: 38 }
const firstDay = [
  window('2026-10-05T08:00:00Z', '2026-10-05T12:00:00Z', {
    indicators: [
      favorable('precipitation', observed('precipitation', 1, '2026-10-05T09:00:00Z', { value: 0 })),
      favorable('wind', observed('wind', 2, '2026-10-05T11:00:00Z', { value: 12, windDirectionDegrees: 225 })),
      favorable('temperature', observed('temperature', 1, '2026-10-05T08:00:00Z', { value: 14.5 })),
      favorable('daylight', observed('daylight', 1, '2026-10-05T12:00:00Z', {
        sunrise: '2026-10-05T06:15:00Z', sunset: '2026-10-05T17:45:00Z',
      })),
    ],
    snowReadings: [{ pointOrder: 2, instant: '2026-10-05T10:00:00Z', levelMeters: 900 }],
    warnings: [{ code: 'snow_level_near_point', pointOrder: 2, instant: '2026-10-05T10:00:00Z', lowestLevelMeters: 900 }],
  }),
  window('2026-10-05T09:00:00Z', '2026-10-05T13:00:00Z', {
    category: 'mixed',
    limitingCondition: windLimit,
    indicators: [indicators[0], { ...indicators[1], category: 'mixed', worstKnown: 'mixed', worstObservation: windLimit }, indicators[2], indicators[3]],
  }),
]
// A later day whose window lacks one precipitation value and so has no category.
const incompleteDay = window('2026-10-06T08:00:00Z', '2026-10-06T12:00:00Z', {
  category: 'incomplete',
  indicators: [
    {
      ...favorable('precipitation', observed('precipitation', 1, '2026-10-06T09:00:00Z', { value: 0.2 })),
      category: 'incomplete',
      absences: [{ indicator: 'precipitation', pointOrder: 2, instant: '2026-10-06T10:00:00Z', cause: 'source_absent' }],
    },
    indicators[1], indicators[2], indicators[3],
  ],
})

const evaluations = {
  ready: { status: 'ready', ...evidence, candidates: firstDay },
  // A second Europe/Madrid start day, supplied out of order.
  twoDays: { status: 'ready', ...evidence, candidates: [incompleteDay, ...firstDay] },
  temporary: { status: 'temporary_failure' },
  noRun: { status: 'no_forecast', reason: 'no_promoted_run' },
  noHorizon: { status: 'no_forecast', reason: 'no_horizon', ...evidence, candidates: [] },
  unsupported: { status: 'unsupported_duration', maximumDurationHours: 12 },
  // An old run the server warned about, later replaced by a newer one.
  staleTwoDays: {
    status: 'ready', ...evidence, candidates: [incompleteDay, ...firstDay],
    forecast: { ...evidence.forecast, runAgeSeconds: 90_000, warnings: [{ code: 'stale_run', ageSeconds: 86_400 }] },
  },
  newerTwoDays: {
    status: 'ready', ...evidence, candidates: [incompleteDay, ...firstDay],
    forecast: { ...evidence.forecast, referenceTime: '2026-10-05T06:00:00Z', runAgeSeconds: 9_000 },
  },
}
// The same answers under the policy the page can explain.
const explained = (evaluation) => ({ ...evaluation, policyVersion: 'hiking-v1' })

const ok = (evaluation, overrides = {}) => ({ status: 200, evaluation, ...overrides })

const refreshed = [...Object.values(refreshRoutes), ...Object.values(withdrawnOnRefresh), ...Object.values(methodologyRoutes)]

// Enough routes in one concello to give it a territory page.
export const territoryRoutes = [staticRoute, retryRoute, noRunRoute]
for (const item of territoryRoutes) {
  item.municipalities = [{ code: '27016', name: 'Chantada', province: 'Lugo' }]
}

/** The routes published when the release is generated. */
export const generatedRoutes = [staticRoute, withdrawn, replacedRoute, retryRoute, noRunRoute, ...refreshed, longRoute]

/** Evaluation answers while generating and while serving, by route id. */
export function fixtureStates() {
  return {
    generation: {
      listed: generatedRoutes,
      answers: {
        ...Object.fromEntries(generatedRoutes.map((item) => [item.id, [ok(evaluations.ready)]])),
        [longRoute.id]: [ok(evaluations.unsupported)],
      },
    },
    serving: {
      listed: [staticRoute, recovering, vanishing, replacedRoute, retryRoute, noRunRoute, noHorizonRoute, ...refreshed],
      answers: {
        [staticRoute.id]: [ok(evaluations.twoDays)],
        [withdrawn.id]: [{ status: 404 }],
        [recovering.id]: [{ status: 503 }, ok(evaluations.ready)],
        [vanishing.id]: [{ status: 503 }, { status: 404 }],
        [replacedRoute.id]: [ok(evaluations.ready, { route: replacement, publicationToken: token('Q') })],
        [retryRoute.id]: [ok(evaluations.temporary), ok(evaluations.ready)],
        [noRunRoute.id]: [ok(evaluations.noRun)],
        [noHorizonRoute.id]: [ok(evaluations.noHorizon)],
        ...Object.fromEntries(Object.values(refreshRoutes).map((item) => [item.id, [
          ok(evaluations.staleTwoDays), { status: 503 },
          ok(evaluations.newerTwoDays, { consultedAt: CONSULTED.refresh, publicationToken: token('U') }),
        ]])),
        ...Object.fromEntries(Object.values(withdrawnOnRefresh).map((item) => [item.id, [ok(evaluations.ready), { status: 404 }]])),
        ...Object.fromEntries(Object.values(methodologyRoutes).map((item) => [item.id, [
          ok(explained(evaluations.twoDays)), { status: 503 },
          ok(explained(evaluations.newerTwoDays), { consultedAt: CONSULTED.refresh }),
        ]])),
      },
    },
  }
}

/**
 * Builds the evaluation response for one answer of a fixture route, or the
 * error status to send. The evaluation duration is the route's intended
 * duration rounded up to whole hours.
 */
export function evaluationAnswer(item, answer) {
  if (answer.status !== 200) {
    return { status: answer.status, body: { code: 'fixture', message: 'fixture' } }
  }
  return {
    status: 200,
    body: {
      route: answer.route ?? item, publicationToken: answer.publicationToken ?? tokens[item.id],
      consultedAt: answer.consultedAt ?? CONSULTED.opening,
      evaluationDurationHours: Math.ceil((answer.route ?? item).intendedDurationMinutes / 60), evaluation: answer.evaluation,
    },
  }
}

/** Every fixture route, whatever the catalogue lists. */
export const allRoutes = [
  staticRoute, withdrawn, recovering, vanishing, replacedRoute, retryRoute, noRunRoute, noHorizonRoute,
  ...Object.values(refreshRoutes), ...Object.values(withdrawnOnRefresh), ...Object.values(methodologyRoutes), longRoute,
]
