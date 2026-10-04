/**
 * Version-bound presentation data for explaining the hiking evaluation policy
 * on route detail. It describes the provider's criteria; it never evaluates a
 * window. The definition between the markers must stay valid JSON:
 * internal/hiking/windows/methodology_contract_test.go parses it and fails
 * when the provider's version or limits diverge from it.
 */

/** Numeric hiking-v1 limits; every lower bound is inclusive. */
export type HikingCriteria = {
  policyVersion: string
  precipitationMillimetres: { mixedFrom: number, unfavorableFrom: number }
  windKilometresPerHour: {
    mixedFrom: number
    unfavorableFrom: number
    /** Factor converting the supplied m/s into km/h before rounding. */
    metresPerSecondFactor: number
    /** Converted wind is rounded to this step before classification. */
    roundingStep: number
  }
  temperatureCelsius: { unfavorableBelow: number, favorableFrom: number, mixedFrom: number, unfavorableFrom: number }
  /** Margin before sunrise and after sunset that still makes daylight mixed. */
  daylightMarginMinutes: number
}

// methodology-policy:begin
const HIKING_V1: HikingCriteria = {
  "policyVersion": "hiking-v1",
  "precipitationMillimetres": { "mixedFrom": 0.2, "unfavorableFrom": 2 },
  "windKilometresPerHour": { "mixedFrom": 20, "unfavorableFrom": 35, "metresPerSecondFactor": 3.6, "roundingStep": 0.1 },
  "temperatureCelsius": { "unfavorableBelow": 0, "favorableFrom": 5, "mixedFrom": 25, "unfavorableFrom": 30 },
  "daylightMarginMinutes": 30
}
// methodology-policy:end

/** The policy explained when a consultation has no applied policy to show. */
export const DOCUMENTED_POLICY_VERSION = HIKING_V1.policyVersion

/**
 * The policy a methodology explanation may describe:
 * - applied: the evaluation used a version whose criteria are known here;
 * - unknown: the evaluation used another version, whose criteria are withheld;
 * - documented: no applied policy is available, so the documented one is
 *   described without claiming it evaluated this consultation.
 */
export type MethodologyPolicy =
  | { kind: 'applied', version: string, criteria: HikingCriteria }
  | { kind: 'unknown', version: string }
  | { kind: 'documented', version: string, criteria: HikingCriteria }

/**
 * Resolves the policy to explain for a recognized applied version, or for
 * none. An empty version is not a recognized one and is rejected rather than
 * silently explained as the documented policy.
 */
export function methodologyPolicy(appliedVersion: string | undefined): MethodologyPolicy {
  if (appliedVersion === undefined) {
    return { kind: 'documented', version: HIKING_V1.policyVersion, criteria: HIKING_V1 }
  }
  if (appliedVersion === '') {
    throw new Error('methodologyPolicy requires a nonempty applied policy version')
  }
  if (appliedVersion === HIKING_V1.policyVersion) {
    return { kind: 'applied', version: appliedVersion, criteria: HIKING_V1 }
  }
  return { kind: 'unknown', version: appliedVersion }
}
