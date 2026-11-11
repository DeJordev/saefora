import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { ResolvedGeographicName } from '../generated/types.gen'
import {
  requestGeographicNameResolution,
  type NameResolutionOutcome,
  type NameSelection,
} from '../app/locationexperience/name-resolution-request'
import { useLocationNameResolution } from '../app/locationexperience/useLocationNameResolution'

vi.mock('../app/locationexperience/name-resolution-request', async (importOriginal) => ({
  ...await importOriginal<typeof import('../app/locationexperience/name-resolution-request')>(),
  requestGeographicNameResolution: vi.fn(),
}))

const PINDO: NameSelection = { source: 'ngbe', id: '000123' }
const PINDAS: NameSelection = { source: 'cartociudad_population', id: '0001503' }
const PINDO_POINT: ResolvedGeographicName = {
  source: 'ngbe',
  id: '000123',
  name: 'Monte Pindo',
  kind: { code: 'ngbe', ngbeCode: '2.1.8' },
  municipality: 'Carnota',
  coordinate: { latitude: 42.8806, longitude: -9.1234 },
}
const PINDAS_POINT: ResolvedGeographicName = {
  source: 'cartociudad_population',
  id: '0001503',
  name: 'Pindas',
  kind: { code: 'population' },
  coordinate: { latitude: 42.9, longitude: -8.5 },
}
const RESOLVED_PINDO: NameResolutionOutcome = { kind: 'resolved', name: PINDO_POINT }
const RESOLVED_PINDAS: NameResolutionOutcome = { kind: 'resolved', name: PINDAS_POINT }
const BUSY: NameResolutionOutcome = { kind: 'refused', code: 'busy' }
const UNAVAILABLE: NameResolutionOutcome = { kind: 'refused', code: 'source_unavailable' }
const INVALID: NameResolutionOutcome = { kind: 'refused', code: 'invalid_request' }
const GONE: NameResolutionOutcome = { kind: 'refused', code: 'result_unavailable' }
const NETWORK: NameResolutionOutcome = { kind: 'failed', cause: 'network' }
const TIMEOUT: NameResolutionOutcome = { kind: 'failed', cause: 'timeout' }
const MALFORMED: NameResolutionOutcome = { kind: 'failed', cause: 'unexpected_response' }
const LATE = [
  ['success', RESOLVED_PINDO], ['busy refusal', BUSY], ['source refusal', UNAVAILABLE],
  ['unavailable result', GONE], ['network failure', NETWORK], ['deadline', TIMEOUT],
  ['malformed response', MALFORMED], ['cancellation', { kind: 'aborted' }],
] as const

let wrapper: VueWrapper | undefined
let resolution: ReturnType<typeof useLocationNameResolution>
let pending: Array<{ selection: NameSelection, signal: AbortSignal, settle: (outcome: NameResolutionOutcome) => void }>

async function settle(index: number, outcome: NameResolutionOutcome): Promise<void> {
  pending[index]!.settle(outcome)
  await flushPromises()
}

beforeEach(() => {
  pending = []
  // Unlike the real request, this boundary still settles after abort, so the
  // owner must reject obsolete settlements independently of cancellation.
  vi.mocked(requestGeographicNameResolution).mockImplementation((selection, signal) => new Promise((resolve) => {
    pending.push({ selection, signal, settle: resolve })
  }))
  wrapper = mount(defineComponent({
    setup() {
      resolution = useLocationNameResolution()
      return () => null
    },
  }))
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.clearAllMocks()
})

describe('resolving a selection', () => {
  it('starts idle without a selection or request', () => {
    expect(resolution.view.value).toEqual({ kind: 'idle' })
    expect(resolution.selection.value).toBeUndefined()
    expect(requestGeographicNameResolution).not.toHaveBeenCalled()
  })

  it('requests the exact pair once and shows loading before any answer', () => {
    resolution.resolve(PINDO)

    expect(pending.map((request) => request.selection)).toEqual([PINDO])
    expect(resolution.view.value).toEqual({ kind: 'loading' })
    expect(resolution.loading.value).toBe(true)
    expect(resolution.selection.value).toEqual(PINDO)
  })

  it('keeps an immutable snapshot of the selection with its leading zeros', () => {
    const chosen = { source: 'ngbe' as const, id: '000123' }
    resolution.resolve(chosen)
    chosen.id = '123'

    expect(resolution.selection.value).toEqual({ source: 'ngbe', id: '000123' })
    expect(pending[0]!.selection).toEqual({ source: 'ngbe', id: '000123' })
    expect(Object.isFrozen(resolution.selection.value)).toBe(true)
  })

  it.each([
    ['a resolved point', RESOLVED_PINDO], ['a refusal', BUSY], ['a failure', NETWORK],
  ])('settles %s from the current resolution', async (_, outcome) => {
    resolution.resolve(PINDO)
    await settle(0, outcome)

    expect(resolution.view.value).toEqual({ kind: 'settled', outcome })
    expect(resolution.loading.value).toBe(false)
    expect(resolution.selection.value).toEqual(PINDO)
  })
})

