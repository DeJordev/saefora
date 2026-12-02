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

test('lists the sixteen section pages under the configured origin', () => {
  const listed = locs(sitemapXml('https://staging.example.org'))
  assert.equal(listed.length, 16)
  assert.deepEqual(listed, Object.values(SECTION_PATHS).flatMap(({ gl, es }) => [gl, es]).map((path) => `https://staging.example.org${path}`))
  assert.match(robotsTxt('https://staging.example.org'), /^Sitemap: https:\/\/staging\.example\.org\/sitemap\.xml$/m)
})

test('adds each route in both locales with gl, es and x-default alternates, ordered by id', () => {
  const xml = sitemapXml(DEFAULT_SITE_ORIGIN, [OTHER, ID])
  assert.deepEqual(locs(xml).slice(16), [
    `https://saefora.com/rutas/${ID}/`,
    `https://saefora.com/es/rutas/${ID}/`,
    `https://saefora.com/rutas/${OTHER}/`,
    `https://saefora.com/es/rutas/${OTHER}/`,
  ])
  const entry = xml.slice(xml.indexOf(`<loc>https://saefora.com/es/rutas/${ID}/</loc>`)).split('</url>')[0]
  assert.match(entry, new RegExp(`hreflang="gl" href="https://saefora.com/rutas/${ID}/"`))
  assert.match(entry, new RegExp(`hreflang="es" href="https://saefora.com/es/rutas/${ID}/"`))
  assert.match(entry, new RegExp(`hreflang="x-default" href="https://saefora.com/rutas/${ID}/"`))
  assert.equal(sitemapXml(DEFAULT_SITE_ORIGIN, [ID, OTHER]), xml)
})

test('refuses a route entry that is not a route id', () => {
  assert.throws(() => sitemapXml(DEFAULT_SITE_ORIGIN, [`${ID}?token=x`]), /route id/)
})
