import { describe, expect, it } from 'vitest'

import { resolveScenario, scenarioGrep, scenarioNames, scenarioTag } from './scenario'

describe('resolveScenario', () => {
  it('accepts every scenario the E2E runner manages', () => {
    for (const name of scenarioNames) {
      expect(resolveScenario(name)).toBe(name)
    }
  })

  it('rejects an absent scenario instead of letting the suite assert nothing', () => {
    expect(() => resolveScenario(undefined)).toThrow(/E2E_SCENARIO/)
  })

  it('rejects an unknown scenario instead of skipping every browser assertion', () => {
    expect(() => resolveScenario('redy')).toThrow(/ready, unavailable/)
  })

  it('rejects an inherited object property that is not a scenario', () => {
    expect(() => resolveScenario('toString')).toThrow(/E2E_SCENARIO/)
  })
})

describe('scenarioGrep', () => {
  // Playwright matches project grep against the title followed by its tags.
  const grepTitle = (title: string, tags: string[]) => [title, ...tags].join(' ')

  it('selects only tests tagged with the running scenario', () => {
    const ready = scenarioGrep('ready')
    expect(ready.test(grepTitle('ready: / opens the catalogue', [scenarioTag('ready')]))).toBe(true)
    expect(ready.test(grepTitle('unavailable: / shows feedback', [scenarioTag('unavailable')]))).toBe(false)
  })

  it('ignores a scenario name that only appears in the title', () => {
    expect(scenarioGrep('unavailable').test(grepTitle('unavailable: / shows feedback', []))).toBe(false)
  })

  it('does not select a tag that merely starts with the scenario name', () => {
    expect(scenarioGrep('ready').test(grepTitle('a test', ['@ready-later']))).toBe(false)
  })
})
