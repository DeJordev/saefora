import { describe, expect, it } from 'vitest'

import {
  DOCUMENTED_POLICY_VERSION,
  methodologyPolicy,
  type HikingCriteria,
} from '../app/routeexperience/methodology-policy'

const HIKING_V1: HikingCriteria = {
  policyVersion: 'hiking-v1',
  precipitationMillimetres: { mixedFrom: 0.2, unfavorableFrom: 2 },
  windKilometresPerHour: { mixedFrom: 20, unfavorableFrom: 35, metresPerSecondFactor: 3.6, roundingStep: 0.1 },
  temperatureCelsius: { unfavorableBelow: 0, favorableFrom: 5, mixedFrom: 25, unfavorableFrom: 30 },
  daylightMarginMinutes: 30,
}

describe('methodologyPolicy', () => {
  it('documents hiking-v1 when no policy was applied to the consultation', () => {
    expect(DOCUMENTED_POLICY_VERSION).toBe('hiking-v1')
    expect(methodologyPolicy(undefined)).toEqual({ kind: 'documented', version: 'hiking-v1', criteria: HIKING_V1 })
  })

  it('explains the exact hiking-v1 limits when the evaluation applied it', () => {
    expect(methodologyPolicy('hiking-v1')).toEqual({ kind: 'applied', version: 'hiking-v1', criteria: HIKING_V1 })
  })

  it.each(['hiking-v2', 'HIKING-V1', ' hiking-v1', '<b>hiking</b>'])(
    'keeps the identity of an unknown applied version %j without attributing hiking-v1 criteria',
    (version) => {
      const policy = methodologyPolicy(version)
      expect(policy).toEqual({ kind: 'unknown', version })
      expect(policy).not.toHaveProperty('criteria')
    },
  )

  it('never presents an empty applied version as the documented policy', () => {
    expect(() => methodologyPolicy('')).toThrow(/nonempty/)
  })
})
