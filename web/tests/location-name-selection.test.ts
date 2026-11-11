import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { ResolvedGeographicName } from '../generated/types.gen'
import LocationNameSelection from '../app/locationexperience/LocationNameSelection.vue'
import type { NameSelection } from '../app/locationexperience/name-resolution-request'
import { resolutionMessages } from '../app/locationexperience/resolution-messages'
import type { NameResolutionView, SettledResolutionOutcome } from '../app/locationexperience/useLocationNameResolution'

const SELECTION: NameSelection = Object.freeze({ source: 'ngbe', id: '000123' })
const PINDO: ResolvedGeographicName = {
  source: 'ngbe',
  id: '000123',
  name: 'Monte Pindo',
  kind: { code: 'ngbe', ngbeCode: '4.1.2' },
  municipality: 'Carnota',
  province: 'A Coruña',
  coordinate: { latitude: 42.8806, longitude: -9.1234 },
}

type Props = {
  locale?: 'gl' | 'es'
  selection?: Readonly<NameSelection>
  view: NameResolutionView
  retryable?: boolean
}

let wrapper: VueWrapper | undefined
let fetchSpy: ReturnType<typeof vi.spyOn>

function mountSelection(props: Props): VueWrapper {
  wrapper = mount(LocationNameSelection, { props: { selection: SELECTION, retryable: false, ...props }, attachTo: document.body })
  return wrapper
}

const settled = (outcome: SettledResolutionOutcome): NameResolutionView => ({ kind: 'settled', outcome })
const resolved = (name: ResolvedGeographicName = PINDO) => settled({ kind: 'resolved', name })
const status = () => wrapper!.find('[data-resolution-status]')
const review = () => wrapper!.find('[data-resolution-review]')
const retryButton = () => wrapper!.find<HTMLButtonElement>('[data-resolution-retry]')

beforeEach(() => {
  fetchSpy = vi.spyOn(globalThis, 'fetch')
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  expect(fetchSpy).not.toHaveBeenCalled()
  vi.restoreAllMocks()
})

describe('LocationNameSelection before and while resolving', () => {
  it('keeps an empty announced status and shows nothing else while idle', () => {
    mountSelection({ selection: undefined, view: { kind: 'idle' } })

    expect(status().attributes('role')).toBe('status')
    expect(status().text()).toBe('')
    expect(review().exists()).toBe(false)
    expect(retryButton().exists()).toBe(false)
  })

  it.each(['gl', 'es'] as const)('announces loading without a point or retry in %s', (locale) => {
    mountSelection({ locale, view: { kind: 'loading' } })

    expect(status().text()).toBe(resolutionMessages[locale].status.loading)
    expect(review().exists()).toBe(false)
    expect(retryButton().exists()).toBe(false)
  })
})

describe('LocationNameSelection with a resolved point', () => {
  it.each(['gl', 'es'] as const)('presents name, municipality, point and its meaning in %s', (locale) => {
    const text = resolutionMessages[locale]
    mountSelection({ locale, view: resolved() })

    expect(status().text()).toBe(text.status.resolved)
    const details = review().findAll('dt').map((term, index) => [term.text(), review().findAll('dd')[index]!.text()])
    expect(details).toEqual([
      [text.name, 'Monte Pindo'],
      [text.municipality, 'Carnota'],
      [text.latitude, '42.8806'],
      [text.longitude, '-9.1234'],
    ])
    expect(review().text()).toContain(text.representative)
    expect(review().text()).toContain(text.confirmation)
    expect(retryButton().exists()).toBe(false)
    expect(wrapper!.emitted()).toEqual({})
  })

  it('omits an absent municipality instead of recovering it from elsewhere', () => {
    mountSelection({ view: resolved({ ...PINDO, municipality: undefined }) })

    expect(review().findAll('dt').map((term) => term.text())).toEqual([
      resolutionMessages.gl.name,
      resolutionMessages.gl.latitude,
      resolutionMessages.gl.longitude,
    ])
    expect(review().text()).not.toContain('Carnota')
  })

  it('writes plain decimals for very small coordinates', () => {
    mountSelection({ view: resolved({ ...PINDO, coordinate: { latitude: 4.2e-7, longitude: -9e-7 } }) })

    expect(review().findAll('dd').slice(-2).map((value) => value.text())).toEqual(['0.00000042', '-0.0000009'])
  })

  it('renders malformed-looking source text literally', () => {
    const name = '<img src=x onerror=alert(1)> {name} $&'
    mountSelection({ view: resolved({ ...PINDO, name, municipality: '<b>Carnota</b>' }) })

    expect(review().find('img').exists()).toBe(false)
    expect(review().find('b').exists()).toBe(false)
    expect(review().findAll('dd').map((value) => value.text()).slice(0, 2)).toEqual([name, '<b>Carnota</b>'])
  })
})

