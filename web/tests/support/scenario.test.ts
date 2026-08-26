import { describe, expect, it } from 'vitest'

import { resolveScenario, scenarioNames } from './scenario'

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
