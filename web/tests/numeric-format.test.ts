import { afterEach, describe, expect, it, vi } from 'vitest'

import { formatCalendarDay, numberLocales } from '../app/i18n/numeric-format'

const HOST_TIME_ZONE = process.env.TZ
const RealDateTimeFormat = Intl.DateTimeFormat
const RealNumberFormat = Intl.NumberFormat

afterEach(() => {
  process.env.TZ = HOST_TIME_ZONE
  vi.restoreAllMocks()
})

function withoutGalician(locales?: string | string[]): string[] {
  return [locales ?? []].flat().filter((locale) => locale !== 'gl')
}

// Simulates a browser without Galician ICU data: Intl only sees the remaining
// requested locales, as it would after its own negotiation drops Galician.
function withoutGalicianIcu() {
  vi.spyOn(Intl, 'DateTimeFormat').mockImplementation(function (locales, options) {
    return new RealDateTimeFormat(withoutGalician(locales), options)
  })
  vi.spyOn(Intl, 'NumberFormat').mockImplementation(function (locales, options) {
    return new RealNumberFormat(withoutGalician(locales), options)
  })
}

describe('numberLocales', () => {
  it('falls back from Galician to Spanish and gives every other locale its own', () => {
    expect(numberLocales).toEqual({ gl: ['gl', 'es'], es: ['es'], en: ['en-GB'], fr: ['fr'], de: ['de'] })
  })

  it('keeps Spanish separators when Galician ICU data is unavailable', () => {
    withoutGalicianIcu()

    expect(new Intl.NumberFormat(numberLocales.gl, { maximumFractionDigits: 1 }).format(12.5)).toBe('12,5')
  })
})

describe('formatCalendarDay', () => {
  it.each([
    ['gl', '2/1/2026'],
    ['es', '2/1/2026'],
  ] as const)('writes the day before the month in %s', (locale, expected) => {
    expect(formatCalendarDay('2026-01-02', locale)).toBe(expected)
  })

  it('keeps the numeric Spanish order when Galician ICU data is unavailable', () => {
    withoutGalicianIcu()

    expect(formatCalendarDay('2026-01-02', 'gl')).toBe('2/1/2026')
  })

  // A host west of UTC would read UTC midnight as the previous day.
  it('keeps the source calendar day on a host west of UTC', () => {
    process.env.TZ = 'America/New_York'

    expect([formatCalendarDay('2026-03-29', 'gl'), formatCalendarDay('2026-12-31', 'es')])
      .toEqual(['29/3/2026', '31/12/2026'])
  })
})
