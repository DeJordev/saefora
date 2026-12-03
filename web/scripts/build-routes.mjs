// Orchestrates local route page generation: collect the public input from a
// local API, generate in owned staging, then activate the complete release.
//
// Output root layout, owned through its marker file:
//   .saefora-route-pages      ownership marker
//   releases/<name>/          complete, validated releases
//   current -> releases/<name> symlink replaced atomically by rename(2)
//   staging-*/                in-progress work, always removed
// A failure at any step leaves `current` on the previous release. Release
// retention, event coalescing, scheduling, the web-root switch and
// deployment belong to platform operations.
import { spawn } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { lstat, mkdir, mkdtemp, readdir, readFile, rename, rm, stat, symlink, writeFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { homedir } from 'node:os'
import { dirname, isAbsolute, join, parse, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

import { collectRouteDetailInput, writeRouteDetailInput } from './route-detail-input.mjs'
import { arrangeRouteRelease } from './route-detail-output.mjs'
import { siteOrigin as validSiteOrigin } from './sitemap.mjs'

const MARKER = '.saefora-route-pages'
const defaultWebRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')

function defaultReleaseName() {
  return `${new Date().toISOString().replace(/[:.]/g, '-')}-${randomUUID().slice(0, 8)}`
}

function contains(parent, child) {
  const path = relative(parent, child)
  return path === '' || (!path.startsWith('..') && !isAbsolute(path))
}

async function exists(path) {
  try {
    await lstat(path)
    return true
  } catch (error) {
    if (error.code === 'ENOENT') {
      return false
    }
    throw error
  }
}

// Refuses roots whose replacement could touch unrelated files: the
// filesystem root, the home directory, the web project or its ancestors, and
// any existing path without the ownership marker.
async function claimOutputRoot(outputRoot, webRoot) {
  if (!isAbsolute(outputRoot)) {
    throw new Error(`the route page output must be an absolute path: ${outputRoot}`)
  }
  const root = resolve(outputRoot)
  const web = resolve(webRoot)
  if (root === parse(root).root || root === resolve(homedir()) || contains(web, root) || contains(root, web)) {
    throw new Error(`unsafe route page output: ${root}`)
  }
  if (await exists(root)) {
    const owned = (await stat(root)).isDirectory()
      && ((await readdir(root)).length === 0 || await exists(join(root, MARKER)))
    if (!owned) {
      throw new Error(`existing path is not a route page output: ${root}`)
    }
  }
  await mkdir(root, { recursive: true })
  await writeFile(join(root, MARKER), '')
  return root
}

async function activate(root, releaseDirectory) {
  const link = join(root, `current.${randomUUID()}`)
  await symlink(relative(root, releaseDirectory), link)
  try {
    await rename(link, join(root, 'current'))
  } catch (error) {
    await rm(link, { force: true })
    throw error
  }
}

async function runNuxtGenerate({ webRoot, inputDirectory, outputDirectory, signal }) {
  const manifest = createRequire(join(webRoot, 'package.json')).resolve('nuxt/package.json')
  const nuxt = join(dirname(manifest), JSON.parse(await readFile(manifest, 'utf8')).bin.nuxt)
  const child = spawn(process.execPath, [nuxt, 'generate'], {
    cwd: webRoot,
    env: { ...process.env, SAEFORA_ROUTE_DETAIL_INPUT: inputDirectory, SAEFORA_ROUTE_PAGES_OUTPUT: outputDirectory },
    signal,
    stdio: 'inherit',
  })
  return new Promise((resolveRun, rejectRun) => {
    let failure
    let terminationTimer
    // AbortError reports the signal, not process completion. Keep ownership
    // until close, forcing termination if graceful shutdown does not finish.
    child.once('error', (error) => {
      failure = error
      if (error.name === 'AbortError') {
        terminationTimer = setTimeout(() => child.kill('SIGKILL'), 1000)
      }
    })
    child.once('close', (code, exitSignal) => {
      clearTimeout(terminationTimer)
      if (failure) {
        rejectRun(failure)
        return
      }
      if (code === 0) {
        resolveRun()
        return
      }
      rejectRun(new Error(`nuxt generate failed (${exitSignal ?? `exit ${code}`})`))
    })
  })
}

/**
 * Generates the whole site with the route pages in `workDirectory` and
 * arranges it into the guarded release layout.
 */
export async function generateRoutePages({ webRoot = defaultWebRoot, inputDirectory, releaseDirectory, workDirectory, siteOrigin, signal }) {
  const outputDirectory = join(workDirectory, 'nuxt')
  await runNuxtGenerate({ webRoot, inputDirectory, outputDirectory, signal })
  const publications = []
  for (const file of (await readdir(inputDirectory)).sort()) {
    publications.push(JSON.parse(await readFile(join(inputDirectory, file), 'utf8')))
  }
  await arrangeRouteRelease({ nuxtOutput: outputDirectory, releaseDirectory, publications, siteOrigin })
}

/**
 * Builds and activates one complete local release of route pages. `generate`
 * receives the public input directory, the sorted route ids, the validated
 * public site origin and a private work directory, and must write the whole
 * release into `releaseDirectory`. An invalid `siteOrigin` (empty means the
 * production default) fails before anything is collected or written.
 * Resolves with the active release path and the number of generated routes.
 */
export async function buildRoutes({
  apiBase,
  outputRoot,
  generate = generateRoutePages,
  signal,
  webRoot = defaultWebRoot,
  collect = collectRouteDetailInput,
  releaseName = defaultReleaseName,
  siteOrigin,
}) {
  const origin = validSiteOrigin(siteOrigin)
  const root = await claimOutputRoot(outputRoot, webRoot)
  const staging = await mkdtemp(join(root, 'staging-'))
  try {
    const publications = await collect({ apiBase, signal })
    signal?.throwIfAborted()
    const inputDirectory = join(staging, 'input')
    await writeRouteDetailInput(inputDirectory, publications)
    const routeIds = publications.map((publication) => publication.route.id).sort()
    const stagedRelease = join(staging, 'release')
    await mkdir(stagedRelease)
    await generate({ inputDirectory, routeIds, releaseDirectory: stagedRelease, workDirectory: staging, siteOrigin: origin, signal })
    signal?.throwIfAborted()

    await mkdir(join(root, 'releases'), { recursive: true })
    const release = join(root, 'releases', releaseName())
    if (await exists(release)) {
      throw new Error(`release already exists: ${release}`)
    }
    await rename(stagedRelease, release)
    try {
      await activate(root, release)
    } catch (error) {
      await rm(release, { recursive: true, force: true })
      throw error
    }
    return { release, routes: routeIds.length }
  } finally {
    await rm(staging, { recursive: true, force: true })
  }
}

const USAGE = 'usage: build-routes (--api-base http://127.0.0.1:<port> | --empty-catalog) --output <absolute directory>'

/**
 * Reads the command line into `buildRoutes` options. `--empty-catalog`
 * builds a release with no routes without contacting any API, for a first
 * deployment before the API exists; it excludes `--api-base`. Throws the
 * usage message for any other combination or an unknown option.
 */
export function buildRoutesOptions(argv) {
  let values
  try {
    ({ values } = parseArgs({
      args: argv,
      options: { 'api-base': { type: 'string' }, 'empty-catalog': { type: 'boolean' }, output: { type: 'string' } },
    }))
  } catch {
    throw new Error(USAGE)
  }
  const emptyCatalog = values['empty-catalog'] === true
  if (!values.output || (emptyCatalog ? values['api-base'] !== undefined : !values['api-base'])) {
    throw new Error(USAGE)
  }
  if (emptyCatalog) {
    return { outputRoot: values.output, collect: async () => [] }
  }
  return { apiBase: values['api-base'], outputRoot: values.output }
}

async function main() {
  const options = buildRoutesOptions(process.argv.slice(2))
  const controller = new AbortController()
  for (const name of ['SIGINT', 'SIGTERM']) {
    process.once(name, () => controller.abort())
  }
  const { release, routes } = await buildRoutes({
    ...options,
    siteOrigin: process.env.SAEFORA_SITE_ORIGIN,
    signal: controller.signal,
  })
  console.log(`activated ${release} with ${routes} routes`)
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`build-routes: ${error.message}`)
    process.exitCode = 1
  })
}
