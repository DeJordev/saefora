/**
 * Recognition of the condition evidence a location candidate presents. The
 * shared hiking recognition owns the contract's shape; a location adds only
 * that it has one evaluation point, so every supplied point-bearing field —
 * worst observations, absences, the principal limit and the snow block —
 * must belong to point 1. Nothing is recomputed, ranked or filled in.
 */
import { isPresentedEvidence } from '../hikingevaluation/candidate-evidence'

type Fields = Record<string, unknown>

const LOCATION_POINT_ORDER = 1

const isAtLocationPoint = (value: unknown) => (value as Fields).pointOrder === LOCATION_POINT_ORDER

/** Every point-bearing item the candidate supplies; shapes were already recognized. */
function suppliedPointItems(candidate: Fields): unknown[] {
  const indicators = candidate.indicators as Fields[]
  return [
    ...indicators.flatMap((indicator) => [...(indicator.absences as unknown[]), indicator.worstObservation]),
    candidate.limitingCondition,
    ...(candidate.snowAbsences as unknown[]),
    ...(candidate.snowReadings as unknown[]),
    ...(candidate.warnings as unknown[]),
  ].filter((item) => item !== undefined)
}

/**
 * Reports whether a location candidate's evidence has the shared contract's
 * shape with every supplied point at the location's only evaluation point.
 */
export function isPresentedLocationEvidence(candidate: Fields): boolean {
  return isPresentedEvidence(candidate) && suppliedPointItems(candidate).every(isAtLocationPoint)
}
