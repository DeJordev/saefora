// IndexNow change detection and submission for a generated public release.
//
// Fingerprints every sitemap URL from its semantic HTML, ignoring build ids and
// rotated publication tokens, submits only added, changed or deleted URLs from
// the production origin, and saves the state atomically only on 200 or 202.
import { createHash, randomUUID } from 'node:crypto'
import { mkdir, readdir, readFile, rename, rm, writeFile } from 'node:fs/promises'
import { basename, dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

import { isRouteId } from '../app/routeexperience/route-publication.ts'

import { DEFAULT_SITE_ORIGIN, SECTION_PATHS } from './sitemap.mjs'

/** Default IndexNow submission endpoint. */
export const DEFAULT_INDEXNOW_ENDPOINT = 'https://api.indexnow.org/indexnow'

/** Maximum number of URLs permitted in a single IndexNow POST request. */
export const INDEXNOW_BATCH_LIMIT = 10_000

const DEFAULT_TIMEOUT_MS = 15_000
const INDEXNOW_KEY = /^[A-Za-z0-9-]{8,128}$/
const BUILD_QUERY = /\?_b=[A-Za-z0-9-]+/g
const XML_ENTITIES = { '&lt;': '<', '&gt;': '>', '&quot;': '"', '&apos;': '\'', '&amp;': '&' }
const USAGE = 'usage: indexnow --release <dir> --state <file> --key-file <file> [--endpoint <url>] [--timeout-ms <ms>]'

const routeSpaces = Object.entries(SECTION_PATHS.routes).map(([locale, catalogue]) => ({
  catalogue,
  prefix: locale === 'gl' ? '' : `${locale}/`,
}))

function decodeXml(value) {
  return value.replace(/&(?:lt|gt|quot|apos|amp);/g, (entity) => XML_ENTITIES[entity])
}

/**
 * Reads an IndexNow key file: a `[A-Za-z0-9-]{8,128}` key, surrounding space
 * trimmed, in a file named `<key>.txt` like the address that verifies it.
 */
export async function readIndexNowKey(keyFile) {
  const key = (await readFile(keyFile, 'utf8')).trim()
  if (!INDEXNOW_KEY.test(key)) {
    throw new Error(`invalid IndexNow key in ${keyFile}`)
  }
  if (basename(keyFile) !== `${key}.txt`) {
    throw new Error(`IndexNow key file ${keyFile} must be named after its key`)
  }
  return key
}

function extractSeoHead(head) {
  const tags = []
  for (const match of head.matchAll(/<title\b[^>]*>[\s\S]*?<\/title>/g)) {
    tags.push(match[0])
  }
  for (const match of head.matchAll(/<meta\b[^>]*>/g)) {
    tags.push(match[0])
  }
  for (const match of head.matchAll(/<link\b[^>]*\brel="(?:canonical|alternate)"[^>]*>/g)) {
    tags.push(match[0])
  }
  for (const match of head.matchAll(/<script\b[^>]*\btype="application\/ld\+json"[^>]*>[\s\S]*?<\/script>/g)) {
    tags.push(match[0])
  }
  return tags.join('\n')
}

function extractRenderedBody(html) {
  const start = html.indexOf('<div id="__nuxt">')
  if (start === -1) {
    return ''
  }
  const tail = html.slice(start)
  const markers = [
    '<div id="teleports">',
    '<script>window.__NUXT__',
    '<script type="application/json"',
    '</body>',
  ]
  let end = tail.length
  for (const marker of markers) {
    const index = tail.indexOf(marker)
    if (index !== -1 && index < end) {
      end = index
    }
  }
  return tail.slice(0, end)
}

/**
 * Extracts the crawler-visible HTML of a prerendered page and strips volatile
 * Nuxt build identifiers and any rotated route `publicationToken`.
 */
export function normalizePublicHtml(html, { publicationToken } = {}) {
  const htmlTag = html.match(/<html\b[^>]*>/)?.[0] ?? ''
  const head = html.match(/<head\b[^>]*>([\s\S]*?)<\/head>/)?.[1] ?? ''
  let normalized = [htmlTag, extractSeoHead(head), extractRenderedBody(html)]
    .join('\n')
    .replace(BUILD_QUERY, '')
  if (publicationToken) {
    normalized = normalized.replaceAll(publicationToken, '[TOKEN]')
  }
  return normalized
}

function parseSitemapUrls(xml) {
  const urls = [...xml.matchAll(/<loc>([\s\S]*?)<\/loc>/g)].map((match) => decodeXml(match[1].trim()))
  if (urls.length === 0) {
    throw new Error('sitemap contains no URLs')
  }
  const origins = new Set(urls.map((raw) => new URL(raw).origin))
  if (origins.size !== 1) {
    throw new Error(`sitemap contains multiple origins: ${[...origins].sort().join(', ')}`)
  }
  return { origin: [...origins][0], urls: [...new Set(urls)].sort() }
}

async function resolvePageTarget(releaseDir, pathname) {
  for (const { catalogue, prefix } of routeSpaces) {
    if (!pathname.startsWith(catalogue) || pathname === catalogue) {
      continue
    }
    const rest = pathname.slice(catalogue.length).replace(/\/$/, '')
    if (!isRouteId(rest)) {
      continue
    }
    const routeDir = join(releaseDir, 'artifacts', 'routes', `${prefix}${rest}`)
    const entries = await readdir(routeDir, { withFileTypes: true })
    const tokens = entries.filter((entry) => entry.isDirectory()).map((entry) => entry.name)
    if (tokens.length !== 1) {
      throw new Error(`expected exactly one artifact token directory in ${routeDir}, found ${tokens.length}`)
    }
    return {
      filePath: join(routeDir, tokens[0], 'index.html'),
      publicationToken: tokens[0],
    }
  }
  const relativePath = pathname.replace(/^\//, '').replace(/\/$/, '')
  return {
    filePath: relativePath === ''
      ? join(releaseDir, 'public', 'index.html')
      : join(releaseDir, 'public', relativePath, 'index.html'),
    publicationToken: undefined,
  }
}

/**
 * Computes `{ origin, urls }` where `urls` maps each sitemap URL in
 * `releaseDir` to the SHA-256 hex digest of its normalized public HTML.
 */
export async function fingerprintRelease(releaseDir) {
  const xml = await readFile(join(releaseDir, 'public', 'sitemap.xml'), 'utf8')
  const { origin, urls } = parseSitemapUrls(xml)
  const fingerprints = {}
  for (const rawUrl of urls) {
    const target = await resolvePageTarget(releaseDir, new URL(rawUrl).pathname)
    const html = await readFile(target.filePath, 'utf8')
    const normalized = normalizePublicHtml(html, { publicationToken: target.publicationToken })
    fingerprints[rawUrl] = createHash('sha256').update(normalized).digest('hex')
  }
  return { origin, urls: fingerprints }
}

/**
 * Returns the sorted list of URLs added, changed or removed between two
 * `{ [url]: digest }` maps.
 */
export function diffFingerprints(previousUrls, currentUrls) {
  const all = new Set([...Object.keys(previousUrls), ...Object.keys(currentUrls)])
  return [...all].filter((url) => previousUrls[url] !== currentUrls[url]).sort()
}

async function loadState(stateFile) {
  try {
    const parsed = JSON.parse(await readFile(stateFile, 'utf8'))
    if (parsed !== null && typeof parsed === 'object' && parsed.urls !== null && typeof parsed.urls === 'object') {
      return parsed
    }
  } catch (error) {
    if (error.code === 'ENOENT') {
      return { urls: {} }
    }
    throw error
  }
  throw new Error(`invalid IndexNow state file: ${stateFile}`)
}

async function writeStateAtomic(stateFile, state) {
  const dir = dirname(stateFile)
  await mkdir(dir, { recursive: true })
  const tempFile = join(dir, `.${basename(stateFile)}.${process.pid}.${randomUUID()}.tmp`)
  try {
    await writeFile(tempFile, `${JSON.stringify(state, null, 2)}\n`)
    await rename(tempFile, stateFile)
  } catch (error) {
    await rm(tempFile, { force: true })
    throw error
  }
}

async function submitBatch({ endpoint, host, key, keyLocation, urlList, timeoutMs }) {
  try {
    const response = await fetch(endpoint, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json; charset=utf-8' },
      body: JSON.stringify({ host, key, keyLocation, urlList }),
      signal: AbortSignal.timeout(timeoutMs),
    })
    if (response.status === 200 || response.status === 202) {
      return { ok: true, statusCode: response.status }
    }
    return { ok: false, reason: `HTTP ${response.status}` }
  } catch (error) {
    return { ok: false, reason: error.message }
  }
}

/**
 * Compares `releaseDir` against `stateFile`, submits changed URLs to
 * IndexNow in bounded batches when the release serves `allowedOrigin`, and
 * updates `stateFile` atomically only when every batch is accepted (200/202).
 */
export async function notifyIndexNow({
  releaseDir,
  stateFile,
  keyFile,
  endpoint = DEFAULT_INDEXNOW_ENDPOINT,
  allowedOrigin = DEFAULT_SITE_ORIGIN,
  timeoutMs = DEFAULT_TIMEOUT_MS,
}) {
  const key = await readIndexNowKey(keyFile)
  const current = await fingerprintRelease(releaseDir)
  if (current.origin !== allowedOrigin) {
    return { status: 'skipped-origin', origin: current.origin, submitted: 0 }
  }
  const previous = await loadState(stateFile)
  const changedUrls = diffFingerprints(previous.urls, current.urls)
  if (changedUrls.length === 0) {
    return { status: 'no-changes', submitted: 0 }
  }
  const host = new URL(current.origin).host
  const keyLocation = `${current.origin}/${key}.txt`
  for (let offset = 0; offset < changedUrls.length; offset += INDEXNOW_BATCH_LIMIT) {
    const urlList = changedUrls.slice(offset, offset + INDEXNOW_BATCH_LIMIT)
    const outcome = await submitBatch({ endpoint, host, key, keyLocation, urlList, timeoutMs })
    if (!outcome.ok) {
      return { status: 'failed', reason: outcome.reason, submitted: 0 }
    }
  }
  await writeStateAtomic(stateFile, { origin: current.origin, urls: current.urls })
  return { status: 'accepted', submitted: changedUrls.length }
}

function parseOptions(argv) {
  let values
  try {
    ({ values } = parseArgs({
      args: argv,
      options: {
        'release': { type: 'string' },
        'state': { type: 'string' },
        'key-file': { type: 'string' },
        'endpoint': { type: 'string' },
        'timeout-ms': { type: 'string' },
      },
    }))
  } catch {
    throw new Error(USAGE)
  }
  if (!values.release || !values.state || !values['key-file']) {
    throw new Error(USAGE)
  }
  const timeoutMs = values['timeout-ms'] === undefined ? DEFAULT_TIMEOUT_MS : Number(values['timeout-ms'])
  if (!Number.isInteger(timeoutMs) || timeoutMs <= 0) {
    throw new Error(USAGE)
  }
  return {
    releaseDir: values.release,
    stateFile: values.state,
    keyFile: values['key-file'],
    endpoint: values.endpoint ?? (process.env.SAEFORA_INDEXNOW_ENDPOINT || DEFAULT_INDEXNOW_ENDPOINT),
    timeoutMs,
  }
}

async function main() {
  const result = await notifyIndexNow(parseOptions(process.argv.slice(2)))
  if (result.status === 'failed') {
    console.error(`indexnow: submission failed (${result.reason}); state unchanged for next retry`)
  }
  console.log(`indexnow: ${result.status} (submitted ${result.submitted})`)
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`indexnow: ${error.message}`)
    process.exitCode = 1
  })
}