describe('explicit retry', () => {
  it.each([
    ['busy', BUSY], ['source unavailable', UNAVAILABLE], ['network', NETWORK],
    ['deadline', TIMEOUT], ['malformed response', MALFORMED],
  ])('retries the same selection after a %s failure', async (_, outcome) => {
    resolution.resolve(PINDO)
    await settle(0, outcome)

    expect(resolution.retryable.value).toBe(true)
    expect(resolution.retry()).toBe(true)
    expect(pending.map((request) => request.selection)).toEqual([PINDO, PINDO])
    expect(resolution.view.value).toEqual({ kind: 'loading' })

    await settle(1, RESOLVED_PINDO)
    expect(resolution.view.value).toEqual({ kind: 'settled', outcome: RESOLVED_PINDO })
  })

  it.each([
    ['a resolved point', RESOLVED_PINDO], ['an invalid selection', INVALID], ['an unavailable result', GONE],
  ])('offers no retry after %s', async (_, outcome) => {
    resolution.resolve(PINDO)
    await settle(0, outcome)

    expect(resolution.retryable.value).toBe(false)
    expect(resolution.retry()).toBe(false)
    expect(requestGeographicNameResolution).toHaveBeenCalledTimes(1)
  })

  it('offers no retry while idle or loading', () => {
    expect(resolution.retry()).toBe(false)
    resolution.resolve(PINDO)

    expect(resolution.retryable.value).toBe(false)
    expect(resolution.retry()).toBe(false)
    expect(requestGeographicNameResolution).toHaveBeenCalledTimes(1)
  })
})

describe.each([
  ['another selection', () => resolution.resolve(PINDAS)],
  ['the same selection again', () => resolution.resolve(PINDO)],
  ['a reset', () => resolution.reset()],
  ['unmounting', () => {
    wrapper!.unmount()
    wrapper = undefined
  }],
])('superseding by %s', (_, supersede) => {
  it('revokes the pending resolution before aborting it', () => {
    resolution.resolve(PINDO)
    const revoked = resolution.selection.value
    let selectionAtAbort: NameSelection | undefined | 'not aborted' = 'not aborted'
    pending[0]!.signal.addEventListener('abort', () => {
      selectionAtAbort = resolution.selection.value
    })
    supersede()

    expect(pending[0]!.signal.aborted).toBe(true)
    expect(selectionAtAbort).not.toBe('not aborted')
    expect(selectionAtAbort).not.toBe(revoked)
  })

  it.each(LATE)('ignores a late %s from the superseded resolution', async (_, outcome) => {
    resolution.resolve(PINDO)
    supersede()
    const after = { view: resolution.view.value, selection: resolution.selection.value }
    await settle(0, outcome)

    expect(resolution.view.value).toEqual(after.view)
    expect(resolution.selection.value).toEqual(after.selection)
  })
})

describe('replacement and reset', () => {
  it('lets only the newer selection settle, whatever order the answers arrive in', async () => {
    resolution.resolve(PINDO)
    resolution.resolve(PINDAS)
    await settle(1, RESOLVED_PINDAS)
    await settle(0, RESOLVED_PINDO)

    expect(resolution.selection.value).toEqual(PINDAS)
    expect(resolution.view.value).toEqual({ kind: 'settled', outcome: RESOLVED_PINDAS })
  })

  it('ignores a late answer to the retry it replaced', async () => {
    resolution.resolve(PINDO)
    await settle(0, NETWORK)
    resolution.retry()
    resolution.resolve(PINDAS)
    await settle(1, RESOLVED_PINDO)

    expect(resolution.selection.value).toEqual(PINDAS)
    expect(resolution.view.value).toEqual({ kind: 'loading' })
  })

  it('clears a settled outcome and its selection on reset without requesting anything', async () => {
    resolution.resolve(PINDO)
    await settle(0, NETWORK)
    resolution.reset()

    expect(resolution.view.value).toEqual({ kind: 'idle' })
    expect(resolution.selection.value).toBeUndefined()
    expect(resolution.retryable.value).toBe(false)
    expect(resolution.retry()).toBe(false)
    expect(requestGeographicNameResolution).toHaveBeenCalledTimes(1)
  })

  it('ignores a late answer to a retry that was reset', async () => {
    resolution.resolve(PINDO)
    await settle(0, BUSY)
    resolution.retry()
    resolution.reset()
    await settle(1, RESOLVED_PINDO)

    expect(resolution.view.value).toEqual({ kind: 'idle' })
    expect(resolution.selection.value).toBeUndefined()
  })
})
