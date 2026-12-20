import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import LocationCandidateDays from '../app/locationexperience/LocationCandidateDays.vue'

const A = { latitude: 42.8806, longitude: -8.5457 }
const B = { latitude: 43.3623, longitude: -8.4115 }

type Fields = Record<string, unknown>

function window(start: string, category = 'favorable'): Fields {
  const end = new Date(Date.parse(start) + 2 * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => ({ indicator, category, absences: [] }))
  return { start, end, category, indicators, snowAbsences: [], snowReadings: [], warnings: [] }
}

// Europe/Madrid start days: the 21st, the 22nd and, for the fallback, only the 23rd.
const TWO_DAYS = [window('2026-10-21T10:00:00Z'), window('2026-10-22T08:00:00Z', 'mixed')]
const LATER_DAY = [window('2026-10-23T09:00:00Z')]

let fetchSpy: ReturnType<typeof vi.fn>
let wrapper: VueWrapper | undefined

beforeEach(() => {
  fetchSpy = vi.fn()
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.unstubAllGlobals()
})

function mountDays(props: Fields): VueWrapper {
  wrapper = mount(LocationCandidateDays, {
    props: { locale: 'gl', point: A, candidates: [], durationHours: 2, ...props },
    attachTo: document.body,
  })
  return wrapper
}

const dayReports = (view: VueWrapper) => view.emitted('day')?.map(([report]) => report) ?? []
const lastDayReport = (view: VueWrapper) => dayReports(view).at(-1)
const linkedOutcomes = (view: VueWrapper) => view.emitted('linked')?.map(([resolution]) => resolution) ?? []
const shownDay = (view: VueWrapper) => view.find('#location-day button[aria-pressed="true"]').element?.getAttribute('data-day-date')
const dayStatus = (view: VueWrapper) => view.get('[data-day-status]').text()

async function chooseDay(view: VueWrapper, date: string) {
  await view.get(`#location-day button[data-day-date="${date}"]`).trigger('click')
  await flushPromises()
}

describe('Location candidate days without a linked day', () => {
  it('reports the first day of an accepted evaluation as a reconciliation', () => {
    const view = mountDays({ candidates: TWO_DAYS })

    expect(shownDay(view)).toBe('2026-10-21')
    expect(lastDayReport(view)).toEqual({ cause: 'reconciliation', date: '2026-10-21' })
    expect(linkedOutcomes(view)).toEqual([])
  })

  it('reports a user choice apart from a reconciliation', async () => {
    const view = mountDays({ candidates: TWO_DAYS })

    await chooseDay(view, '2026-10-22')

    expect(lastDayReport(view)).toEqual({ cause: 'choice', date: '2026-10-22' })
    expect(dayStatus(view)).toBe('xoves, 22/10/2026: 1 tramo. Ningunha xanela deste día ten unha valoración favorable.')
  })

  it('reports no displayed day while no evaluation is accepted, without exposing the remembered day', async () => {
    const view = mountDays({ candidates: TWO_DAYS })
    await chooseDay(view, '2026-10-22')

    await view.setProps({ candidates: [] })

    expect(lastDayReport(view)).toEqual({ cause: 'unresolved' })
    expect(view.find('#location-day').exists()).toBe(false)

    await view.setProps({ candidates: TWO_DAYS })

    expect(shownDay(view)).toBe('2026-10-22')
    expect(lastDayReport(view)).toEqual({ cause: 'reconciliation', date: '2026-10-22' })
  })

  it('reports an accepted evaluation without candidates as a reconciliation with no day', async () => {
    const view = mountDays({ candidates: TWO_DAYS })

    await view.setProps({ candidates: [], availability: 'accepted' })

    expect(lastDayReport(view)).toEqual({ cause: 'reconciliation', date: undefined })
  })

  it('keeps the current fallback explanation when a remembered day disappears', async () => {
    const view = mountDays({ candidates: TWO_DAYS })
    await chooseDay(view, '2026-10-22')

    await view.setProps({ candidates: LATER_DAY })

    expect(shownDay(view)).toBe('2026-10-23')
    expect(dayStatus(view)).toBe('O día seleccionado antes xa non ten tramos dispoñibles. venres, 23/10/2026: 1 tramo.')
    expect(lastDayReport(view)).toEqual({ cause: 'reconciliation', date: '2026-10-23' })
  })
})

