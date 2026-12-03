import assert from 'node:assert/strict'
import { mkdir, mkdtemp, readdir, readFile, readlink, rm, writeFile } from 'node:fs/promises'
import { homedir, tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

import { buildRoutes, buildRoutesOptions, generateRoutePages } from './build-routes.mjs'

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

test('passes the configured site origin to generation, defaulting to production', async (t) => {
  const paths = await workspace(t)
  const origins = []
  const generate = async (input) => {
    origins.push(input.siteOrigin)
    await fakeGenerate()(input)
  }

  await buildRoutes(options(paths, { generate }))
  await buildRoutes(options(paths, { generate, siteOrigin: 'https://staging.example.org', releaseName: () => 'release-2' }))

  assert.deepEqual(origins, ['https://saefora.com', 'https://staging.example.org'])
})

test('rejects an invalid site origin before collecting or touching the output', async (t) => {
  const paths = await workspace(t)
  let collected = false

  await assert.rejects(
    buildRoutes(options(paths, { siteOrigin: 'https://saefora.com/es', collect: async () => { collected = true; return [] } })),
    /SAEFORA_SITE_ORIGIN/,
  )

  assert.equal(collected, false)
  await assert.rejects(readdir(paths.outputRoot), { code: 'ENOENT' })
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

test('reads the API base and output from the command line', () => {
  const parsed = buildRoutesOptions(['--api-base', API, '--output', '/srv/route-pages'])

  assert.equal(parsed.apiBase, API)
  assert.equal(parsed.outputRoot, '/srv/route-pages')
  assert.equal(parsed.collect, undefined)
})

test('builds an empty catalogue without an API when asked for one', async (t) => {
  const paths = await workspace(t)
  const seen = []
  const parsed = buildRoutesOptions(['--empty-catalog', '--output', paths.outputRoot])
  const unreachable = async () => { throw new Error('network opened') }
  const originalFetch = globalThis.fetch
  globalThis.fetch = unreachable
  t.after(() => { globalThis.fetch = originalFetch })

  const result = await buildRoutes({ ...parsed, webRoot: paths.webRoot, generate: fakeGenerate(seen), releaseName: () => 'empty' })

  assert.equal(parsed.apiBase, undefined)
  assert.deepEqual(seen, [{ inputFiles: [], routeIds: [] }])
  assert.equal(result.routes, 0)
  assert.equal(await current(paths.outputRoot), join('releases', 'empty'))
})

for (const [name, argv] of [
  ['an empty catalogue with an API base', ['--empty-catalog', '--api-base', API, '--output', '/srv/route-pages']],
  ['an empty catalogue with an empty API base', ['--empty-catalog', '--api-base', '', '--output', '/srv/route-pages']],
  ['neither an API base nor an empty catalogue', ['--output', '/srv/route-pages']],
  ['a missing output', ['--empty-catalog']],
  ['an unknown option', ['--api-base', API, '--output', '/srv/route-pages', '--routes', '1']],
]) {
  test(`rejects ${name} on the command line`, () => {
    assert.throws(() => buildRoutesOptions(argv), /usage: build-routes/)
  })
}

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

// A real subprocess with file gates makes cancellation ordering observable
// without assuming how quickly the operating system delivers SIGTERM.
async function cancellableNuxt(t, paths, ignoresTermination) {
  const pkg = join(paths.webRoot, 'node_modules', 'nuxt')
  await mkdir(pkg, { recursive: true })
  await writeFile(join(paths.webRoot, 'package.json'), '{}')
  await writeFile(join(pkg, 'package.json'), JSON.stringify({ bin: { nuxt: 'fixture.mjs' } }))
  const ready = join(paths.directory, 'ready')
  const stopping = join(paths.directory, 'stopping')
  const finish = join(paths.directory, 'finish')
  await writeFile(join(pkg, 'fixture.mjs'), `
    import { existsSync, writeFileSync } from 'node:fs';
    process.on('SIGTERM', () => writeFileSync(${JSON.stringify(stopping)}, 'stopping'));
    writeFileSync(${JSON.stringify(ready)}, String(process.pid));
    setInterval(() => { if (!${ignoresTermination} && existsSync(${JSON.stringify(finish)})) process.exit(0) }, 10);
  `)
  const child = { pid: undefined }
  t.after(async () => {
    try { process.kill(child.pid, 'SIGKILL') } catch { /* Already stopped or never started. */ }
  })
  return { ready, stopping, finish, child }
}

async function waitForFile(path) {
  for (let attempt = 0; attempt < 500; attempt += 1) {
    try { return await readFile(path, 'utf8') } catch (error) {
      if (error.code !== 'ENOENT') throw error
    }
    await new Promise((resolveWait) => setTimeout(resolveWait, 10))
  }
  throw new Error(`subprocess did not reach ${path}`)
}

for (const ignoresTermination of [false, true]) {
  test(`cancellation waits for the real generator before cleanup (ignores termination: ${ignoresTermination})`, async (t) => {
    const paths = await workspace(t)
    await buildRoutes(options(paths))
    const gates = await cancellableNuxt(t, paths, ignoresTermination)
    const controller = new AbortController()
    let settled = false
    const result = buildRoutes(options(paths, {
      signal: controller.signal,
      generate: (input) => generateRoutePages({ ...input, webRoot: paths.webRoot }),
    })).catch((error) => { settled = true; return error })
    const pid = Number(await waitForFile(gates.ready))
    gates.child.pid = pid
    controller.abort()
    await waitForFile(gates.stopping)
    try {
      assert.equal(settled, false, 'generation must own the child until it exits')
      assert.ok((await readdir(paths.outputRoot)).some((name) => name.startsWith('staging-')))
    } finally {
      if (!ignoresTermination) await writeFile(gates.finish, 'finish')
    }
    assert.equal((await result).name, 'AbortError')
    assert.throws(() => process.kill(pid, 0), { code: 'ESRCH' })
    assert.equal(await current(paths.outputRoot), join('releases', 'release-1'))
    assert.deepEqual((await readdir(paths.outputRoot)).sort(), ['.saefora-route-pages', 'current', 'releases'])
  })
}
