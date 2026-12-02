/**
 * The polite status sentence of a location consultation and the template
 * filling its texts share. It states only what the consultation view and the
 * server's outcome already say: it evaluates, counts or classifies nothing
 * beyond the supplied candidates.
 */
import type { LocationDurationHours, LocationEvaluationOutcome } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import type { locationMessages } from './messages'
import type { ConsultationView, SettledOutcome } from './useLocationConsultation'

type StatusText = (typeof locationMessages)[Locale]['consultation']['status']

/** The consultation facts the status sentence depends on. */
export type ConsultationStatusInput = {
  view: ConsultationView
  /** Whether a previous result is accepted, so loading reads as an update. */
  hasAccepted: boolean
  /** Whether the last submission was refused for invalid fields; it takes precedence. */
  invalidSubmit: boolean
  durationHours: LocationDurationHours
}

/**
 * Replaces `{key}` placeholders. A function replacement keeps response text
 * literal, whatever `$` patterns it holds; unknown keys stay as written.
 */
export function fill(template: string, values: Record<string, string>): string {
  return template.replace(/\{(\w+)\}/g, (placeholder, key: string) => values[key] ?? placeholder)
}

/** The status sentence for the consultation's current state; empty while idle. */
export function consultationStatus(text: StatusText, { view, hasAccepted, invalidSubmit, durationHours }: ConsultationStatusInput): string {
  if (invalidSubmit) {
    return text.invalidFields
  }
  switch (view.kind) {
    case 'idle':
      return ''
    case 'loading':
      return hasAccepted ? text.updating : text.loading
    default:
      return outcomeStatus(text, view.outcome, durationHours)
  }
}

function outcomeStatus(text: StatusText, outcome: SettledOutcome, durationHours: LocationDurationHours): string {
  switch (outcome.kind) {
    case 'evaluated':
      return evaluationStatus(text, outcome.response.evaluation, durationHours)
    case 'refused':
      return text[outcome.code]
    default:
      return text[outcome.cause]
  }
}

function evaluationStatus(text: StatusText, outcome: LocationEvaluationOutcome, durationHours: LocationDurationHours): string {
  switch (outcome.status) {
    case 'ready': {
      const count = outcome.candidates.length
      if (!outcome.candidates.some((window) => window.category === 'favorable')) {
        return text.noFavorable
      }
      return count === 1 ? text.loadedOne : fill(text.loaded, { count: String(count) })
    }
    case 'no_forecast':
      return outcome.reason === 'no_usable_run' ? text.noUsableRun : text.noHorizon
    case 'insufficient_horizon':
      return fill(text.insufficientHorizon, { hours: String(durationHours) })
    case 'temporary_failure':
      return text.temporaryFailure
    default:
      return outcome satisfies never
  }
}