describe('Location candidate days with a linked day', () => {
  it('leaves a linked day pending while no evaluation is accepted, even without candidates', () => {
    const view = mountDays({ linkedDate: '2026-10-22' })

    expect(linkedOutcomes(view)).toEqual([])
    expect(lastDayReport(view)).toEqual({ cause: 'unresolved' })
  })

  it('shows an available linked day once the accepted evaluation has it', async () => {
    const view = mountDays({ linkedDate: '2026-10-22' })

    await view.setProps({ candidates: TWO_DAYS, availability: 'accepted' })
    await view.setProps({ linkedDate: undefined })

    expect(shownDay(view)).toBe('2026-10-22')
    expect(linkedOutcomes(view)).toEqual([{ date: '2026-10-22', outcome: 'shown' }])
    expect(dayReports(view)).toEqual([
      { cause: 'unresolved' },
      { cause: 'reconciliation', date: '2026-10-22' },
    ])
    expect(dayStatus(view)).toBe('')
  })

  it('applies a linked day supplied with the first accepted evaluation', () => {
    const view = mountDays({ linkedDate: '2026-10-22', candidates: TWO_DAYS, availability: 'accepted' })

    expect(shownDay(view)).toBe('2026-10-22')
    expect(linkedOutcomes(view)).toEqual([{ date: '2026-10-22', outcome: 'shown' }])
  })

  it('falls back to the first day when the accepted evaluation lacks the linked day', async () => {
    const view = mountDays({ linkedDate: '2026-10-22' })

    await view.setProps({ candidates: LATER_DAY, availability: 'accepted' })

    expect(shownDay(view)).toBe('2026-10-23')
    expect(linkedOutcomes(view)).toEqual([{ date: '2026-10-22', outcome: 'unavailable' }])
    expect(lastDayReport(view)).toEqual({ cause: 'reconciliation', date: '2026-10-23' })
  })

  it('reports an accepted evaluation without candidates as making the linked day unavailable', async () => {
    const view = mountDays({ linkedDate: '2026-10-22' })

    await view.setProps({ availability: 'accepted' })

    expect(linkedOutcomes(view)).toEqual([{ date: '2026-10-22', outcome: 'unavailable' }])
    expect(lastDayReport(view)).toEqual({ cause: 'reconciliation', date: undefined })
    expect(view.find('#location-day').exists()).toBe(false)
  })

  it('keeps a linked day through a failure until a later accepted evaluation resolves it', async () => {
    const view = mountDays({ linkedDate: '2026-10-22', availability: 'unresolved' })

    // A failed consultation replaces the (empty) candidates without accepting an evaluation.
    await view.setProps({ candidates: [] })
    expect(linkedOutcomes(view)).toEqual([])
    expect(lastDayReport(view)).toEqual({ cause: 'unresolved' })

    await view.setProps({ candidates: TWO_DAYS, availability: 'accepted' })

    expect(shownDay(view)).toBe('2026-10-22')
    expect(linkedOutcomes(view)).toEqual([{ date: '2026-10-22', outcome: 'shown' }])
  })

  it('consumes the linked day once, so later evaluations follow the user choice', async () => {
    const view = mountDays({ linkedDate: '2026-10-22', candidates: TWO_DAYS, availability: 'accepted' })
    await chooseDay(view, '2026-10-21')

    await view.setProps({ candidates: [], availability: 'unresolved' })
    await view.setProps({ candidates: [...TWO_DAYS], availability: 'accepted' })

    expect(shownDay(view)).toBe('2026-10-21')
    expect(linkedOutcomes(view)).toHaveLength(1)
    expect(lastDayReport(view)).toEqual({ cause: 'reconciliation', date: '2026-10-21' })
  })

  it('drops a pending linked day when another point is confirmed', async () => {
    const view = mountDays({ linkedDate: '2026-10-22' })

    await view.setProps({ point: B, candidates: TWO_DAYS, availability: 'accepted' })

    expect(shownDay(view)).toBe('2026-10-21')
    expect(linkedOutcomes(view)).toEqual([])
  })

  it('drops a pending linked day the owner withdraws', async () => {
    const view = mountDays({ linkedDate: '2026-10-22' })

    await view.setProps({ linkedDate: undefined })
    await view.setProps({ candidates: TWO_DAYS, availability: 'accepted' })

    expect(shownDay(view)).toBe('2026-10-21')
    expect(linkedOutcomes(view)).toEqual([])
  })

  it('starts no request, timer or history operation', async () => {
    const pushState = vi.spyOn(history, 'pushState')
    const replaceState = vi.spyOn(history, 'replaceState')
    const view = mountDays({ linkedDate: '2026-10-22' })

    await view.setProps({ candidates: TWO_DAYS, availability: 'accepted' })
    await chooseDay(view, '2026-10-21')

    expect(fetchSpy).not.toHaveBeenCalled()
    expect(pushState).not.toHaveBeenCalled()
    expect(replaceState).not.toHaveBeenCalled()
    pushState.mockRestore()
    replaceState.mockRestore()
  })
})
