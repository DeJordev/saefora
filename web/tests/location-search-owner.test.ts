import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { GeographicNameCandidate } from '../generated/types.gen'
import { requestGeographicNameSearch, type NameSearchOutcome } from '../app/locationexperience/name-search-request'
import { useLocationNameSearch } from '../app/locationexperience/useLocationNameSearch'

vi.mock('../app/locationexperience/name-search-request', async (importOriginal) => ({
  ...await importOriginal<typeof import('../app/locationexperience/name-search-request')>(),
  requestGeographicNameSearch: vi.fn(),
}))

const POPULATION: GeographicNameCandidate = {
  source: 'cartociudad_population',
  id: '0001503',
  name: 'Santiago de Compostela',
  kind: { code: 'population' },
}
const NGBE: GeographicNameCandidate = {
  source: 'ngbe',
  id: '000123',
  name: 'Monte Pindo',
  kind: { code: 'ngbe', ngbeCode: '2.1.8' },
  coordinate: { latitude: 42.8806, longitude: -9.1234 },
}
const FOUND: NameSearchOutcome = { kind: 'found', response: { results: [POPULATION, NGBE], mayBeIncomplete: false } }
const EMPTY: NameSearchOutcome = { kind: 'found', response: { results: [], mayBeIncomplete: true } }
const BUSY: NameSearchOutcome = { kind: 'refused', code: 'busy' }
const UNAVAILABLE: NameSearchOutcome = { kind: 'refused', code: 'source_unavailable' }
const INVALID: NameSearchOutcome = { kind: 'refused', code: 'invalid_request' }
const NETWORK: NameSearchOutcome = { kind: 'failed', cause: 'network' }
const TIMEOUT: NameSearchOutcome = { kind: 'failed', cause: 'timeout' }
const MALFORMED: NameSearchOutcome = { kind: 'failed', cause: 'unexpected_response' }
const LATE = [
  ['results', FOUND], ['empty list', EMPTY], ['busy refusal', BUSY], ['source refusal', UNAVAILABLE],
  ['network failure', NETWORK], ['deadline', TIMEOUT], ['malformed response', MALFORMED],
  ['cancellation', { kind: 'aborted' }],
] as const

let wrapper: VueWrapper | undefined
let search: ReturnType<typeof useLocationNameSearch>
let pending: Array<{ text: string, signal: AbortSignal, settle: (outcome: NameSearchOutcome) => void }>

function mountOwner(): void {
  wrapper = mount(defineComponent({
    setup() {
      search = useLocationNameSearch()
      return () => null
    },
  }))
}

function submitted(text: string): void {
  search.draft.value = text
  search.submit()
}

async function settleCurrent(outcome: NameSearchOutcome): Promise<void> {
  pending.at(-1)!.settle(outcome)
  await flushPromises()
}

beforeEach(() => {
  pending = []
  // Unlike the real adapter, this boundary returns the supplied outcome after abort,
  // so the owner must reject obsolete settlements independently of cancellation.
  vi.mocked(requestGeographicNameSearch).mockImplementation((text, signal) => new Promise((resolve) => {
    pending.push({ text, signal, settle: resolve })
  }))
  mountOwner()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.clearAllMocks()
})

describe('editing and submission', () => {
  it('requests nothing while the text is typed', async () => {
    search.draft.value = 'P'
    search.draft.value = 'Pindo'
    await flushPromises()

    expect(requestGeographicNameSearch).not.toHaveBeenCalled()
    expect(search.view.value).toEqual({ kind: 'idle' })
  })

  it.each(['', ' ', 'P', '  P \t', 'Pi\u0007ndo', 'x'.repeat(101)])('refuses invalid text %j without a request', (text) => {
    submitted(text)

    expect(requestGeographicNameSearch).not.toHaveBeenCalled()
    expect(search.view.value).toEqual({ kind: 'settled', outcome: INVALID })
    expect(search.retryable.value).toBe(false)
  })

  it('submits the trimmed text once and shows loading before any answer', () => {
    submitted('  Monte Pindo ')

    expect(pending.map((request) => request.text)).toEqual(['Monte Pindo'])
    expect(search.view.value).toEqual({ kind: 'loading' })
    expect(search.loading.value).toBe(true)
    expect(search.draft.value).toBe('  Monte Pindo ')
  })

  it.each([['results', FOUND], ['an empty incomplete list', EMPTY], ['a failure', NETWORK]])('settles %s from the current search', async (_, outcome) => {
    submitted('Pindo')
    await settleCurrent(outcome)

    expect(search.view.value).toEqual({ kind: 'settled', outcome })
    expect(search.loading.value).toBe(false)
  })

  it('removes settled results when the text changes, without a request', async () => {
    submitted('Pindo')
    await settleCurrent(FOUND)
    search.draft.value = 'Pindo '

    expect(search.view.value).toEqual({ kind: 'idle' })
    expect(requestGeographicNameSearch).toHaveBeenCalledTimes(1)
  })

  it('removes an invalid-text explanation when the text changes', () => {
    submitted('P')
    search.draft.value = 'Pi'

    expect(search.view.value).toEqual({ kind: 'idle' })
  })
})

describe.each([
  ['a different submission', () => submitted('Santiago')],
  ['an identical submission', () => search.submit()],
  ['an edit back to the same text', () => {
    search.draft.value = 'Pind'
    search.draft.value = 'Pindo'
  }],
  ['an invalid submission', () => submitted('P')],
  ['a reset', () => search.reset()],
])('search authority after %s', (_, supersede) => {
  it.each(LATE)('ignores a late %s from the superseded search', async (_, outcome) => {
    submitted('Pindo')
    const obsolete = pending[0]!
    supersede()
    const shown = search.view.value

    expect(obsolete.signal.aborted).toBe(true)
    obsolete.settle(outcome)
    await flushPromises()

    expect(search.view.value).toBe(shown)
    expect(search.choice.value).toBeUndefined()
  })
})

