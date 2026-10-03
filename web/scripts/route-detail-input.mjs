// Collects the public generation input of route detail pages from a local
// API: every catalogue page, then each route's current publication.
//
// The traversal is a bounded, sequential read of the provider's current
// catalogue, not a transaction snapshot; publication changes after it are
// handled by the static route guard. Any malformed or failed answer rejects
// the whole collection so that generation never succeeds incompletely. A
// listed route that answers 404 is no longer eligible and is omitted.
import { mkdir, writeFile } from 'node:fs/promises'
import { join } from 'node:path'

import { isRouteId, routePublication } from '../app/routeexperience/route-publication.ts'

const PAGE_SIZE = 20
// A catalogue of 20 000 routes; a longer chain means a broken provider.
const MAX_PAGES = 1000
const DEFAULT_TIMEOUT_MS = 10_000
const loopbackHosts = new Set(['127.0.0.1', '[::1]', 'localhost'])

function localApiBase(apiBase) {
  let target
  try {
    target = new URL(apiBase)
  } catch {
    throw new Error(`a local API base URL is required: ${apiBase}`)
  }
  if (target.protocol !== 'http:' || !loopbackHosts.has(target.hostname) || target.pathname !== '/' || target.search || target.hash) {
    throw new Error(`a local API base URL is required (loopback HTTP origin without path): ${apiBase}`)
  }
  return target.origin
}

async function getJSON(fetch, url, { signal, timeoutMs }) {
  signal?.throwIfAborted()
  const bounded = AbortSignal.any([AbortSignal.timeout(timeoutMs), ...(signal ? [signal] : [])])
  const response = await fetch(url, { headers: { accept: 'application/json' }, signal: bounded })
  const body = response.status === 200 ? await response.json() : undefined
  signal?.throwIfAborted()
  return { status: response.status, body }
}

function catalogueItems(body) {
  const valid = typeof body === 'object' && body !== null && Array.isArray(body.items)
    && body.items.every((item) => typeof item?.id === 'string' && isRouteId(item.id))
    && (body.nextCursor === undefined || (typeof body.nextCursor === 'string' && body.nextCursor !== ''))
  if (!valid) {
    throw new Error('malformed catalogue page')
  }
  return { ids: body.items.map((item) => item.id), nextCursor: body.nextCursor }
}

async function listRouteIds(fetch, origin, options) {
  const ids = new Set()
  const cursors = new Set()
  let cursor
  for (let page = 0; page < MAX_PAGES; page += 1) {
    const url = new URL('/api/v1/routes', origin)
    url.searchParams.set('limit', String(PAGE_SIZE))
    if (cursor !== undefined) {
      url.searchParams.set('cursor', cursor)
    }
    const { status, body } = await getJSON(fetch, url, options)
    if (status !== 200) {
      throw new Error(`catalogue page answered ${status}`)
    }
    const items = catalogueItems(body)
    for (const id of items.ids) {
      if (ids.has(id)) {
        throw new Error(`repeated route id in catalogue: ${id}`)
      }
      ids.add(id)
    }
    if (items.nextCursor === undefined) {
      return [...ids]
    }
    if (cursors.has(items.nextCursor)) {
      throw new Error('repeated catalogue cursor')
    }
    cursors.add(items.nextCursor)
    cursor = items.nextCursor
  }
  throw new Error(`catalogue exceeded ${MAX_PAGES} pages`)
}

async function currentPublication(fetch, origin, id, options) {
  const url = new URL(`/api/v1/routes/${id}/evaluation`, origin)
  const { status, body } = await getJSON(fetch, url, options)
  if (status === 404) {
    return undefined
  }
  if (status !== 200) {
    throw new Error(`route ${id} answered ${status}`)
  }
  const publication = routePublication(body, id)
  if (publication === undefined) {
    throw new Error(`route ${id} answered an invalid publication`)
  }
  return { route: publication.route, publicationToken: publication.publicationToken }
}

/**
 * Returns the current public publication of every eligible catalogue route,
 * in catalogue order. Requests are sequential, each bounded by `timeoutMs`
 * and cancelled by `signal`; nothing is retried.
 */
export async function collectRouteDetailInput({ apiBase, fetch = globalThis.fetch, signal, timeoutMs = DEFAULT_TIMEOUT_MS }) {
  const origin = localApiBase(apiBase)
  const options = { signal, timeoutMs }
  const publications = []
  for (const id of await listRouteIds(fetch, origin, options)) {
    const publication = await currentPublication(fetch, origin, id, options)
    if (publication !== undefined) {
      publications.push(publication)
    }
  }
  return publications
}

// JSON with recursively sorted object keys, so unchanged inputs produce
// identical bytes whatever order the API used.
function canonicalJSON(value) {
  return JSON.stringify(value, (_, nested) => {
    if (typeof nested !== 'object' || nested === null || Array.isArray(nested)) {
      return nested
    }
    return Object.fromEntries(Object.keys(nested).sort().map((key) => [key, nested[key]]))
  })
}

/** Writes each publication as `<directory>/<route id>.json`, the page generation input. */
export async function writeRouteDetailInput(directory, publications) {
  await mkdir(directory, { recursive: true })
  for (const publication of publications) {
    if (!isRouteId(publication.route.id)) {
      throw new Error(`malformed route id: ${publication.route.id}`)
    }
    await writeFile(join(directory, `${publication.route.id}.json`), `${canonicalJSON(publication)}\n`, { flag: 'wx' })
  }
}
