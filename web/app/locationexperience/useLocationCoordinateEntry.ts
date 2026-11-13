/**
 * Owns the coordinate form: its decimal drafts, per-field errors, the
 * invalid-submit status and the focus an invalid submission moves.
 *
 * Submission parses both drafts and either returns the coordinate for the
 * caller to confirm or reports every invalid field and focuses the first one;
 * that is the only focus change. Restoring writes a coordinate as plain
 * decimals, or empties both drafts, and clears every error without focusing.
 * The draft coordinate is a side-effect-free projection of the drafts: it is
 * the parsed coordinate while both are syntactically valid WGS 84 decimals,
 * otherwise undefined, and reading it never reports errors or moves focus.
 * Geographic eligibility is not judged here. Nothing here requests, writes
 * the address or reads browser globals.
 */
import { computed, readonly, ref } from 'vue'

import type { Coordinate } from '../../generated/types.gen'
import { parseCoordinate, type CoordinateAxis, type CoordinateFieldError } from './coordinate-input'
import { plainDecimal } from './navigation-query'

/** The form's axes in reading and focus order. */
export const COORDINATE_AXES: readonly CoordinateAxis[] = ['latitude', 'longitude']

/** Creates the state of one coordinate form. */
export function useLocationCoordinateEntry() {
  const drafts = ref<Record<CoordinateAxis, string>>({ latitude: '', longitude: '' })
  const fieldErrors = ref<Partial<Record<CoordinateAxis, CoordinateFieldError>>>({})
  const invalidSubmit = ref(false)
  const draftCoordinate = computed<Coordinate | undefined>(() => {
    const parsed = parseCoordinate(drafts.value.latitude, drafts.value.longitude)
    return parsed.ok ? parsed.coordinate : undefined
  })
  const inputs: Partial<Record<CoordinateAxis, HTMLInputElement | null>> = {}

  /** Returns a template ref callback registering the input of `axis`. */
  function bindInput(axis: CoordinateAxis) {
    return (element: unknown) => {
      inputs[axis] = element as HTMLInputElement | null
    }
  }

  function describedBy(axis: CoordinateAxis): string {
    const hint = `location-${axis}-hint`
    return fieldErrors.value[axis] === undefined ? hint : `${hint} location-${axis}-error`
  }

  /** Parses the drafts, returning the coordinate or undefined after reporting errors. */
  function submit(): Coordinate | undefined {
    const parsed = parseCoordinate(drafts.value.latitude, drafts.value.longitude)
    if (!parsed.ok) {
      fieldErrors.value = parsed.errors
      invalidSubmit.value = true
      inputs[COORDINATE_AXES.find((axis) => parsed.errors[axis] !== undefined)!]?.focus()
      return undefined
    }
    clearErrors()
    return parsed.coordinate
  }

  /** Replaces the drafts with `coordinate`, or empties them, and clears every error. */
  function restore(coordinate: Coordinate | undefined): void {
    drafts.value = coordinate === undefined
      ? { latitude: '', longitude: '' }
      : { latitude: plainDecimal(coordinate.latitude), longitude: plainDecimal(coordinate.longitude) }
    clearErrors()
  }

  /** Withdraws the invalid-submit status once another action replaces it; field errors stay. */
  function dismissInvalidSubmit(): void {
    invalidSubmit.value = false
  }

  function clearErrors(): void {
    fieldErrors.value = {}
    invalidSubmit.value = false
  }

  return {
    drafts,
    draftCoordinate,
    fieldErrors: readonly(fieldErrors),
    invalidSubmit: readonly(invalidSubmit),
    bindInput,
    describedBy,
    submit,
    restore,
    dismissInvalidSubmit,
  }
}
