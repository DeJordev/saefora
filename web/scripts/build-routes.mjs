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
import { randomUUID } from 'node:crypto'
import { lstat, mkdir, mkdtemp, readdir, rename, rm, stat, symlink, writeFile } from 'node:fs/promises'
import { homedir } from 'node:os'
import { dirname, isAbsolute, join, parse, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { collectRouteDetailInput, writeRouteDetailInput } from './route-detail-input.mjs'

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
  if (!(await exists(root))) {
    await mkdir(root, { recursive: true })
    await writeFile(join(root, MARKER), '')
    return root
  }
  const owned = (await stat(root)).isDirectory()
    && ((await readdir(root)).length === 0 || await exists(join(root, MARKER)))
  if (!owned) {
    throw new Error(`existing path is not a route page output: ${root}`)
  }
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

/**
 * Builds and activates one complete local release of route pages. `generate`
 * receives the public input directory and the sorted route ids, and must
 * write the whole release into `releaseDirectory`. Resolves with the active
 * release path and the number of generated routes.
 */
export async function buildRoutes({
  apiBase,
  outputRoot,
  generate,
  signal,
  webRoot = defaultWebRoot,
  collect = collectRouteDetailInput,
  releaseName = defaultReleaseName,
}) {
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
    await generate({ inputDirectory, routeIds, releaseDirectory: stagedRelease, signal })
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
