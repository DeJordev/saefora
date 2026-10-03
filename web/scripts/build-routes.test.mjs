import assert from 'node:assert/strict'
import { mkdir, mkdtemp, readdir, readFile, readlink, rm, writeFile } from 'node:fs/promises'
import { homedir, tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

import { buildRoutes } from './build-routes.mjs'

const API = 'http://127.0.0.1:8080'
const TOKEN = `${'A'.repeat(42)}_`
const ids = ['00000000-0000-4000-8000-000000000002', '00000000-0000-4000-8000-000000000001']

function publication(id) {
  return { route: { id, name: { gl: `Ruta ${id}` } }, publicationToken: TOKEN }
}

async function workspace(t) {
  const directory = await mkdtemp(join(tmpdir(), 'saefora-build-routes-'))
  t.after(() => rm(directory, { recursive: true, force: true }))
  const webRoot = join(directory, 'web')
  await mkdir(webRoot)
  return { directory, webRoot, outputRoot: join(directory, 'route-pages') }
}

// Records what generation saw and writes a minimal release.
function fakeGenerate(seen = []) {
  return async ({ inputDirectory, routeIds, releaseDirectory }) => {
    seen.push({ inputFiles: (await readdir(inputDirectory)).sort(), routeIds })
    await mkdir(join(releaseDirectory, 'public'), { recursive: true })
    await writeFile(join(releaseDirectory, 'public', 'index.html'), `routes:${routeIds.join(',')}`)
  }
}

function options(paths, overrides = {}) {
  let count = 0
  return {
    apiBase: API,
    outputRoot: paths.outputRoot,
    webRoot: paths.webRoot,
    collect: async () => ids.map(publication),
    generate: fakeGenerate(),
    releaseName: () => `release-${(count += 1)}`,
    ...overrides,
  }
}

async function current(outputRoot) {
  return readlink(join(outputRoot, 'current'))
}

test('generates from public input in owned staging and activates the complete release', async (t) => {
  const paths = await workspace(t)
  const seen = []

  const result = await buildRoutes(options(paths, { generate: fakeGenerate(seen) }))

  assert.deepEqual(seen, [{ inputFiles: ids.map((id) => `${id}.json`).sort(), routeIds: [...ids].sort() }])
  assert.equal(await current(paths.outputRoot), join('releases', 'release-1'))
  assert.equal(result.release, join(paths.outputRoot, 'releases', 'release-1'))
  assert.equal(result.routes, 2)
  assert.equal(await readFile(join(paths.outputRoot, 'current', 'public', 'index.html'), 'utf8'), `routes:${[...ids].sort().join(',')}`)
  assert.deepEqual((await readdir(join(paths.outputRoot, 'current'))).sort(), ['public'])
  assert.deepEqual((await readdir(paths.outputRoot)).sort(), ['.saefora-route-pages', 'current', 'releases'])
})

test('passes the requested API base and cancellation signal to collection', async (t) => {
  const paths = await workspace(t)
  const controller = new AbortController()
  let received

  await buildRoutes(options(paths, {
    signal: controller.signal,
    collect: async (input) => {
      received = input
      return []
    },
  }))

  assert.equal(received.apiBase, API)
  assert.equal(received.signal, controller.signal)
})

test('activates an empty catalogue as a complete release', async (t) => {
  const paths = await workspace(t)
  const seen = []

  await buildRoutes(options(paths, { collect: async () => [], generate: fakeGenerate(seen) }))

  assert.deepEqual(seen, [{ inputFiles: [], routeIds: [] }])
  assert.equal(await current(paths.outputRoot), join('releases', 'release-1'))
})

test('replaces the active release atomically and keeps the previous release', async (t) => {
  const paths = await workspace(t)
  const build = options(paths)

  await buildRoutes(build)
  await buildRoutes(build)

  assert.equal(await current(paths.outputRoot), join('releases', 'release-2'))
  assert.deepEqual((await readdir(join(paths.outputRoot, 'releases'))).sort(), ['release-1', 'release-2'])
})

const failures = [
  ['collection', { collect: async () => Promise.reject(new Error('catalogue page answered 500')) }, /answered 500/],
  ['generation', { generate: async () => Promise.reject(new Error('nuxt failed')) }, /nuxt failed/],
  ['an existing release name', { releaseName: () => 'release-1' }, /release-1/],
]

for (const [name, overrides, message] of failures) {
  test(`keeps the previous release selected after failed ${name}`, async (t) => {
    const paths = await workspace(t)
    await buildRoutes(options(paths))

    await assert.rejects(buildRoutes(options(paths, overrides)), message)

    assert.equal(await current(paths.outputRoot), join('releases', 'release-1'))
    assert.deepEqual((await readdir(paths.outputRoot)).sort(), ['.saefora-route-pages', 'current', 'releases'])
    assert.deepEqual(await readdir(join(paths.outputRoot, 'releases')), ['release-1'])
  })
}

test('stops on cancellation during generation and removes staging', async (t) => {
  const paths = await workspace(t)
  const controller = new AbortController()

  await assert.rejects(buildRoutes(options(paths, {
    signal: controller.signal,
    generate: async (input) => {
      await fakeGenerate()(input)
      controller.abort()
    },
  })), { name: 'AbortError' })

  assert.deepEqual((await readdir(paths.outputRoot)).sort(), ['.saefora-route-pages'])
})

test('rejects input that is not the public publication shape before generation', async (t) => {
  const paths = await workspace(t)
  const seen = []

  await assert.rejects(buildRoutes(options(paths, {
    collect: async () => [{ route: { id: '../escape' }, publicationToken: TOKEN }],
    generate: fakeGenerate(seen),
  })), /malformed route id/)

  assert.deepEqual(seen, [])
})

const unsafe = [
  ['a relative path', () => 'route-pages', /absolute/],
  ['the filesystem root', () => '/', /unsafe/],
  ['the home directory', () => homedir(), /unsafe/],
  ['a directory inside the web project', (paths) => join(paths.webRoot, '.output'), /unsafe/],
  ['an ancestor of the web project', (paths) => paths.directory, /unsafe/],
]

for (const [name, outputRoot, message] of unsafe) {
  test(`refuses ${name} as output`, async (t) => {
    const paths = await workspace(t)
    let collected = false

    await assert.rejects(buildRoutes(options(paths, {
      outputRoot: outputRoot(paths),
      collect: async () => {
        collected = true
        return []
      },
    })), message)

    assert.equal(collected, false)
  })
}

test('refuses an existing directory it does not own', async (t) => {
  const paths = await workspace(t)
  await mkdir(paths.outputRoot)
  await writeFile(join(paths.outputRoot, 'notes.txt'), 'keep')

  await assert.rejects(buildRoutes(options(paths)), /not a route page output/)

  assert.deepEqual(await readdir(paths.outputRoot), ['notes.txt'])
})

test('refuses an output path that is a file', async (t) => {
  const paths = await workspace(t)
  await writeFile(paths.outputRoot, 'file')

  await assert.rejects(buildRoutes(options(paths)), /not a route page output/)
})
