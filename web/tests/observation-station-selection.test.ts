import { describe, expect, it } from 'vitest'

import type { ObservationStationInventoryItem } from '../generated'
import { archivedDateFor, defaultArchivedStation, nearestArchivedStation } from '../app/observationhistory/station-selection'

const santiago: ObservationStationInventoryItem = {
  id: 10124, name: 'Santiago-EOAS', latitude: 42.8757, longitude: -8.5594, firstDate: '2008-01-01', lastDate: '2026-12-08',
}
const coruna: ObservationStationInventoryItem = {
  id: 10045, name: 'A Coruña', latitude: 43.367, longitude: -8.4214, firstDate: '2010-05-01', lastDate: '2026-12-09',
}
const empty: ObservationStationInventoryItem = { id: 1, name: 'Sen arquivo', latitude: 43.36, longitude: -8.42 }

describe('defaultArchivedStation', () => {
  it('prefers Santiago-EOAS when it has an archive', () => {
    expect(defaultArchivedStation([empty, coruna, santiago])).toBe(santiago)
  })

  it('falls back to the first station with an archive', () => {
    expect(defaultArchivedStation([empty, { ...santiago, firstDate: undefined, lastDate: undefined }, coruna])).toBe(coruna)
  })

  it('returns nothing when no station has an archive', () => {
    expect(defaultArchivedStation([empty])).toBeUndefined()
  })
})

describe('nearestArchivedStation', () => {
  it('ignores closer stations without an archive', () => {
    expect(nearestArchivedStation({ latitude: 43.36, longitude: -8.42 }, [empty, santiago, coruna])).toBe(coruna)
  })

  it('returns nothing when no station has an archive', () => {
    expect(nearestArchivedStation({ latitude: 43.36, longitude: -8.42 }, [empty])).toBeUndefined()
  })
})

describe('archivedDateFor', () => {
  it.each([
    ['2020-06-01', '2020-06-01'],
    ['2008-01-01', '2008-01-01'],
    ['2026-12-08', '2026-12-08'],
    ['2007-12-31', '2008-01-01'],
    ['2027-01-01', '2026-12-08'],
    ['', '2026-12-08'],
    ['not-a-date', '2026-12-08'],
  ])('keeps %s inside the archived range as %s', (date, expected) => {
    expect(archivedDateFor(santiago, date)).toBe(expected)
  })

  it('keeps the date when the station has no archive', () => {
    expect(archivedDateFor(empty, '2020-06-01')).toBe('2020-06-01')
  })
})
