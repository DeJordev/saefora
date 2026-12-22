import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'

import { DEFAULT_SITE_ORIGIN, robotsTxt, SECTION_PATHS, siteOrigin, sitemapXml } from './sitemap.mjs'

const publicFile = (name) => readFile(new URL(`../public/${name}`, import.meta.url), 'utf8')
const locs = (xml) => [...xml.matchAll(/<loc>([^<]*)<\/loc>/g)].map((match) => match[1])

const ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'
const OTHER = '7e9d1c3b-5a2f-4e6d-8c0b-1a3f5e7d9b22'

test('defaults to the production origin when none is configured', () => {
  assert.equal(siteOrigin(undefined), DEFAULT_SITE_ORIGIN)
  assert.equal(siteOrigin(''), DEFAULT_SITE_ORIGIN)
  assert.equal(DEFAULT_SITE_ORIGIN, 'https://saefora.com')
})

test('accepts an HTTP or HTTPS origin', () => {
  assert.equal(siteOrigin('https://staging.example.org'), 'https://staging.example.org')
  assert.equal(siteOrigin('http://127.0.0.1:8443'), 'http://127.0.0.1:8443')
})

for (const invalid of [
  'https://saefora.com/',
  'https://saefora.com/es',
  'https://saefora.com?x=1',
  'https://saefora.com#top',
  'ftp://saefora.com',
  'saefora.com',
  'https://user@saefora.com',
  'HTTPS://SAEFORA.COM',
]) {
  test(`rejects the invalid origin ${invalid}`, () => {
    assert.throws(() => siteOrigin(invalid), /SAEFORA_SITE_ORIGIN/)
  })
}

test('the committed base robots.txt and sitemap.xml are the default generated ones', async () => {
  assert.equal(await publicFile('robots.txt'), robotsTxt(DEFAULT_SITE_ORIGIN))
  assert.equal(await publicFile('sitemap.xml'), sitemapXml(DEFAULT_SITE_ORIGIN))
})

test('lists the forty section pages under the configured origin', () => {
  const listed = locs(sitemapXml('https://staging.example.org'))
  assert.equal(listed.length, 40)
  assert.deepEqual(listed, Object.values(SECTION_PATHS).flatMap(({ gl, es, en, fr, de }) => [gl, es, en, fr, de]).map((path) => `https://staging.example.org${path}`))
  assert.match(robotsTxt('https://staging.example.org'), /^Sitemap: https:\/\/staging\.example\.org\/sitemap\.xml$/m)
})

test('adds each route in every locale with all alternates and x-default, ordered by id', () => {
  const xml = sitemapXml(DEFAULT_SITE_ORIGIN, [{ id: OTHER }, { id: ID }])
  const prefixes = { gl: 'rutas', es: 'es/rutas', en: 'en/routes', fr: 'fr/itineraires', de: 'de/routen' }
  assert.deepEqual(locs(xml).slice(40), [ID, OTHER].flatMap((id) => (
    Object.values(prefixes).map((prefix) => `https://saefora.com/${prefix}/${id}/`))))
  const entry = xml.slice(xml.indexOf(`<loc>https://saefora.com/de/routen/${ID}/</loc>`)).split('</url>')[0]
  for (const [language, prefix] of [...Object.entries(prefixes), ['x-default', 'rutas']]) {
    assert.match(entry, new RegExp(`hreflang="${language}" href="https://saefora.com/${prefix}/${ID}/"`))
  }
  assert.equal(sitemapXml(DEFAULT_SITE_ORIGIN, [{ id: ID }, { id: OTHER }]), xml)
})

// The lastmod of each listed URL, or undefined where the sitemap declares none.
const lastmods = (xml) => Object.fromEntries([...xml.matchAll(/<url>([\s\S]*?)<\/url>/g)]
  .map(([, entry]) => [entry.match(/<loc>https:\/\/saefora\.com([^<]*)<\/loc>/)[1], entry.match(/<lastmod>([^<]*)<\/lastmod>/)?.[1]]))

test('dates each route in every locale and each catalogue with its latest route', () => {
  const dates = lastmods(sitemapXml(DEFAULT_SITE_ORIGIN, [
    { id: OTHER, lastModified: '2026-12-01' },
    { id: ID, lastModified: '2026-11-20' },
  ]))
  for (const catalogue of Object.values(SECTION_PATHS.routes)) {
    assert.equal(dates[`${catalogue}${ID}/`], '2026-11-20')
    assert.equal(dates[`${catalogue}${OTHER}/`], '2026-12-01')
    assert.equal(dates[catalogue], '2026-12-01')
  }
  assert.equal(dates['/'], undefined)
  assert.equal(dates['/metodoloxia/'], undefined)
})

test('omits the date of a route without one and of a catalogue without dated routes', () => {
  const mixed = lastmods(sitemapXml(DEFAULT_SITE_ORIGIN, [{ id: ID }, { id: OTHER, lastModified: '2026-12-01' }]))
  assert.equal(mixed[`/rutas/${ID}/`], undefined)
  assert.equal(mixed['/rutas/'], '2026-12-01')
  assert.doesNotMatch(sitemapXml(DEFAULT_SITE_ORIGIN, [{ id: ID }]), /lastmod/)
})

test('refuses a route entry that is not a route id', () => {
  assert.throws(() => sitemapXml(DEFAULT_SITE_ORIGIN, [{ id: `${ID}?token=x` }]), /route id/)
})

test('refuses a route entry whose lastModified is not a calendar day', () => {
  assert.throws(() => sitemapXml(DEFAULT_SITE_ORIGIN, [{ id: ID, lastModified: '20/11/2026' }]), /calendar day/)
  assert.throws(() => sitemapXml(DEFAULT_SITE_ORIGIN, [{ id: ID, lastModified: '2026-11-20</lastmod>' }]), /calendar day/)
})
