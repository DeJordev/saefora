import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import {
  DEFAULT_INDEXNOW_ENDPOINT,
  INDEXNOW_BATCH_LIMIT,
  diffFingerprints,
  fingerprintRelease,
  normalizePublicHtml,
  notifyIndexNow,
  readIndexNowKey,
} from './indexnow.mjs'

const execFileAsync = promisify(execFile)
const scriptPath = fileURLToPath(new URL('./indexnow.mjs', import.meta.url))
const ROUTE_A = '11111111-1111-4111-8111-111111111111'
const ROUTE_B = '22222222-2222-4222-8222-222222222222'
const TOKEN_1 = 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA'
const TOKEN_2 = 'BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB'
const VALID_KEY = 'a1b2c3d4e5f6g7h8i9j0k1l2m3n4o5p6'

function pageHtml({
  lang = 'gl',
  title = 'Sae Fora',
  description = 'Tempo para o sendeirismo en Galicia.',
  canonical = 'https://saefora.com/',
  alternates = [],
  jsonLd,
  body = '<main id="main-content"><h1>Sae Fora</h1><p>Contido de proba</p></main>',
  buildId = '11111111-aaaa-4aaa-8aaa-111111111111',
  scriptHash = 'HashOne1',
  cssHash = 'CssOne1',
  prerenderedAt = 1798029907379,
  extraNoise = '',
} = {}) {
  const alternateTags = alternates
    .map(([hreflang, href]) => `<link rel="alternate" hreflang="${hreflang}" href="${href}">`)
    .join('')
  const ldTag = jsonLd === undefined
    ? ''
    : `<script type="application/ld+json">${JSON.stringify(jsonLd)}</script>`
  return `<!DOCTYPE html><html lang="${lang}"><head>`
    + `<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">`
    + `<title>${title}</title>`
    + `<script type="importmap">{"imports":{"#entry":"/_nuxt/${scriptHash}.js"}}</script>`
    + `<style>@layer components{.a{color:red}}</style>`
    + `<link rel="stylesheet" href="/_nuxt/entry.${cssHash}.css" crossorigin>`
    + `<link rel="preload" as="fetch" crossorigin="anonymous" href="/_payload.json?_b=${buildId}">`
    + `<link rel="modulepreload" as="script" crossorigin href="/_nuxt/${scriptHash}.js">`
    + `<link rel="canonical" href="${canonical}">${alternateTags}`
    + `<meta name="description" content="${description}">`
    + `<meta property="og:title" content="${title}">`
    + `<meta property="og:description" content="${description}">`
    + `${ldTag}</head><body>`
    + `<div id="__nuxt">${body}${extraNoise}</div>`
    + `<div id="teleports"></div>`
    + `<script>window.__NUXT__={};window.__NUXT__.config={app:{buildId:"${buildId}",buildAssetsDir:"/_nuxt/"}}</script>`
    + `<script type="application/json" id="__NUXT_DATA__" data-src="/_payload.json?_b=${buildId}">[{"prerenderedAt":1},${prerenderedAt}]</script>`
    + `</body></html>`
}

function sitemapFor(urls) {
  const entries = urls.map((loc) => `  <url>\n    <loc>${loc}</loc>\n  </url>\n`).join('')
  return `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${entries}</urlset>\n`
}

async function writeFileEnsured(path, content) {
  await mkdir(path.slice(0, path.lastIndexOf('/')), { recursive: true })
  await writeFile(path, content)
}

