/**
 * The consultation and forecast run behind one recognized evaluation, as the
 * server supplied them. Instants are shown in Europe/Madrid like candidate
 * windows; ages are the server's values at consultation and never depend on
 * the wall clock, so a shown age does not grow while the page stays open.
 * Stale status is whatever the server warned: no threshold is applied here.
 */
import type { Locale } from '../i18n/messages'
import { localDateLabel, localInstant } from './candidate-time'
import type { RouteEvaluation } from './route-evaluation'

/** The promoted run that a run-bearing outcome evaluated. */
export type RunContext = {
  model: string
  grid: string
  /** UTC reference time of the model run. */
  referenceTime: string
  /** Run age at consultation, in seconds. */
  ageSeconds: number
  /** Ages, in seconds, of each stale_run warning the server supplied. */
  staleAges: number[]
}

/**
 * When the forecast was consulted and, only for ready, no_horizon and
 * insufficient_horizon outcomes, which run was evaluated. Other outcomes have
 * no run, and none is ever borrowed from another evaluation.
 */
export type ForecastContext = {
  consultedAt: string
  run: RunContext | undefined
}

/** A UTC instant with its Europe/Madrid label for a time element. */
export type ContextInstant = { datetime: string, label: string }

/** Whole hours and minutes of an age, and the remaining (possibly fractional) seconds. */
export type RunAge = { hours: number, minutes: number, seconds: number }

/** Reads the consultation and run of a recognized evaluation. */
export function forecastContext(evaluation: RouteEvaluation): ForecastContext {
  const { outcome } = evaluation
  const forecast = outcome.status === 'ready' || outcome.status === 'insufficient_horizon'
    || (outcome.status === 'no_forecast' && outcome.reason === 'no_horizon')
    ? outcome.forecast : undefined
  return {
    consultedAt: evaluation.consultedAt,
    run: forecast && {
      model: forecast.model,
      grid: forecast.grid,
      referenceTime: forecast.referenceTime,
      ageSeconds: forecast.runAgeSeconds,
      staleAges: forecast.warnings.map((warning) => warning.ageSeconds),
    },
  }
}

/** Labels an instant with its local date, 24-hour time and UTC offset. */
export function contextInstant(instant: string, locale: Locale): ContextInstant {
  const local = localInstant(instant)
  return { datetime: instant, label: `${localDateLabel(instant, locale)}, ${local.time} (UTC${local.utcOffset})` }
}

/** Splits an age without rounding any part upwards. */
export function runAge(ageSeconds: number): RunAge {
  const hours = Math.floor(ageSeconds / 3600)
  const minutes = Math.floor((ageSeconds - hours * 3600) / 60)
  return { hours, minutes, seconds: ageSeconds - hours * 3600 - minutes * 60 }
}
