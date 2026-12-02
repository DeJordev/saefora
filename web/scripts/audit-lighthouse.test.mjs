import assert from 'node:assert/strict'
import test from 'node:test'

import { formatReport, scoresOf, staticAuditPaths } from './audit-lighthouse.mjs'

test('audits both home pages and every trust page in both locales', () => {
  assert.deepEqual(staticAuditPaths(), [
    '/', '/es/',
    '/metodoloxia/', '/es/metodologia/',
    '/fontes-e-licenzas/', '/es/fuentes-y-licencias/',
    '/privacidade-e-condicions/', '/es/privacidad-y-condiciones/',
    '/estado-do-servizo/', '/es/estado-del-servicio/',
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