async function createReleaseFixture(root, {
  origin = 'https://saefora.com',
  buildId = '11111111-aaaa-4aaa-8aaa-111111111111',
  scriptHash = 'HashOne1',
  cssHash = 'CssOne1',
  prerenderedAt = 1798029907379,
  token = TOKEN_1,
  routeATitle = 'Ruta A · 10 km · Sae Fora',
  homeTitle = 'Sae Fora',
  homeDescription = 'Tempo para o sendeirismo en Galicia.',
  homeBody = '<main><h1>Sae Fora</h1></main>',
  homeJsonLd = { '@context': 'https://schema.org', '@type': 'WebSite', 'url': `${origin}/` },
  includeRouteB = false,
  includeTerritory = false,
  embedTokenInRouteHtml = false,
} = {}) {
  const urls = [`${origin}/`, `${origin}/rutas/`, `${origin}/rutas/${ROUTE_A}/`]
  if (includeRouteB) {
    urls.push(`${origin}/rutas/${ROUTE_B}/`)
  }
  if (includeTerritory) {
    urls.push(`${origin}/sendeirismo/lugo/`)
  }

  await writeFileEnsured(join(root, 'public/sitemap.xml'), sitemapFor(urls))
  await writeFileEnsured(join(root, 'public/index.html'), pageHtml({
    title: homeTitle,
    description: homeDescription,
    canonical: `${origin}/`,
    jsonLd: homeJsonLd,
    body: homeBody,
    buildId,
    scriptHash,
    cssHash,
    prerenderedAt,
  }))
  await writeFileEnsured(join(root, 'public/rutas/index.html'), pageHtml({
    title: 'Rutas · Sae Fora',
    description: 'Catálogo de rutas.',
    canonical: `${origin}/rutas/`,
    body: `<main><h1>Rutas</h1><a href="/rutas/${ROUTE_A}/">Ruta A</a></main>`,
    buildId,
    scriptHash,
    cssHash,
    prerenderedAt,
  }))
  await writeFileEnsured(join(root, `artifacts/routes/${ROUTE_A}/${token}/index.html`), pageHtml({
    title: routeATitle,
    description: 'Descrición da ruta A.',
    canonical: `${origin}/rutas/${ROUTE_A}/`,
    body: `<main><h1>Ruta A</h1></main>`,
    extraNoise: embedTokenInRouteHtml ? `<span data-token="${token}"></span>` : '',
    buildId,
    scriptHash,
    cssHash,
    prerenderedAt,
  }))
  if (includeRouteB) {
    await writeFileEnsured(join(root, `artifacts/routes/${ROUTE_B}/${token}/index.html`), pageHtml({
      title: 'Ruta B · 8 km · Sae Fora',
      description: 'Descrición da ruta B.',
      canonical: `${origin}/rutas/${ROUTE_B}/`,
      body: `<main><h1>Ruta B</h1></main>`,
      buildId,
      scriptHash,
      cssHash,
      prerenderedAt,
    }))
  }
  if (includeTerritory) {
    await writeFileEnsured(join(root, 'public/sendeirismo/lugo/index.html'), pageHtml({
      title: 'Sendeirismo en Lugo · Sae Fora',
      description: 'Rutas en Lugo.',
      canonical: `${origin}/sendeirismo/lugo/`,
      body: `<main><h1>Lugo</h1></main>`,
      buildId,
      scriptHash,
      cssHash,
      prerenderedAt,
    }))
  }
}

