import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'

import type { LocationEvaluationOutcome, LocationEvaluationResponse } from '../generated/types.gen'
import LocationConsultationResult from '../app/locationexperience/LocationConsultationResult.vue'

const A = { latitude: 42.8806, longitude: -8.5457 }
const QUERIED = { latitude: 42.88, longitude: -8.55 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 40_320, warnings: [] }
const POINT = { forecastCoordinate: QUERIED, effectivePoints: [] }

function window(start: string) {
  const end = new Date(Date.parse(start) + 2 * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = (['precipitation', 'wind', 'temperature', 'daylight'] as const)
    .map((indicator) => ({ indicator, category: 'favorable' as const, absences: [] }))
  return { start, end, category: 'favorable' as const, indicators, snowAbsences: [], snowReadings: [], warnings: [] }
}

function response(evaluation: LocationEvaluationOutcome): LocationEvaluationResponse {
  return { selected: A, durationHours: 2, consultedAt: '2026-10-21T09:12:00Z', evaluation }
}

const READY = response({
  status: 'ready',
  policyVersion: 'hiking-2026-10',
  forecast: RUN,
  point: POINT,
  candidates: [window('2026-10-21T10:00:00Z'), window('2026-10-22T10:00:00Z')],
})

let wrapper: VueWrapper | undefined

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

function shown(props: Record<string, unknown>): VueWrapper {
  wrapper = mount(LocationConsultationResult, {
    props: { locale: 'gl', entry: 0, point: A, durationHours: 2, ...props },
    slots: { default: '<p data-slot>share</p>' },
    attachTo: document.body,
  })
  return wrapper
}

describe('accepted consultation result', () => {
  it('presents a ready response with its time, run, provenance, methodology and candidates', () => {
    const view = shown({ response: READY })

    const context = view.get('[data-consultation-context]').text()
    expect(context).toContain('Consulta feita o mércores, 21/10/2026, 11:12 (UTC+02:00).')
    expect(context).toContain('Predición WRF 1km da execución do mércores, 21/10/2026, 02:00 (UTC+02:00), con 11 h de antigüidade.')
    expect(view.find('[data-provenance]').exists()).toBe(true)
    expect(view.find('[data-methodology]').exists()).toBe(true)
    expect(view.get('#candidates-heading').text()).toContain('2')
    expect(view.findAll('li')).not.toHaveLength(0)
  })

  it('places the slotted content between the result context and the candidate days', () => {
    shown({ response: READY })

    const order = [...document.body.querySelectorAll('[data-consultation-context], [data-slot], #candidates-heading')]
      .map((element) => (element.id || (element.hasAttribute('data-slot') ? 'slot' : 'context')))
    expect(order).toEqual(['context', 'slot', 'candidates-heading'])
  })

  it('presents a runless empty response with only its consultation time', () => {
    const view = shown({ response: response({ status: 'no_forecast', reason: 'no_usable_run' }) })

    expect(view.get('[data-consultation-context]').text()).toBe('Consulta feita o mércores, 21/10/2026, 11:12 (UTC+02:00).')
    expect(view.find('[data-provenance]').exists()).toBe(false)
    expect(view.find('[data-methodology]').exists()).toBe(false)
    expect(view.find('#candidates-heading').exists()).toBe(false)
    expect(view.emitted('day')).toEqual([[{ cause: 'reconciliation', date: undefined }]])
  })

  it('presents a run-bearing empty response in Spanish with its stale run, provenance and methodology', () => {
    const stale = { ...RUN, warnings: [{ code: 'stale_run' as const, ageSeconds: 40_320 }] }
    const view = shown({
      locale: 'es',
      response: response({
        status: 'insufficient_horizon',
        reason: 'horizon_shorter_than_duration',
        policyVersion: 'hiking-2026-10',
        forecast: stale,
        point: POINT,
        candidates: [],
      }),
    })

    const context = view.get('[data-consultation-context]').text()
    expect(context).toContain('Consulta realizada el miércoles, 21/10/2026, 11:12 (UTC+02:00).')
    expect(context).toContain('Predicción WRF 1km de la ejecución del miércoles, 21/10/2026, 02:00 (UTC+02:00), con 11 h de antigüedad.')
    expect(context).toContain('Esta ejecución es antigua: debería existir una más reciente.')
    expect(view.get('[data-provenance]').text()).toContain('Procedencia geográfica de la predicción')
    expect(view.get('[data-methodology]').text()).toContain('Política de valoración de esta consulta')
    expect(view.find('#candidates-heading').exists()).toBe(false)
  })

  it('renders no context and reports an unresolved day without an accepted response', () => {
    const view = shown({ response: undefined })

    expect(view.find('[data-consultation-context]').exists()).toBe(false)
    expect(view.find('[data-slot]').exists()).toBe(true)
    expect(view.emitted('day')).toEqual([[{ cause: 'unresolved' }]])
  })

  it('forwards day choices and linked-day resolutions', async () => {
    const view = shown({ response: READY, linkedDate: '2026-10-22' })

    expect(view.emitted('linked')).toEqual([[{ date: '2026-10-22', outcome: 'shown' }]])
    await view.get('#location-day button[data-day-date="2026-10-21"]').trigger('click')

    expect(view.emitted('day')!.at(-1)).toEqual([{ cause: 'choice', date: '2026-10-21' }])
  })

  it('forgets the chosen day when a new entry opens', async () => {
    const view = shown({ response: READY })
    await view.get('#location-day button[data-day-date="2026-10-22"]').trigger('click')

    await view.setProps({ entry: 1 })

    expect(view.get('#location-day button[aria-pressed="true"]').attributes('data-day-date')).toBe('2026-10-21')
    expect(view.emitted('day')!.at(-1)).toEqual([{ cause: 'reconciliation', date: '2026-10-21' }])
  })
})
