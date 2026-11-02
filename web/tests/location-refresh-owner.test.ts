import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { LocationEvaluationResponse } from '../generated/types.gen'
import { requestLocationEvaluation, type LocationRequestOutcome } from '../app/locationexperience/location-request'
import { useLocationConsultation, type ConsultationSelection } from '../app/locationexperience/useLocationConsultation'

vi.mock('../app/locationexperience/location-request', () => ({ requestLocationEvaluation: vi.fn() }))

const POINT = { latitude: 42.8806, longitude: -8.5457 }
const A: ConsultationSelection = { coordinate: POINT, durationHours: 2 }
const B: ConsultationSelection = { coordinate: { latitude: 43.3623, longitude: -8.4115 }, durationHours: 2 }
const FOUR: ConsultationSelection = { coordinate: POINT, durationHours: 4 }

function response(evaluation: LocationEvaluationResponse['evaluation'], consultedAt: string): LocationEvaluationResponse {
  return { selected: POINT, durationHours: 2, consultedAt, evaluation }
}

const ORIGINAL = response({ status: 'no_forecast', reason: 'no_usable_run' }, '2026-10-21T09:12:00Z')
const NEWER = response({ status: 'no_forecast', reason: 'no_usable_run' }, '2026-10-21T10:30:00Z')
const TEMPORARY = response({ status: 'temporary_failure' }, '2026-10-21T10:31:00Z')

const evaluated = (body: LocationEvaluationResponse): LocationRequestOutcome => ({ kind: 'evaluated', response: body })
const ACCEPTED = evaluated(ORIGINAL)
const REPLACEMENT = evaluated(NEWER)
const RETAINING: Array<[string, LocationRequestOutcome]> = [
  ['a temporary evaluation', evaluated(TEMPORARY)],
  ['a busy refusal', { kind: 'refused', code: 'busy' }],
  ['an unavailable eligibility refusal', { kind: 'refused', code: 'eligibility_unavailable' }],
  ['a network failure', { kind: 'failed', cause: 'network' }],
  ['a timeout', { kind: 'failed', cause: 'timeout' }],
  ['an unexpected response', { kind: 'failed', cause: 'unexpected_response' }],
]
const TERMINAL: Array<[string, LocationRequestOutcome]> = [
  ['an outside refusal', { kind: 'refused', code: 'outside_galicia' }],
  ['an invalid request refusal', { kind: 'refused', code: 'invalid_request' }],
]

let wrapper: VueWrapper | undefined
let owner: ReturnType<typeof useLocationConsultation>
let pending: Array<{ signal: AbortSignal, settle: (outcome: LocationRequestOutcome) => void }>