async function withIndexNowServer(handler, run) {
  const requests = []
  const server = createServer(async (req, res) => {
    const chunks = []
    for await (const chunk of req) {
      chunks.push(chunk)
    }
    const rawBody = Buffer.concat(chunks).toString('utf8')
    let body
    try {
      body = JSON.parse(rawBody)
    } catch {
      body = undefined
    }
    requests.push({ method: req.method, url: req.url, headers: req.headers, body, rawBody })
    await handler(req, res, body, requests.length)
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  const address = server.address()
  const endpoint = `http://127.0.0.1:${address.port}/indexnow`
  try {
    return await run({ endpoint, requests })
  } finally {
    await new Promise((resolve) => server.close(resolve))
  }
}

async function withTempDir(run) {
  const dir = await mkdtemp(join(tmpdir(), 'saefora-indexnow-'))
  try {
    return await run(dir)
  } finally {
    await rm(dir, { recursive: true, force: true })
  }
}

describe('indexnow', () => {
  it('exports the expected default endpoint and batch limit', () => {
    assert.equal(DEFAULT_INDEXNOW_ENDPOINT, 'https://api.indexnow.org/indexnow')
    assert.equal(INDEXNOW_BATCH_LIMIT, 10_000)
  })

  it('validates IndexNow keys from disk', async () => {
    await withTempDir(async (dir) => {
      const validFile = join(dir, `${VALID_KEY}.txt`)
      await writeFile(validFile, `${VALID_KEY}\n`)
      assert.equal(await readIndexNowKey(validFile), VALID_KEY)

      const tooShort = join(dir, 'short.txt')
      await writeFile(tooShort, 'short\n')
      await assert.rejects(() => readIndexNowKey(tooShort), /invalid IndexNow key/)

      const badChars = join(dir, 'bad.txt')
      await writeFile(badChars, 'valid_with_underscore\n')
      await assert.rejects(() => readIndexNowKey(badChars), /invalid IndexNow key/)

      // The key is served at /<key>.txt, so any other name is never verifiable.
      const misnamed = join(dir, 'misnamed.txt')
      await writeFile(misnamed, `${VALID_KEY}\n`)
      await assert.rejects(() => readIndexNowKey(misnamed), /must be named/)
    })
  })

  it('normalizes out build IDs, asset hashes, prerenderedAt, and rotated publication tokens', () => {
    const first = pageHtml({
      buildId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
      scriptHash: 'FirstJs1',
      cssHash: 'FirstCss1',
      prerenderedAt: 1000,
      extraNoise: `<a href="/_payload.json?_b=aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" data-t="${TOKEN_1}">x</a>`,
    })
    const second = pageHtml({
      buildId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb',
      scriptHash: 'SecondJs2',
      cssHash: 'SecondCss2',
      prerenderedAt: 9999,
      extraNoise: `<a href="/_payload.json?_b=bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb" data-t="${TOKEN_2}">x</a>`,
    })

    assert.equal(
      normalizePublicHtml(first, { publicationToken: TOKEN_1 }),
      normalizePublicHtml(second, { publicationToken: TOKEN_2 }),
    )
  })

  it('detects changes to title, description, structured data, and body HTML', () => {
    const base = normalizePublicHtml(pageHtml())
    assert.notEqual(base, normalizePublicHtml(pageHtml({ title: 'Outro título' })))
    assert.notEqual(base, normalizePublicHtml(pageHtml({ description: 'Outra descrición.' })))
    assert.notEqual(base, normalizePublicHtml(pageHtml({ jsonLd: { '@type': 'WebSite', 'name': 'Sae Fora' } })))
    assert.notEqual(base, normalizePublicHtml(pageHtml({ body: '<main><h1>Outro contido</h1></main>' })))
  })

  it('computes sorted added, changed, and deleted URLs', () => {
    const previous = {
      'https://saefora.com/': 'aaa',
      'https://saefora.com/deleted/': 'bbb',
      'https://saefora.com/rutas/': 'ccc',
    }
    const current = {
      'https://saefora.com/': 'aaa',
      'https://saefora.com/rutas/': 'ddd',
      'https://saefora.com/new/': 'eee',
    }
    assert.deepEqual(diffFingerprints(previous, current), [
      'https://saefora.com/deleted/',
      'https://saefora.com/new/',
      'https://saefora.com/rutas/',
    ])
  })

  it('sends 0 HTTP requests when rebuilding with new buildId, asset hashes, and rotated token', async () => {
    await withTempDir(async (dir) => {
      const release1 = join(dir, 'rel1')
      const release2 = join(dir, 'rel2')
      const stateFile = join(dir, 'state.json')
      const keyFile = join(dir, `${VALID_KEY}.txt`)
      await writeFile(keyFile, `${VALID_KEY}\n`)
      await createReleaseFixture(release1, {
        buildId: '11111111-1111-4111-8111-111111111111',
        scriptHash: 'BuildOne',
        cssHash: 'StyleOne',
        prerenderedAt: 1000,
        token: TOKEN_1,
        embedTokenInRouteHtml: true,
      })
      await createReleaseFixture(release2, {
        buildId: '22222222-2222-4222-8222-222222222222',
        scriptHash: 'BuildTwo',
        cssHash: 'StyleTwo',
        prerenderedAt: 2000,
        token: TOKEN_2,
        embedTokenInRouteHtml: true,
      })

      await withIndexNowServer((_req, res) => {
        res.writeHead(200)
        res.end()
      }, async ({ endpoint, requests }) => {
        const first = await notifyIndexNow({ releaseDir: release1, stateFile, keyFile, endpoint })
        assert.equal(first.status, 'accepted')
        assert.equal(first.submitted, 3)
        assert.equal(requests.length, 1)

        const second = await notifyIndexNow({ releaseDir: release2, stateFile, keyFile, endpoint })
        assert.equal(second.status, 'no-changes')
        assert.equal(second.submitted, 0)
        assert.equal(requests.length, 1)
      })
    })
  })

  it('reports only changed, added, and deleted URLs across releases', async () => {
    await withTempDir(async (dir) => {
      const release1 = join(dir, 'rel1')
      const release2 = join(dir, 'rel2')
      const release3 = join(dir, 'rel3')
      const stateFile = join(dir, 'state.json')
      const keyFile = join(dir, `${VALID_KEY}.txt`)
      await writeFile(keyFile, VALID_KEY)
      await createReleaseFixture(release1, { includeRouteB: true })
      await createReleaseFixture(release2, { routeATitle: 'Ruta A Actualizada · Sae Fora', includeRouteB: false, includeTerritory: true })
      await createReleaseFixture(release3, { routeATitle: 'Ruta A Actualizada · Sae Fora', includeRouteB: false, includeTerritory: true })

      await withIndexNowServer((_req, res) => {
        res.writeHead(202)
        res.end()
      }, async ({ endpoint, requests }) => {
        const initial = await notifyIndexNow({ releaseDir: release1, stateFile, keyFile, endpoint })
        assert.equal(initial.status, 'accepted')
        assert.equal(requests.length, 1)
        assert.equal(requests[0].method, 'POST')
        assert.equal(requests[0].headers['content-type'], 'application/json; charset=utf-8')
        assert.deepEqual(requests[0].body, {
          host: 'saefora.com',
          key: VALID_KEY,
          keyLocation: `https://saefora.com/${VALID_KEY}.txt`,
          urlList: [
            'https://saefora.com/',
            'https://saefora.com/rutas/',
            `https://saefora.com/rutas/${ROUTE_A}/`,
            `https://saefora.com/rutas/${ROUTE_B}/`,
          ],
        })

        const delta = await notifyIndexNow({ releaseDir: release2, stateFile, keyFile, endpoint })
        assert.equal(delta.status, 'accepted')
        assert.deepEqual(requests[1].body.urlList, [
          `https://saefora.com/rutas/${ROUTE_A}/`,
          `https://saefora.com/rutas/${ROUTE_B}/`,
          'https://saefora.com/sendeirismo/lugo/',
        ])

        const saved = JSON.parse(await readFile(stateFile, 'utf8'))
        assert.equal(`https://saefora.com/rutas/${ROUTE_B}/` in saved.urls, false)
        assert.equal('https://saefora.com/sendeirismo/lugo/' in saved.urls, true)

        const unchanged = await notifyIndexNow({ releaseDir: release3, stateFile, keyFile, endpoint })
        assert.equal(unchanged.status, 'no-changes')
        assert.equal(requests.length, 2)
      })
    })
  })

  it('does not update state on 403, 429, or timeout and retries the same URLs next run', async () => {
    for (const scenario of ['403', '429', 'timeout']) {
      await withTempDir(async (dir) => {
        const releaseDir = join(dir, 'rel')
        const stateFile = join(dir, 'state.json')
        const keyFile = join(dir, `${VALID_KEY}.txt`)
        await writeFile(keyFile, VALID_KEY)
        await createReleaseFixture(releaseDir)

        await withIndexNowServer((_req, res, _body, count) => {
          if (count === 1) {
            if (scenario === 'timeout') {
              const timer = setTimeout(() => {
                if (!res.writableEnded) {
                  res.writeHead(200)
                  res.end()
                }
              }, 300)
              res.once('close', () => clearTimeout(timer))
              return
            }
            res.writeHead(Number(scenario))
            res.end()
            return
          }
          res.writeHead(200)
          res.end()
        }, async ({ endpoint, requests }) => {
          const failed = await notifyIndexNow({
            releaseDir,
            stateFile,
            keyFile,
            endpoint,
            timeoutMs: scenario === 'timeout' ? 50 : 2000,
          })
          assert.equal(failed.status, 'failed', scenario)
          await assert.rejects(() => readFile(stateFile, 'utf8'), { code: 'ENOENT' })

          const retried = await notifyIndexNow({ releaseDir, stateFile, keyFile, endpoint, timeoutMs: 2000 })
          assert.equal(retried.status, 'accepted', scenario)
          assert.equal(requests.length, 2)
          assert.deepEqual(requests[1].body.urlList, requests[0].body.urlList)
        })
      })
    }
  })

  it('skips non-production origins without sending requests or creating state', async () => {
    for (const origin of ['http://127.0.0.1:4173', 'https://staging.saefora.com']) {
      await withTempDir(async (dir) => {
        const releaseDir = join(dir, 'rel')
        const stateFile = join(dir, 'state.json')
        const keyFile = join(dir, `${VALID_KEY}.txt`)
        await writeFile(keyFile, VALID_KEY)
        await createReleaseFixture(releaseDir, { origin })

        await withIndexNowServer((_req, res) => {
          res.writeHead(200)
          res.end()
        }, async ({ endpoint, requests }) => {
          const result = await notifyIndexNow({ releaseDir, stateFile, keyFile, endpoint })
          assert.equal(result.status, 'skipped-origin')
          assert.equal(requests.length, 0)
          await assert.rejects(() => readFile(stateFile, 'utf8'), { code: 'ENOENT' })
        })
      })
    }
  })

  it('rejects inconsistent sitemap origins or missing/ambiguous route token directories', async () => {
    await withTempDir(async (dir) => {
      const releaseDir = join(dir, 'rel')
      await createReleaseFixture(releaseDir)
      await writeFileEnsured(join(releaseDir, `artifacts/routes/${ROUTE_A}/${TOKEN_2}/index.html`), pageHtml())
      await assert.rejects(() => fingerprintRelease(releaseDir), /expected exactly one artifact token/)
    })

    await withTempDir(async (dir) => {
      const releaseDir = join(dir, 'rel')
      await createReleaseFixture(releaseDir)
      await writeFile(join(releaseDir, 'public/sitemap.xml'), sitemapFor(['https://saefora.com/', 'https://other.example/']))
      await assert.rejects(() => fingerprintRelease(releaseDir), /multiple origins/)
    })
  })

  it('exits 0 on accepted, no-changes, skipped-origin, and remote failure; exits 1 on bad args', async () => {
    await withTempDir(async (dir) => {
      const releaseDir = join(dir, 'rel')
      const stagingDir = join(dir, 'staging')
      const stateFile = join(dir, 'state.json')
      const keyFile = join(dir, `${VALID_KEY}.txt`)
      await writeFile(keyFile, VALID_KEY)
      await createReleaseFixture(releaseDir)
      await createReleaseFixture(stagingDir, { origin: 'https://staging.saefora.com' })

      await withIndexNowServer((_req, res, _body, count) => {
        res.writeHead(count === 1 ? 500 : 200)
        res.end()
      }, async ({ endpoint }) => {
        const remoteFail = await execFileAsync(process.execPath, [
          scriptPath, '--release', releaseDir, '--state', stateFile, '--key-file', keyFile, '--endpoint', endpoint,
        ])
        assert.match(remoteFail.stdout, /failed/)

        const accepted = await execFileAsync(process.execPath, [
          scriptPath, '--release', releaseDir, '--state', stateFile, '--key-file', keyFile, '--endpoint', endpoint,
        ])
        assert.match(accepted.stdout, /accepted/)

        const noChanges = await execFileAsync(process.execPath, [
          scriptPath, '--release', releaseDir, '--state', stateFile, '--key-file', keyFile, '--endpoint', endpoint,
        ])
        assert.match(noChanges.stdout, /no-changes/)

        const skipped = await execFileAsync(process.execPath, [
          scriptPath, '--release', stagingDir, '--state', stateFile, '--key-file', keyFile, '--endpoint', endpoint,
        ])
        assert.match(skipped.stdout, /skipped-origin/)
      })

      await assert.rejects(
        () => execFileAsync(process.execPath, [scriptPath, '--bad-flag']),
        (error) => error.code === 1 && /usage:/.test(error.stderr),
      )
    })
  })
})