describe('LocationNameSelection with a failed resolution', () => {
  it.each([
    [{ kind: 'refused', code: 'invalid_request' }, false],
    [{ kind: 'refused', code: 'result_unavailable' }, false],
    [{ kind: 'refused', code: 'busy' }, true],
    [{ kind: 'refused', code: 'source_unavailable' }, true],
    [{ kind: 'failed', cause: 'unexpected_response' }, true],
    [{ kind: 'failed', cause: 'network' }, true],
    [{ kind: 'failed', cause: 'timeout' }, true],
  ] as const)('announces %o distinctly with retry %s in both locales', (outcome, retryable) => {
    const key = outcome.kind === 'refused' ? outcome.code : outcome.cause
    for (const locale of ['gl', 'es'] as const) {
      mountSelection({ locale, view: settled(outcome), retryable })

      expect(status().text()).toBe(resolutionMessages[locale].status[key])
      expect(review().exists()).toBe(false)
      expect(retryButton().exists()).toBe(retryable)
      if (retryable) {
        expect(retryButton().text()).toBe(resolutionMessages[locale].retry)
        expect(retryButton().attributes('aria-disabled')).toBeUndefined()
      }
      wrapper!.unmount()
      wrapper = undefined
    }
  })

  it('distinguishes every outcome message within each locale', () => {
    for (const locale of ['gl', 'es'] as const) {
      const messages = Object.values(resolutionMessages[locale].status)
      expect(new Set(messages).size).toBe(messages.length)
    }
  })

  it('keeps the same message keys in both locales', () => {
    const keys = (value: object): string[] => Object.entries(value).flatMap(([key, nested]) => (
      typeof nested === 'object' ? keys(nested).map((inner) => `${key}.${inner}`) : [key]
    ))
    expect(keys(resolutionMessages.es)).toEqual(keys(resolutionMessages.gl))
  })
})

describe('LocationNameSelection retry and focus', () => {
  it('asks its owner to retry once per admitted activation', async () => {
    mountSelection({ view: settled({ kind: 'failed', cause: 'network' }), retryable: true })

    await retryButton().trigger('click')
    expect(wrapper!.emitted('retry')).toHaveLength(1)

    await wrapper!.setProps({ view: { kind: 'loading' }, retryable: false })
    expect(retryButton().attributes('aria-disabled')).toBe('true')
    await retryButton().trigger('click')
    expect(wrapper!.emitted('retry')).toHaveLength(1)
  })

  it('keeps an activated retry focused through a successful settlement', async () => {
    mountSelection({ view: settled({ kind: 'refused', code: 'busy' }), retryable: true })
    retryButton().element.focus()
    await retryButton().trigger('click')
    await wrapper!.setProps({ view: { kind: 'loading' }, retryable: false })

    await wrapper!.setProps({ view: resolved() })

    expect(retryButton().attributes('aria-disabled')).toBe('true')
    expect(document.activeElement).toBe(retryButton().element)
    expect(status().text()).toBe(resolutionMessages.gl.status.resolved)
  })

  it('drops an activated retry once another selection replaces it', async () => {
    mountSelection({ view: settled({ kind: 'failed', cause: 'timeout' }), retryable: true })
    await retryButton().trigger('click')

    await wrapper!.setProps({ selection: Object.freeze({ source: 'ngbe', id: '000124' }), view: { kind: 'loading' }, retryable: false })

    expect(retryButton().exists()).toBe(false)
  })

  it('never moves focus when an outcome settles', async () => {
    const outside = document.createElement('button')
    document.body.append(outside)
    outside.focus()
    mountSelection({ view: { kind: 'loading' } })

    await wrapper!.setProps({ view: resolved() })
    expect(document.activeElement).toBe(outside)
    await wrapper!.setProps({ view: settled({ kind: 'failed', cause: 'network' }), retryable: true })
    expect(document.activeElement).toBe(outside)
    outside.remove()
  })
})
