/**
 * Pure presentation formatters for `CandidateConditions.vue`. Keeps local
 * Europe/Madrid wall times concise on normal days while retaining UTC offsets
 * whenever a candidate spans more than one offset (autumn clock change) and
 * preserving full double precision on supplied measurements.
 */
import type {
  AbsenceCause,
  CandidateWindow,
  ConditionAbsence,
  ConditionObservation,
  PointOrder,
} from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { formatCalendarDay, numberLocales } from '../i18n/numeric-format'
import { localDateLabel, localInstant } from './candidate-time'

/** Machine-readable date or instant rendered as a time element. */
export type TimeSegment = { datetime: string, label: string }

/** Inline text, or a date or instant rendered as a machine-readable time element. */
export type EvidenceSegment = { text: string } | TimeSegment

/** Separate sunrise and sunset time segments for the daylight indicator card. */
export type DaylightPair = { sunrise: TimeSegment, sunset: TimeSegment }

/** Formats a supplied number without truncating small doubles. */
export function createEvidenceNumberFormatter(locale: Locale): Intl.NumberFormat {
  return new Intl.NumberFormat(numberLocales[locale], {
    maximumSignificantDigits: 17,
    useGrouping: 'min2',
  })
}

function collectInstants(candidate: CandidateWindow): string[] {
  const instants = [candidate.start, candidate.end]
  if (candidate.limitingCondition !== undefined) {
    instants.push(candidate.limitingCondition.instant)
    if (candidate.limitingCondition.indicator === 'daylight') {
      if (candidate.limitingCondition.sunrise !== undefined) instants.push(candidate.limitingCondition.sunrise)
      if (candidate.limitingCondition.sunset !== undefined) instants.push(candidate.limitingCondition.sunset)
    }
  }
  for (const item of candidate.indicators) {
    if (item.worstObservation !== undefined) {
      instants.push(item.worstObservation.instant)
      if (item.worstObservation.indicator === 'daylight') {
        if (item.worstObservation.sunrise !== undefined) instants.push(item.worstObservation.sunrise)
        if (item.worstObservation.sunset !== undefined) instants.push(item.worstObservation.sunset)
      }
    }
    for (const absence of item.absences) {
      if (absence.indicator !== 'daylight') instants.push(absence.instant)
    }
  }
  for (const reading of candidate.snowReadings) instants.push(reading.instant)
  for (const absence of candidate.snowAbsences) instants.push(absence.instant)
  for (const warning of candidate.warnings) instants.push(warning.instant)
  return instants
}

/** Reports whether the candidate contains instants with more than one Europe/Madrid UTC offset. */
export function hasMultipleOffsets(candidate: CandidateWindow): boolean {
  const offsets = new Set(collectInstants(candidate).map((value) => localInstant(value).utcOffset))
  return offsets.size > 1
}

function clock(value: string, includeOffset: boolean): string {
  const local = localInstant(value)
  return includeOffset ? `${local.time} (UTC${local.utcOffset})` : local.time
}

function shortLocalDate(value: string): string {
  const [, month, day] = localInstant(value).date.split('-')
  return `${day}/${month}`
}

/** Concise local range for the detail panel header, keeping offsets on clock-change days. */
export function compactWindowRange(candidate: CandidateWindow, locale: Locale, includeOffset: boolean): string {
  const start = localInstant(candidate.start)
  const end = localInstant(candidate.end)
  const range = `${clock(candidate.start, includeOffset)}–${clock(candidate.end, includeOffset)}`
  return end.date !== start.date ? `${range} ${messages[locale].evaluation.nextDay}` : range
}

/** Brief local instant segment omitting repeated date/offset on ordinary same-day instants. */
export function briefInstant(
  value: string,
  windowStartDate: string,
  includeOffset: boolean,
  locale: Locale,
): EvidenceSegment {
  const local = localInstant(value)
  const time = includeOffset ? `${local.time} (UTC${local.utcOffset})` : local.time
  const label = local.date !== windowStartDate ? `${localDateLabel(value, locale)}, ${time}` : time
  return { datetime: value, label }
}

function fillValue(template: string, formatter: Intl.NumberFormat, value: number): string {
  return template.replace('{value}', formatter.format(value))
}

function fillTokens(template: string, values: Record<string, string>): string {
  return template.replace(/\{(\w+)\}/g, (placeholder, name: string) => values[name] ?? placeholder)
}

function formatWind(
  value: number,
  directionDegrees: number | undefined,
  locale: Locale,
  formatter: Intl.NumberFormat,
): { value: string, detail?: string } {
  const evidence = messages[locale].evaluation.evidence
  const speed = fillValue(evidence.wind, formatter, value)
  if (directionDegrees === undefined) {
    return { value: speed }
  }
  return { value: speed, detail: fillValue(evidence.windDirection, formatter, directionDegrees) }
}