beforeEach(() => {
  pending = []
  // Unlike the real helper, this boundary returns the supplied outcome after abort.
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

async function settleLatest(outcome: LocationRequestOutcome): Promise<void> {
  pending.at(-1)!.settle(outcome)
  await flushPromises()
}

async function acceptA(): Promise<void> {
  owner.consult(A)
  await settleLatest(ACCEPTED)
}

describe('refresh admission', () => {
  it('admits one refresh of an accepted evaluation and nothing else while it loads', async () => {
    await acceptA()
    expect(owner.accepted.value).toBe(ORIGINAL)
    expect(owner.refreshable.value).toBe(true)

    expect(owner.refresh()).toBe(true)

    expect(owner.view.value).toEqual({ kind: 'loading', trigger: 'refresh' })
    expect(owner.accepted.value).toBe(ORIGINAL)
    expect(owner.refreshable.value).toBe(true)
    expect(owner.retryable.value).toBe(false)
    expect(owner.refresh()).toBe(false)
    expect(owner.retry()).toBe(false)
    expect(requestLocationEvaluation).toHaveBeenCalledTimes(2)
    expect(vi.mocked(requestLocationEvaluation).mock.calls[1]).toEqual([POINT, pending[1]!.signal, 2])
  })

  it('admits no refresh without a consultation or while a confirmation loads', () => {
    expect(owner.refresh()).toBe(false)
    owner.consult(A)

    expect(owner.refreshable.value).toBe(false)
    expect(owner.refresh()).toBe(false)
    expect(requestLocationEvaluation).toHaveBeenCalledTimes(1)
  })

  it.each([...RETAINING, ...TERMINAL])('admits no refresh after %s', async (_, outcome) => {
    owner.consult(A)
    await settleLatest(outcome)

    expect(owner.refreshable.value).toBe(false)
    expect(owner.refresh()).toBe(false)
    expect(requestLocationEvaluation).toHaveBeenCalledTimes(1)
  })

  it('keeps the request snapshot when the caller later mutates its selection', async () => {
    const mutable: ConsultationSelection = { coordinate: { ...POINT }, durationHours: 2 }
    owner.consult(mutable)
    await settleLatest(ACCEPTED)
    mutable.coordinate.latitude = 43.3623
    mutable.durationHours = 6

    owner.refresh()

    expect(owner.selection.value).toEqual(A)
    expect(vi.mocked(requestLocationEvaluation).mock.calls[1]![0]).toEqual(POINT)
    expect(vi.mocked(requestLocationEvaluation).mock.calls[1]![2]).toBe(2)
  })
})

describe('refresh settlement', () => {
  it.each(RETAINING)('retains the accepted result and its original time after %s', async (_, outcome) => {
    await acceptA()
    owner.refresh()
    await settleLatest(outcome)

    expect(owner.view.value).toEqual({ kind: 'settled', outcome })
    expect(owner.accepted.value).toBe(ORIGINAL)
    expect(owner.accepted.value?.consultedAt).toBe('2026-10-21T09:12:00Z')
    expect(owner.retryable.value).toBe(true)
    expect(owner.selection.value).toEqual(A)
  })

  it('replaces the accepted result with an accepted evaluation, even an empty one', async () => {
    await acceptA()
    owner.refresh()
    await settleLatest(REPLACEMENT)

    expect(owner.accepted.value).toBe(NEWER)
    expect(owner.refreshable.value).toBe(true)
  })

  it.each(TERMINAL)('clears the accepted result after %s', async (_, outcome) => {
    await acceptA()
    owner.refresh()
    await settleLatest(outcome)

    expect(owner.accepted.value).toBeUndefined()
    expect(owner.view.value).toEqual({ kind: 'settled', outcome })
    expect(owner.selection.value).toEqual(A)
  })

  it('preserves the baseline across retries until an accepted evaluation replaces it', async () => {
    await acceptA()
    owner.refresh()
    await settleLatest(evaluated(TEMPORARY))

    expect(owner.retry()).toBe(true)
    expect(owner.accepted.value).toBe(ORIGINAL)
    await settleLatest({ kind: 'failed', cause: 'network' })
    expect(owner.accepted.value).toBe(ORIGINAL)

    expect(owner.retry()).toBe(true)
    await settleLatest(REPLACEMENT)
    expect(owner.accepted.value).toBe(NEWER)
    expect(requestLocationEvaluation).toHaveBeenCalledTimes(4)
  })

  it('fabricates no baseline when the first consultation fails temporarily', async () => {
    owner.consult(A)
    await settleLatest(evaluated(TEMPORARY))
    owner.retry()
    await settleLatest(evaluated(TEMPORARY))

    expect(owner.accepted.value).toBeUndefined()
  })
})

describe('refresh revocation', () => {
  it('clears the baseline on an identical reconfirmation before anything settles', async () => {
    await acceptA()

    owner.consult({ coordinate: { ...POINT }, durationHours: 2 })

    expect(owner.accepted.value).toBeUndefined()
    expect(owner.view.value).toEqual({ kind: 'loading', trigger: 'confirmation' })
  })

  it.each([
    ['point replacement', [B]],
    ['duration changes', [FOUR, A]],
  ] as const)('ignores a late refresh outcome after %s', async (_, selections) => {
    await acceptA()
    owner.refresh()
    const refresh = pending.at(-1)!
    selections.forEach((selection) => owner.consult(selection))

    expect(refresh.signal.aborted).toBe(true)
    expect(owner.accepted.value).toBeUndefined()
    refresh.settle(REPLACEMENT)
    await flushPromises()

    expect(owner.accepted.value).toBeUndefined()
    expect(owner.view.value).toEqual({ kind: 'loading', trigger: 'confirmation' })
    await settleLatest({ kind: 'failed', cause: 'network' })
    expect(owner.accepted.value).toBeUndefined()
  })

  it('ignores a late refresh outcome after reset', async () => {
    await acceptA()
    owner.refresh()
    owner.reset()

    expect(pending[1]!.signal.aborted).toBe(true)
    expect(owner.accepted.value).toBeUndefined()
    await settleLatest(REPLACEMENT)
    expect(owner.accepted.value).toBeUndefined()
    expect(owner.view.value).toEqual({ kind: 'idle' })
  })

  it('ignores a late refresh outcome after unmount', async () => {
    await acceptA()
    owner.refresh()
    wrapper!.unmount()
    wrapper = undefined

    expect(pending[1]!.signal.aborted).toBe(true)
    expect(owner.accepted.value).toBeUndefined()
    await settleLatest(REPLACEMENT)
    expect(owner.accepted.value).toBeUndefined()
  })
})
