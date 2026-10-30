import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { requestLocationEvaluation, type LocationRequestOutcome } from '../app/locationexperience/location-request'
import { useLocationConsultation, type ConsultationSelection } from '../app/locationexperience/useLocationConsultation'

vi.mock('../app/locationexperience/location-request', () => ({ requestLocationEvaluation: vi.fn() }))

const POINT = { latitude: 42.8806, longitude: -8.5457 }
const A: ConsultationSelection = { coordinate: POINT, durationHours: 2 }
const B: ConsultationSelection = { coordinate: { latitude: 43.3623, longitude: -8.4115 }, durationHours: 2 }
const FOUR: ConsultationSelection = { coordinate: POINT, durationHours: 4 }
const FAILURE: LocationRequestOutcome = { kind: 'failed', cause: 'network' }
const REFUSAL: LocationRequestOutcome = { kind: 'refused', code: 'outside_galicia' }
const EVALUATED: LocationRequestOutcome = {
  kind: 'evaluated',
  response: {
    selected: POINT, durationHours: 2, consultedAt: '2026-10-21T09:12:00Z',
    evaluation: { status: 'no_forecast', reason: 'no_usable_run' },
  },
}
const OUTCOMES = [['evaluation', EVALUATED], ['refusal', REFUSAL], ['failure', FAILURE]] as const

let wrapper: VueWrapper | undefined
let owner: ReturnType<typeof useLocationConsultation>
let pending: Array<{ signal: AbortSignal, settle: (outcome: LocationRequestOutcome) => void }>

beforeEach(() => {
  pending = []
  // Unlike the real helper, this boundary returns the supplied outcome after abort.
  // The owner must reject obsolete work independently of transport cancellation.
  vi.mocked(requestLocationEvaluation).mockImplementation((_, signal) => new Promise((resolve) => {
    pending.push({ signal, settle: resolve })
  }))
  wrapper = mount(defineComponent({
    setup() {
      owner = useLocationConsultation()
      return () => null
    },
  }))
})

afterEach(() => {
  wrapper?.unmount()
  vi.clearAllMocks()
})

describe('consultation authority after unmount', () => {
  it.each(OUTCOMES)('ignores a late %s without relying on the request helper', async (_, outcome) => {
    owner.consult(A)
    const loading = owner.view.value
    wrapper!.unmount()
    wrapper = undefined

    expect(pending[0]!.signal.aborted).toBe(true)
    pending[0]!.settle(outcome)
    await flushPromises()

    expect(owner.selection.value).toEqual(A)
    expect(owner.view.value).toBe(loading)
    expect(owner.loading.value).toBe(true)
    expect(owner.retryable.value).toBe(false)
  })
})

describe.each([
  ['point replacement', [A, B]],
  ['repeated duration identity', [A, FOUR, A]],
] as const)('consultation authority after %s', (_, selections) => {
  it.each(OUTCOMES)('ignores an obsolete %s while current work loads', async (_, outcome) => {
    selections.forEach((selection) => owner.consult(selection))
    const loading = owner.view.value

    for (const obsolete of pending.slice(0, -1)) {
      expect(obsolete.signal.aborted).toBe(true)
      obsolete.settle(outcome)
      await flushPromises()
      expect(owner.selection.value).toEqual(selections.at(-1))
      expect(owner.view.value).toBe(loading)
      expect(owner.loading.value).toBe(true)
      expect(owner.retryable.value).toBe(false)
    }
    pending.at(-1)!.settle(FAILURE)
    await flushPromises()
    expect(owner.view.value).toEqual({ kind: 'settled', outcome: FAILURE })
    expect(owner.retryable.value).toBe(true)
  })

  it.each(OUTCOMES)('ignores an obsolete %s after current work settles', async (_, outcome) => {
    selections.forEach((selection) => owner.consult(selection))
    pending.at(-1)!.settle({ kind: 'refused', code: 'busy' })
    await flushPromises()
    const settled = owner.view.value

    for (const obsolete of pending.slice(0, -1)) {
      obsolete.settle(outcome)
      await flushPromises()
      expect(owner.selection.value).toEqual(selections.at(-1))
      expect(owner.view.value).toBe(settled)
      expect(owner.loading.value).toBe(false)
      expect(owner.retryable.value).toBe(true)
    }
  })
})

describe('consultation reset', () => {
  const IDLE = { kind: 'idle' }

  it.each(OUTCOMES)('ignores a late %s after resetting current work', async (_, outcome) => {
    owner.consult(A)
    owner.reset()

    expect(pending[0]!.signal.aborted).toBe(true)
    pending[0]!.settle(outcome)
    await flushPromises()

    expect(owner.selection.value).toBeUndefined()
    expect(owner.view.value).toEqual(IDLE)
    expect(owner.loading.value).toBe(false)
    expect(owner.retryable.value).toBe(false)
  })

  it('clears a settled retryable outcome and admits no retry', async () => {
    owner.consult(A)
    pending[0]!.settle(FAILURE)
    await flushPromises()

    owner.reset()

    expect(owner.selection.value).toBeUndefined()
    expect(owner.view.value).toEqual(IDLE)
    expect(owner.retry()).toBe(false)
    expect(requestLocationEvaluation).toHaveBeenCalledTimes(1)
  })

  it('is harmless when repeated or without a consultation and starts no request', () => {
    owner.reset()
    owner.reset()

    expect(owner.selection.value).toBeUndefined()
    expect(owner.view.value).toEqual(IDLE)
    expect(requestLocationEvaluation).not.toHaveBeenCalled()
  })

  it.each(OUTCOMES)('keeps ownership for a later consultation against a late %s', async (_, outcome) => {
    owner.consult(A)
    owner.reset()
    owner.consult(B)
    const loading = owner.view.value

    pending[0]!.settle(outcome)
    await flushPromises()
    expect(owner.selection.value).toEqual(B)
    expect(owner.view.value).toBe(loading)

    pending[1]!.settle(FAILURE)
    await flushPromises()
    expect(owner.view.value).toEqual({ kind: 'settled', outcome: FAILURE })
    expect(owner.retry()).toBe(true)
    expect(owner.selection.value).toEqual(B)
  })
})