/** Headline measurement and optional secondary detail (such as wind direction) for an indicator card. */
export function indicatorHeadline(
  observation: ConditionObservation,
  locale: Locale,
  formatter: Intl.NumberFormat,
  windowStartDate: string,
  includeOffset: boolean,
): { primary: EvidenceSegment[], secondary?: string, daylight?: DaylightPair, timeSegments: EvidenceSegment[] } {
  const evidence = messages[locale].evaluation.evidence
  const pointText = evidence.pointShort.replace('{order}', String(observation.pointOrder))
  const evalSeg = briefInstant(observation.instant, windowStartDate, includeOffset, locale)
  const sameDay = localInstant(observation.instant).date === windowStartDate
  if (observation.indicator === 'daylight') {
    if (observation.sunrise === undefined || observation.sunset === undefined) {
      const evaluatedLabel = sameDay ? evidence.evaluatedInstant : evidence.evaluatedOn
      const timeSegments: EvidenceSegment[] = [
        { text: `${evaluatedLabel} ` },
        evalSeg,
        { text: ` · ${pointText}` },
      ]
      return { primary: [{ text: evidence.nextUtcDateWithoutSolar }], timeSegments }
    }
    const evalClock = clock(observation.instant, includeOffset)
    const solarDiffers = localInstant(observation.sunrise).date !== windowStartDate
    const evalLabel = sameDay ? evalClock : `${evalClock} (${shortLocalDate(observation.instant)})`
    const extraDate = sameDay && solarDiffers ? ` (${shortLocalDate(observation.sunrise)})` : ''
    const timeSegments: EvidenceSegment[] = [
      { text: `${evidence.evaluatedInstant} ` },
      { datetime: observation.instant, label: evalLabel },
      { text: `${extraDate} · ${pointText}` },
    ]
    return {
      primary: [],
      daylight: {
        sunrise: { datetime: observation.sunrise, label: clock(observation.sunrise, includeOffset) },
        sunset: { datetime: observation.sunset, label: clock(observation.sunset, includeOffset) },
      },
      timeSegments,
    }
  }
  const timePrefix = sameDay ? evidence.atTime.split('{time}')[0]! : ''
  const timeSegments: EvidenceSegment[] = timePrefix
    ? [{ text: timePrefix }, evalSeg, { text: ` · ${pointText}` }]
    : [evalSeg, { text: ` · ${pointText}` }]
  if (observation.indicator === 'precipitation') {
    return { primary: [{ text: fillValue(evidence.precipitation, formatter, observation.value) }], timeSegments }
  }
  if (observation.indicator === 'temperature') {
    return { primary: [{ text: fillValue(evidence.temperature, formatter, observation.value) }], timeSegments }
  }
  const wind = formatWind(observation.value, observation.windDirectionDegrees, locale, formatter)
  return { primary: [{ text: wind.value }], secondary: wind.detail, timeSegments }
}

/** Plain-language summary segments for the limiting-condition callout. */
export function principalSegments(
  observation: ConditionObservation,
  locale: Locale,
  formatter: Intl.NumberFormat,
  windowStartDate: string,
  includeOffset: boolean,
): EvidenceSegment[] {
  const evidence = messages[locale].evaluation.evidence
  const pointText = evidence.pointShort.replace('{order}', String(observation.pointOrder))
  const timeSeg = briefInstant(observation.instant, windowStartDate, includeOffset, locale)
  const sameDay = localInstant(observation.instant).date === windowStartDate
  const [beforeTime = '', afterTime = ''] = (sameDay ? evidence.atTime : evidence.onDate).split('{time}')
  const timeGroup: EvidenceSegment[] = [{ text: beforeTime }, timeSeg, { text: afterTime }]
  if (observation.indicator === 'daylight') {
    if (observation.sunrise === undefined || observation.sunset === undefined) {
      return splitWithTime(
        fillTokens(evidence.principal.daylightNextDay, {
          when: '{TIME}',
          point: pointText,
          reason: evidence.nextUtcDateWithoutSolar,
        }),
        timeGroup,
      )
    }
    const template = observation.category === 'mixed'
      ? evidence.principal.daylightMixed
      : evidence.principal.daylightDark
    return splitWithTime(fillTokens(template, { when: '{TIME}', point: pointText }), timeGroup)
  }
  let valueText: string
  if (observation.indicator === 'precipitation') {
    valueText = fillValue(evidence.precipitation, formatter, observation.value)
  }
  else if (observation.indicator === 'temperature') {
    valueText = fillValue(evidence.temperature, formatter, observation.value)
  }
  else {
    const wind = formatWind(observation.value, observation.windDirectionDegrees, locale, formatter)
    valueText = wind.detail ? `${wind.value}, ${wind.detail}` : wind.value
  }
  return splitWithTime(
    fillTokens(evidence.principal[observation.indicator], { value: valueText, when: '{TIME}', point: pointText }),
    timeGroup,
  )
}

function splitWithTime(rendered: string, timeGroup: EvidenceSegment[]): EvidenceSegment[] {
  const [before = '', after = ''] = rendered.split('{TIME}')
  const segments: EvidenceSegment[] = []
  if (before) segments.push({ text: before })
  segments.push(...timeGroup)
  if (after) segments.push({ text: after })
  return segments
}

/** Formats a point, local instant and description for snow readings, warnings and non-daylight absences. */
export function findingSegments(
  finding: { pointOrder: PointOrder, instant: string },
  description: string,
  locale: Locale,
  windowStartDate: string,
  includeOffset: boolean,
): EvidenceSegment[] {
  const pointText = messages[locale].evaluation.evidence.point.replace('{order}', String(finding.pointOrder))
  return [
    { text: `${pointText}, ` },
    briefInstant(finding.instant, windowStartDate, includeOffset, locale),
    { text: `: ${description}` },
  ]
}

/** Formats an absence; daylight absences name their UTC solar date without inventing an instant. */
export function absenceSegments(
  absence: ConditionAbsence,
  locale: Locale,
  windowStartDate: string,
  includeOffset: boolean,
): EvidenceSegment[] {
  const evidence = messages[locale].evaluation.evidence
  const causeText = (cause: AbsenceCause) => evidence.causes[cause]
  if (absence.indicator !== 'daylight') {
    return findingSegments(absence, causeText(absence.cause), locale, windowStartDate, includeOffset)
  }
  const date: EvidenceSegment = { datetime: absence.solarDate, label: formatCalendarDay(absence.solarDate, locale) }
  const pointText = evidence.point.replace('{order}', String(absence.pointOrder))
  return [{ text: `${pointText}, ${evidence.solarDate} ` }, date, { text: `: ${causeText(absence.cause)}` }]
}
