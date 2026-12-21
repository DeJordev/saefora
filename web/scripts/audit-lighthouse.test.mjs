import assert from 'node:assert/strict'
import test from 'node:test'

import { auditPaths, failedAuditsOf, formatReport, scoresOf } from './audit-lighthouse.mjs'

test('audits the home, section entry and trust pages in every published locale', () => {
  assert.deepEqual(auditPaths(), [
    '/', '/es/', '/en/', '/fr/', '/de/',
    '/rutas/', '/es/rutas/', '/en/routes/', '/fr/itineraires/', '/de/routen/',
    '/localizacions/', '/es/localizaciones/', '/en/locations/', '/fr/lieux/', '/de/orte/',
    '/observacions/', '/es/observaciones/', '/en/observations/', '/fr/observations/', '/de/beobachtungen/',
    '/metodoloxia/', '/es/metodologia/', '/en/methodology/', '/fr/methodologie/', '/de/methodik/',
    '/fontes-e-licenzas/', '/es/fuentes-y-licencias/', '/en/sources-and-licenses/', '/fr/sources-et-licences/', '/de/quellen-und-lizenzen/',
    '/privacidade-e-condicions/', '/es/privacidad-y-condiciones/', '/en/privacy-and-terms/', '/fr/confidentialite-et-conditions/', '/de/datenschutz-und-bedingungen/',
    '/estado-do-servizo/', '/es/estado-del-servicio/', '/en/service-status/', '/fr/etat-du-service/', '/de/dienststatus/',
  ])
})

test('rounds category scores and keeps a missing score visible', () => {
  const lhr = { categories: { 'performance': { score: 0.987 }, 'accessibility': { score: 1 }, 'best-practices': { score: null } } }

  assert.deepEqual(scoresOf(lhr), { 'performance': 99, 'accessibility': 100, 'best-practices': null, 'seo': null })
})

test('formats one aligned row per page and form factor', () => {
  const report = formatReport([
    { path: '/', formFactor: 'mobile', scores: { 'performance': 99, 'accessibility': 100, 'best-practices': 100, 'seo': null } },
  ])

  assert.equal(report, [
    'page  form factor  performance  accessibility  best-practices  seo',
    '/     mobile       99           100            100             -',
  ].join('\n'))
})

test('lists the weighted audits that lower a category, once each', () => {
  const lhr = {
    categories: {
      'performance': { auditRefs: [{ id: 'unused-javascript', weight: 0 }, { id: 'largest-contentful-paint', weight: 25 }] },
      'accessibility': { auditRefs: [{ id: 'color-contrast', weight: 7 }] },
      'best-practices': { auditRefs: [{ id: 'errors-in-console', weight: 1 }] },
      'seo': { auditRefs: [{ id: 'robots-txt', weight: 1 }, { id: 'color-contrast', weight: 7 }] },
    },
    audits: {
      'unused-javascript': { score: 0 },
      'largest-contentful-paint': { score: 0.98 },
      'color-contrast': { score: 1 },
      'errors-in-console': { score: 0 },
      'robots-txt': { score: null },
    },
  }

  assert.deepEqual(failedAuditsOf(lhr), ['largest-contentful-paint', 'errors-in-console'])
})

test('appends the failed audits of each row below the scores', () => {
  const report = formatReport([
    { path: '/', formFactor: 'mobile', scores: { 'performance': 100, 'accessibility': 100, 'best-practices': 100, 'seo': 100 }, failed: [] },
    { path: '/rutas/', formFactor: 'desktop', scores: { 'performance': 99, 'accessibility': 100, 'best-practices': 96, 'seo': 100 }, failed: ['errors-in-console', 'largest-contentful-paint'] },
  ])

  assert.equal(report, [
    'page     form factor  performance  accessibility  best-practices  seo',
    '/        mobile       100          100            100             100',
    '/rutas/  desktop      99           100            96              100',
    '',
    'failed audits',
    '/rutas/ desktop: errors-in-console, largest-contentful-paint',
  ].join('\n'))
})
