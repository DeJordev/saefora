import assert from 'node:assert/strict'
import { mkdtemp, readdir, readFile, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

import { collectRouteDetailInput, writeRouteDetailInput } from './route-detail-input.mjs'

const API = 'http://127.0.0.1:8080'
const TOKEN = `${'A'.repeat(42)}_`

function routeId(index) {
  return `00000000-0000-4000-8000-${String(index).padStart(12, '0')}`
}

function route(id) {
  return {
    id,
    name: { gl: `Ruta ${id}` },
    shortDescription: { gl: 'Descrición.' },
    distanceMeters: 1000,
    ascentMeters: 10,
    intendedDurationMinutes: 845,
    rights: { author: 'A', source: 'S', rightsBasis: 'license', publicAttribution: 'CC BY 4.0' },
    accessReviewedOn: '2026-09-05',
    evaluationPoints: [{ order: 1, latitude: 42.6, longitude: -8.1 }],
    track: { type: 'LineString', coordinates: [[-8.1, 42.6], [-8.0, 42.7]] },
  }
}

function json(status, body) {
  return new Response(body === undefined ? null : JSON.stringify(body), {
    status,
    headers: { 'content-type': 'application/json' },
  })
}

function evaluation(id, overrides = {}) {
  return {
    route: route(id),
    publicationToken: TOKEN,
    consultedAt: '2026-10-03T08:00:00Z',
    evaluationDurationHours: 15,
    evaluation: { status: 'unsupported_duration' },
    ...overrides,
  }
}

// Serves pages of the given ids in order with opaque cursors, and every
// evaluation from `answers` (default: the current publication).
function fakeAPI({ ids, pageSize = 20, pages, answers = {} }) {
  const requests = []
  const listPages = pages ?? []
  if (pages === undefined) {
    for (let start = 0; start === 0 || start < ids.length; start += pageSize) {
      const items = ids.slice(start, start + pageSize).map((id) => ({ ...route(id), bbox: [-8.1, 42.6, -8.0, 42.7] }))
      const more = start + pageSize < ids.length
      listPages.push({ items, ...(more ? { nextCursor: `cursor+/${start + pageSize}=` } : {}) })
    }
  }
  const fetch = async (url, init) => {
    const target = new URL(url)
    requests.push({ path: target.pathname, query: Object.fromEntries(target.searchParams), signal: init?.signal })
    if (target.pathname === '/api/v1/routes') {
      const cursor = target.searchParams.get('cursor')
      const index = cursor === null ? 0 : listPages.findIndex((page) => page.nextCursor === cursor) + 1
      return json(200, listPages[index])
    }
    const id = target.pathname.split('/')[4]
    const answer = answers[id]
    if (typeof answer === 'function') {
      return answer(init)
    }
    return answer ?? json(200, evaluation(id))
  }
  return { fetch, requests }
}

test('enumerates every catalogue page with exact cursors and keeps only public route and token', async () => {
  const ids = Array.from({ length: 45 }, (_, index) => routeId(index))
  const api = fakeAPI({ ids })

  const publications = await collectRouteDetailInput({ apiBase: API, fetch: api.fetch })

  const lists = api.requests.filter((request) => request.path === '/api/v1/routes')
  assert.deepEqual(lists.map((request) => request.query), [
    { limit: '20' },
    { limit: '20', cursor: 'cursor+/20=' },
    { limit: '20', cursor: 'cursor+/40=' },
  ])
  const consulted = api.requests.filter((request) => request.path !== '/api/v1/routes').map((request) => request.path)
  assert.deepEqual(consulted, ids.map((id) => `/api/v1/routes/${id}/evaluation`))
  assert.equal(publications.length, 45)
  assert.deepEqual(publications[0], { route: route(ids[0]), publicationToken: TOKEN })
  assert.ok(api.requests.every((request) => request.signal instanceof AbortSignal))
})

test('returns no publications for an empty catalogue', async () => {
  const api = fakeAPI({ ids: [] })

  assert.deepEqual(await collectRouteDetailInput({ apiBase: API, fetch: api.fetch }), [])
  assert.equal(api.requests.length, 1)
})

test('omits a listed route that became unavailable before its consultation', async () => {
  const ids = [routeId(1), routeId(2)]
  const api = fakeAPI({ ids, answers: { [ids[0]]: json(404, { code: 'not_found', message: 'x' }) } })

  const publications = await collectRouteDetailInput({ apiBase: API, fetch: api.fetch })

  assert.deepEqual(publications.map((publication) => publication.route.id), [ids[1]])
})

const rejected = [
  ['a repeated cursor', {
    pages: [
      { items: [route(routeId(1))], nextCursor: 'same' },
      { items: [route(routeId(2))], nextCursor: 'same' },
    ],
  }, /repeated catalogue cursor/],
  ['a repeated route id', {
    pages: [
      { items: [route(routeId(1))], nextCursor: 'next' },
      { items: [route(routeId(1))] },
    ],
  }, /repeated route id/],
  ['a malformed list', { pages: [{ items: 'none' }] }, /malformed catalogue page/],
  ['a malformed listed id', { pages: [{ items: [route('../x')] }] }, /malformed catalogue page/],
  ['an empty cursor', { pages: [{ items: [route(routeId(1))], nextCursor: '' }] }, /malformed catalogue page/],
  ['a failed catalogue page', { pages: [], fetchList: () => json(500, {}) }, /catalogue page answered 500/],
  ['a failed consultation', { ids: [routeId(1)], answers: { [routeId(1)]: json(503, {}) } }, /answered 503/],
  ['an invalid publication token', {
    ids: [routeId(1)],
    answers: { [routeId(1)]: json(200, evaluation(routeId(1), { publicationToken: 'short' })) },
  }, /invalid publication/],
  ['a publication of another route', {
    ids: [routeId(1)],
    answers: { [routeId(1)]: json(200, evaluation(routeId(2))) },
  }, /invalid publication/],
  ['a transport failure', {
    ids: [routeId(1)],
    answers: { [routeId(1)]: () => Promise.reject(new TypeError('connection refused')) },
  }, /connection refused/],
]

for (const [name, setup, message] of rejected) {
  test(`rejects ${name} instead of producing an incomplete input`, async () => {
    const api = fakeAPI({ ids: setup.ids ?? [], pages: setup.pages, answers: setup.answers })
    const fetch = setup.fetchList
      ? async (url, init) => (new URL(url).pathname === '/api/v1/routes' ? setup.fetchList() : api.fetch(url, init))
      : api.fetch

    await assert.rejects(collectRouteDetailInput({ apiBase: API, fetch }), message)
  })
}

test('bounds each request with a timeout', async () => {
  const id = routeId(1)
  const api = fakeAPI({
    ids: [id],
    answers: {
      [id]: (init) => new Promise((_, reject) => {
        init.signal.addEventListener('abort', () => reject(init.signal.reason))
      }),
    },
  })

  await assert.rejects(collectRouteDetailInput({ apiBase: API, fetch: api.fetch, timeoutMs: 20 }), /timed out|TimeoutError/)
})

test('stops on cancellation without further requests', async () => {
  const controller = new AbortController()
  const ids = [routeId(1), routeId(2)]
  const api = fakeAPI({
    ids,
    answers: {
      [ids[0]]: () => {
        controller.abort()
        return json(200, evaluation(ids[0]))
      },
    },
  })

  await assert.rejects(collectRouteDetailInput({ apiBase: API, fetch: api.fetch, signal: controller.signal }), { name: 'AbortError' })
  assert.equal(api.requests.filter((request) => request.path.endsWith(`${ids[1]}/evaluation`)).length, 0)
})

for (const apiBase of ['https://api.saefora.com', 'http://192.168.1.2:8080', 'http://127.0.0.1:8080/api', 'not a url']) {
  test(`refuses the non-local API base ${apiBase}`, async () => {
    const api = fakeAPI({ ids: [] })

    await assert.rejects(collectRouteDetailInput({ apiBase, fetch: api.fetch }), /local API base/)
    assert.equal(api.requests.length, 0)
  })
}

test('writes one deterministic public file per route', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-route-input-'))
  try {
    const first = join(directory, 'first')
    const second = join(directory, 'second')
    const publication = { route: route(routeId(1)), publicationToken: TOKEN }
    const reordered = { publicationToken: TOKEN, route: Object.fromEntries(Object.entries(route(routeId(1))).reverse()) }

    await writeRouteDetailInput(first, [publication])
    await writeRouteDetailInput(second, [reordered])

    assert.deepEqual(await readdir(first), [`${routeId(1)}.json`])
    const content = await readFile(join(first, `${routeId(1)}.json`), 'utf8')
    assert.equal(content, await readFile(join(second, `${routeId(1)}.json`), 'utf8'))
    assert.deepEqual(JSON.parse(content), publication)
    assert.doesNotMatch(content, /consultedAt|evaluation"|unsupported_duration/)
  } finally {
    await rm(directory, { recursive: true, force: true })
  }
})
