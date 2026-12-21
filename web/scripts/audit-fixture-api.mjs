/**
 * Loopback fixture API for the Lighthouse audit. It answers exactly the GET
 * requests the audited pages make while loading (readiness, forecast status,
 * the catalogue's first batch of 100, the station inventory and the archived day the
 * observations page preloads, with its hours and comparisons) with fixed payloads
 * shaped like the e2e fixtures, so data pages are audited in their loaded
 * state without a database or provider. Any other request answers 404, which
 * the audit surfaces as a console error instead of silently passing.
 */
import { createServer } from 'node:http'

const routes = [
  {
    id: 'ruta-toxa',
    name: { gl: 'Fervenza do Toxa', es: 'Cascada del Toxa' },
    shortDescription: { gl: 'Descrición', es: 'Descripción' },
    distanceMeters: 12345,
    ascentMeters: 845.6,
    intendedDurationMinutes: 220,
    bbox: [-8.2, 42.6, -8.1, 42.7],
  },
  {
    id: 'ruta-longa',
    name: { gl: 'Camiño Longo' },
    shortDescription: { gl: 'Descrición' },
    distanceMeters: 30000,
    ascentMeters: 1200,
    intendedDurationMinutes: 721,
    bbox: [-8.4, 42.5, -8.2, 42.7],
  },
  {
    id: 'ruta-terceira',
    name: { gl: 'Ruta Terceira' },
    shortDescription: { gl: 'Descrición' },
    distanceMeters: 5000,
    ascentMeters: 90,
    intendedDurationMinutes: 95,
    bbox: [-8.3, 42.6, -8.2, 42.7],
  },
]

const stations = [
  { id: 10124, name: 'Santiago-EOAS', latitude: 42.876, longitude: -8.559, altitudeMeters: 255, firstDate: '2008-01-01', lastDate: '2026-12-08' },
  { id: 10045, name: 'Lugo-Campus', latitude: 43.003, longitude: -7.554, altitudeMeters: 452, firstDate: '2010-05-01', lastDate: '2026-12-08' },
]

const links = { sourceUrl: 'https://www.meteogalicia.gal/', licenseUrl: 'https://creativecommons.org/licenses/by-sa/4.0/' }
const preloadedDay = '/api/v1/observation-stations/10124/days/2026-12-08'
const hourlyTemperatures = [7.1, 6.8, 6.5, 6.2, 6, 5.9, 5.8, 6.1, 6.9, 8.2, 9.6, 10.8, 11.6, 12, 11.9, 11.2, 10.1, 9.2, 8.6, 8.1, 7.8, 7.5, 7.3, 7.2]

const answers = new Map([
  ['/api/v1/health/ready', { status: 'ready' }],
  ['/api/v1/forecast-status', { promotedRun: { referenceTime: '2026-12-01T00:00:00Z', stale: false } }],
  ['/api/v1/routes?limit=100', { items: routes }],
  ['/api/v1/observation-stations', stations],
  [preloadedDay, {
    ...links,
    station: { id: 10124, name: 'Santiago-EOAS' },
    date: '2026-12-08',
    measurements: [
      { parameter: 'TA_MAX_1.5m', value: 8.3, unit: 'ºC', quality: 1 },
      { parameter: 'PP_SUM_1.5m', value: 3.2, unit: 'L/m2', quality: 1 },
    ],
    coverage: [
      { parameter: 'TA_MAX_1.5m', firstDate: '2008-01-01', lastDate: '2026-12-08', days: 6551 },
      { parameter: 'PP_SUM_1.5m', firstDate: '2008-01-01', lastDate: '2026-12-08', days: 6540 },
    ],
  }],
  [`${preloadedDay}/hours`, {
    ...links,
    measurements: hourlyTemperatures.map((value, hour) => ({
      parameter: 'TA_MAX_1.5m', value, unit: 'ºC', quality: 1,
      instant: hour === 23 ? '2026-12-09T00:00:00Z' : `2026-12-08T${String(hour + 1).padStart(2, '0')}:00:00Z`,
    })),
  }],
  [`${preloadedDay}/comparisons`, {
    series: [{
      parameter: 'TA_MAX_1.5m', unit: 'ºC', contributingYears: 5, seasonalMedian: 8.6,
      years: [2021, 2022, 2023, 2024, 2025].map((year, index) => ({
        year, exactDate: `${year}-12-08`, exactValue: 7.4 + index * 0.5, validDays: 31, seasonalMedian: 8.2 + index * 0.2,
      })),
    }],
  }],
])

/** Starts the fixture API on a free loopback port; `close` stops it. */
export async function startAuditFixtureAPI() {
  const server = createServer((request, response) => {
    const answer = request.method === 'GET' ? answers.get(request.url) : undefined
    if (answer === undefined) {
      response.writeHead(404).end()
      return
    }
    response.writeHead(200, { 'content-type': 'application/json; charset=utf-8' })
    response.end(JSON.stringify(answer))
  })
  await new Promise((resolveListen, rejectListen) => {
    server.once('error', rejectListen)
    server.listen(0, '127.0.0.1', resolveListen)
  })
  return {
    origin: `http://127.0.0.1:${server.address().port}`,
    async close() {
      server.closeAllConnections()
      await new Promise((resolveClose) => server.close(resolveClose))
    },
  }
}
