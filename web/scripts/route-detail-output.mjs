// Turns the output of a route page `nuxt generate` into a release whose route
// data is reachable only through the static route guard:
//
//   public/                                  generic site, no route data
//   artifacts/routes/[es/]<id>/<token>/      index.html and _payload.json
//   artifacts/shell/[es/]index.html          generic locale loading shells
//
// Nuxt writes each route page under the public site, so the pages are moved
// out and the whole public site and both shells are then scanned for every
// route's identity and text. Anything unexpected fails the release instead of
// being copied or left reachable.
import { mkdir, readdir, readFile, rename, rm } from 'node:fs/promises'
import { join, relative } from 'node:path'

/** Route id prerendered without input to produce the generic loading shell. */
export const SHELL_ROUTE_ID = '00000000-0000-0000-0000-000000000000'

const localePrefixes = ['', 'es/']
const pageFiles = ['_payload.json', 'index.html']
const routeDirectory = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/
// Shorter texts could match ordinary interface words; ids and tokens are
// always distinctive.
const MIN_TEXT_LENGTH = 6

function outputError(message) {
  return new Error(`unexpected route page output: ${message}`)
}

async function filesIn(directory) {
  try {
    return (await readdir(directory)).sort()
  } catch (error) {
    if (error.code === 'ENOENT') {
      return []
    }
    throw error
  }
}

async function moveRoutePage(source, target, expected) {
  const files = await filesIn(source)
  if (files.join() !== pageFiles.join()) {
    throw outputError(`${source} holds [${files.join(', ')}]`)
  }
  for (const text of expected) {
    if (!(await readFile(join(source, '_payload.json'), 'utf8')).includes(text)) {
      throw outputError(`${source} payload does not carry ${text}`)
    }
  }
  await mkdir(target, { recursive: true })
  for (const file of pageFiles) {
    await rename(join(source, file), join(target, file))
  }
  await rm(source, { recursive: true })
}

async function moveShell(source, target) {
  const files = await filesIn(source)
  if (!files.includes('index.html')) {
    throw outputError(`missing loading shell ${source}`)
  }
  await mkdir(join(target, '..'), { recursive: true })
  await rename(join(source, 'index.html'), target)
  // The shell's own payload is generic and never served.
  await rm(source, { recursive: true })
}

async function assertNoRouteDirectories(publicDirectory) {
  for (const prefix of localePrefixes) {
    const remaining = (await filesIn(join(publicDirectory, `${prefix}rutas`))).filter((name) => routeDirectory.test(name))
    if (remaining.length > 0) {
      throw outputError(`unlisted route pages ${remaining.join(', ')}`)
    }
  }
}

const entities = { '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'", '&#x27;': "'", '&amp;': '&' }

// Undoes the escaping generated HTML and payloads apply (JSON/devalue
// \uXXXX escapes and HTML entities), so a value matches however it was
// encoded. JSON-escaped quotes and backslashes are matched separately.
function decoded(content) {
  return content
    .replace(/\\u([0-9a-fA-F]{4})/g, (_, code) => String.fromCharCode(Number.parseInt(code, 16)))
    .replace(/&(?:lt|gt|quot|#39|#x27|amp);/g, (entity) => entities[entity])
}

function sentinels(publications) {
  const values = new Set()
  for (const { route, publicationToken } of publications) {
    values.add(route.id)
    values.add(publicationToken)
    const texts = [route.name.gl, route.name.es, route.shortDescription.gl, route.shortDescription.es, route.rights.publicAttribution]
    for (const text of texts) {
      if (typeof text === 'string' && text.length >= MIN_TEXT_LENGTH) {
        values.add(text)
      }
    }
  }
  return [...values].flatMap((value) => [...new Set([value, JSON.stringify(value).slice(1, -1)])])
}

async function assertNoRouteData(directories, publications) {
  const needles = sentinels(publications)
  for (const directory of directories) {
    for (const entry of await readdir(directory, { recursive: true, withFileTypes: true })) {
      if (!entry.isFile()) {
        continue
      }
      const path = join(entry.parentPath, entry.name)
      const raw = await readFile(path, 'utf8')
      const content = `${raw}\n${decoded(raw)}`
      const leaked = needles.find((needle) => content.includes(needle))
      if (leaked !== undefined) {
        throw new Error(`route data outside its guarded artifact: ${relative(directory, path)}`)
      }
    }
  }
}

/**
 * Moves a route page Nuxt output into `releaseDirectory` and validates that
 * no route identity or text from `publications` remains in the public site
 * or the loading shells. The Nuxt output is consumed.
 */
export async function arrangeRouteRelease({ nuxtOutput, releaseDirectory, publications }) {
  const publicDirectory = join(nuxtOutput, 'public')
  const artifacts = join(releaseDirectory, 'artifacts')
  const ordered = [...publications].sort((a, b) => a.route.id.localeCompare(b.route.id))
  for (const prefix of localePrefixes) {
    for (const { route, publicationToken } of ordered) {
      await moveRoutePage(
        join(publicDirectory, `${prefix}rutas`, route.id),
        join(artifacts, 'routes', `${prefix}${route.id}`, publicationToken),
        [route.id, publicationToken],
      )
    }
    await moveShell(join(publicDirectory, `${prefix}rutas`, SHELL_ROUTE_ID), join(artifacts, 'shell', prefix, 'index.html'))
  }
  await assertNoRouteDirectories(publicDirectory)
  await assertNoRouteData([publicDirectory, join(artifacts, 'shell')], ordered)
  await rename(publicDirectory, join(releaseDirectory, 'public'))
}
