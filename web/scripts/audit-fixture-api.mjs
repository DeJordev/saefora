/**
 * Loopback fixture API for the Lighthouse audit. It answers exactly the GET
 * requests the audited pages make while loading (readiness, forecast status,
 * the first catalogue page and the station inventory) with fixed payloads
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
  { id: 10124, name: 'Santiago-EOAS', latitude: 42.876, longitude: -8.559, altitudeMeters: 255 },
  { id: 10045, name: 'Lugo-Campus', latitude: 43.003, longitude: -7.554, altitudeMeters: 452 },
]

const answers = new Map([
  ['/api/v1/health/ready', { status: 'ready' }],
  ['/api/v1/forecast-status', { promotedRun: { referenceTime: '2026-12-01T00:00:00Z', stale: false } }],
  ['/api/v1/routes?limit=20', { items: routes }],
  ['/api/v1/observation-stations', stations],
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
