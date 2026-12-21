import assert from 'node:assert/strict'
import test from 'node:test'

import { startAuditFixtureAPI } from './audit-fixture-api.mjs'

test('answers every request the audited pages make while loading', async (t) => {
  const api = await startAuditFixtureAPI()
  t.after(() => api.close())

  const answers = await Promise.all([
    '/api/v1/health/ready',
    '/api/v1/forecast-status',
    '/api/v1/routes?limit=100',
    '/api/v1/observation-stations',
  ].map(async (path) => {
    const response = await fetch(`${api.origin}${path}`)
    return [path, response.status, response.headers.get('content-type'), await response.json()]
  }))

  assert.deepEqual(answers.map(([path, status, type]) => [path, status, type]), [
    ['/api/v1/health/ready', 200, 'application/json; charset=utf-8'],
    ['/api/v1/forecast-status', 200, 'application/json; charset=utf-8'],
    ['/api/v1/routes?limit=100', 200, 'application/json; charset=utf-8'],
    ['/api/v1/observation-stations', 200, 'application/json; charset=utf-8'],
  ])
  const [ready, forecast, routes, stations] = answers.map(([, , , body]) => body)
  assert.deepEqual(ready, { status: 'ready' })
  assert.equal(forecast.promotedRun.stale, false)
  assert.ok(routes.items.length > 1)
  assert.equal(routes.nextCursor, undefined)
  assert.ok(stations.length > 1)
})

test('answers the archived day the observations page preloads, with its hours and comparisons', async (t) => {
  const api = await startAuditFixtureAPI()
  t.after(() => api.close())

  const stations = await (await fetch(`${api.origin}/api/v1/observation-stations`)).json()
  const preloaded = stations.find((station) => station.name === 'Santiago-EOAS')
  assert.ok(preloaded.firstDate < preloaded.lastDate)
  const day = `${api.origin}/api/v1/observation-stations/${preloaded.id}/days/${preloaded.lastDate}`
  const [summary, hours, comparisons] = await Promise.all(['', '/hours', '/comparisons'].map(async (suffix) => {
    const response = await fetch(`${day}${suffix}`)
    assert.equal(response.status, 200)
    return response.json()
  }))

  assert.deepEqual(summary.station, { id: preloaded.id, name: preloaded.name })
  assert.equal(summary.date, preloaded.lastDate)
  assert.ok(summary.measurements.length > 0 && summary.coverage.length > 0)
  assert.equal(hours.measurements.length, 24)
  assert.ok(comparisons.series[0].years.length >= 3)
  const validParameters = new Set(['TA_MIN_1.5m', 'TA_MAX_1.5m', 'PP_SUM_1.5m', 'VV_MAX_10m', 'VV_RACHA_10m'])
  for (const item of [...summary.measurements, ...summary.coverage, ...hours.measurements, ...comparisons.series]) {
    assert.ok(validParameters.has(item.parameter), `unexpected parameter ${item.parameter}`)
  }
  assert.equal((await fetch(`${api.origin}/api/v1/observation-stations/${preloaded.id}/days/2026-01-01`)).status, 404)
})

test('rejects any request the fixtures do not describe', async (t) => {
  const api = await startAuditFixtureAPI()
  t.after(() => api.close())

  const answers = await Promise.all([
    fetch(`${api.origin}/api/v1/routes?limit=100&cursor=next`),
    fetch(`${api.origin}/api/v1/routes/ruta-toxa/evaluation`),
    fetch(`${api.origin}/api/v1/forecast-status`, { method: 'POST' }),
  ])

  assert.deepEqual(answers.map((response) => response.status), [404, 404, 404])
})

test('listens on loopback only and stops accepting requests when closed', async () => {
  const api = await startAuditFixtureAPI()
  assert.match(api.origin, /^http:\/\/127\.0\.0\.1:\d+$/)

  await api.close()

  await assert.rejects(fetch(`${api.origin}/api/v1/health/ready`))
})
