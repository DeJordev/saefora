import assert from 'node:assert/strict'
import test from 'node:test'

import { startAuditFixtureAPI } from './audit-fixture-api.mjs'

test('answers every request the audited pages make while loading', async (t) => {
  const api = await startAuditFixtureAPI()
  t.after(() => api.close())

  const answers = await Promise.all([
    '/api/v1/health/ready',
    '/api/v1/forecast-status',
    '/api/v1/routes?limit=20',
    '/api/v1/observation-stations',
  ].map(async (path) => {
    const response = await fetch(`${api.origin}${path}`)
    return [path, response.status, response.headers.get('content-type'), await response.json()]
  }))

  assert.deepEqual(answers.map(([path, status, type]) => [path, status, type]), [
    ['/api/v1/health/ready', 200, 'application/json; charset=utf-8'],
    ['/api/v1/forecast-status', 200, 'application/json; charset=utf-8'],
    ['/api/v1/routes?limit=20', 200, 'application/json; charset=utf-8'],
    ['/api/v1/observation-stations', 200, 'application/json; charset=utf-8'],
  ])
  const [ready, forecast, routes, stations] = answers.map(([, , , body]) => body)
  assert.deepEqual(ready, { status: 'ready' })
  assert.equal(forecast.promotedRun.stale, false)
  assert.ok(routes.items.length > 1)
  assert.equal(routes.nextCursor, undefined)
  assert.ok(stations.length > 1)
})

test('rejects any request the fixtures do not describe', async (t) => {
  const api = await startAuditFixtureAPI()
  t.after(() => api.close())

  const answers = await Promise.all([
    fetch(`${api.origin}/api/v1/routes?limit=20&cursor=next`),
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