describe('replacement of a pending search', () => {
  it.each(LATE)('lets only the later search settle after a late %s', async (_, outcome) => {
    submitted('Pindo')
    submitted('Santiago')
    pending[0]!.settle(outcome)
    await flushPromises()
    expect(search.view.value).toEqual({ kind: 'loading' })

    await settleCurrent(EMPTY)
    pending[0]!.settle(FOUND)
    await flushPromises()

    expect(pending.map((request) => request.text)).toEqual(['Pindo', 'Santiago'])
    expect(search.view.value).toEqual({ kind: 'settled', outcome: EMPTY })
  })

  it('submits identical text again as a new search', async () => {
    submitted('Pindo')
    await settleCurrent(FOUND)
    search.submit()

    expect(pending).toHaveLength(2)
    expect(pending[1]!.text).toBe('Pindo')
    expect(search.view.value).toEqual({ kind: 'loading' })
  })
})

describe('retry', () => {
  it.each([['busy', BUSY], ['source', UNAVAILABLE], ['network', NETWORK], ['deadline', TIMEOUT], ['malformed', MALFORMED]])(
    'resubmits the submitted text after a %s failure',
    async (_, outcome) => {
      submitted(' Pindo ')
      await settleCurrent(outcome)

      expect(search.retryable.value).toBe(true)
      expect(search.retry()).toBe(true)
      expect(pending.map((request) => request.text)).toEqual(['Pindo', 'Pindo'])
      expect(search.view.value).toEqual({ kind: 'loading' })
      expect(search.retryable.value).toBe(false)
    },
  )

  it.each([['results', FOUND], ['an empty list', EMPTY]])('is refused after %s', async (_, outcome) => {
    submitted('Pindo')
    await settleCurrent(outcome)

    expect(search.retryable.value).toBe(false)
    expect(search.retry()).toBe(false)
    expect(pending).toHaveLength(1)
  })

  it('is refused while idle, loading or after invalid text', () => {
    expect(search.retry()).toBe(false)
    submitted('Pindo')
    expect(search.retry()).toBe(false)
    submitted('P')
    expect(search.retry()).toBe(false)
    expect(pending).toHaveLength(1)
  })
})

describe('local result choice', () => {
  beforeEach(async () => {
    submitted('Pindo')
    await settleCurrent(FOUND)
  })

  it('starts unchosen and chooses by exact source and identifier', () => {
    expect(search.choice.value).toBeUndefined()

    expect(search.choose(NGBE)).toBe(true)

    expect(search.choice.value).toEqual({ source: 'ngbe', id: '000123' })
    expect(requestGeographicNameSearch).toHaveBeenCalledTimes(1)
  })

  it.each([
    ['an absent identifier', { ...POPULATION, id: '1503' }],
    ['another source with the same identifier', { ...NGBE, source: 'cartociudad_population' }],
  ])('refuses %s', (_, candidate) => {
    search.choose(POPULATION)

    expect(search.choose(candidate as GeographicNameCandidate)).toBe(false)
    expect(search.choice.value).toEqual({ source: 'cartociudad_population', id: '0001503' })
  })

  it.each([
    ['an edit', () => { search.draft.value = 'Pindos' }],
    ['a new submission', () => search.submit()],
    ['a reset', () => search.reset()],
  ])('is revoked by %s', (_, revoke) => {
    search.choose(NGBE)
    revoke()

    expect(search.choice.value).toBeUndefined()
  })

  it('is refused without settled results', () => {
    search.submit()

    expect(search.choose(NGBE)).toBe(false)
    expect(search.choice.value).toBeUndefined()
  })
})

describe('reset and unmount', () => {
  it('reset clears the text, results and choice without a request', async () => {
    submitted('Pindo')
    await settleCurrent(FOUND)
    search.choose(POPULATION)
    search.reset()

    expect(search.draft.value).toBe('')
    expect(search.view.value).toEqual({ kind: 'idle' })
    expect(search.choice.value).toBeUndefined()
    expect(requestGeographicNameSearch).toHaveBeenCalledTimes(1)
  })

  it.each(LATE)('ignores a late %s after unmount', async (_, outcome) => {
    submitted('Pindo')
    wrapper!.unmount()
    wrapper = undefined
    const shown = search.view.value

    expect(shown).toEqual({ kind: 'idle' })
    expect(pending[0]!.signal.aborted).toBe(true)
    pending[0]!.settle(outcome)
    await flushPromises()

    expect(search.view.value).toBe(shown)
  })

  it('leaves no deadline timer behind after unmount', async () => {
    const adapter = await vi.importActual<typeof import('../app/locationexperience/name-search-request')>(
      '../app/locationexperience/name-search-request',
    )
    vi.mocked(requestGeographicNameSearch).mockImplementation(adapter.requestGeographicNameSearch)
    vi.stubGlobal('fetch', vi.fn((request: Request) => new Promise((_, reject) => {
      request.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
    })))
    vi.useFakeTimers()

    submitted('Pindo')
    await flushPromises()
    expect(vi.getTimerCount()).toBe(1)
    wrapper!.unmount()
    wrapper = undefined
    await flushPromises()

    expect(vi.getTimerCount()).toBe(0)
  })
})
