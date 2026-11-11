import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { GeographicNameCandidate } from '../generated/types.gen'
import LocationSearch from '../app/locationexperience/LocationSearch.vue'
import { requestGeographicNameSearch, type NameSearchOutcome } from '../app/locationexperience/name-search-request'
import { searchAttributions, searchMessages } from '../app/locationexperience/search-messages'

vi.mock('../app/locationexperience/name-search-request', async (importOriginal) => ({
  ...await importOriginal<typeof import('../app/locationexperience/name-search-request')>(),
  requestGeographicNameSearch: vi.fn(),
}))

const POPULATION: GeographicNameCandidate = {
  source: 'cartociudad_population',
  id: '0001503',
  name: 'Santiago de Compostela',
  kind: { code: 'population' },
  municipality: 'Santiago de Compostela',
  province: 'A Coruña',
}
const NGBE: GeographicNameCandidate = {
  source: 'ngbe',
  id: '000123',
  name: 'Monte Pindo',
  kind: { code: 'ngbe', ngbeCode: '4.1.2' },
  municipality: 'Carnota',
  coordinate: { latitude: 42.8806, longitude: -9.1234 },
}

function found(results: GeographicNameCandidate[], mayBeIncomplete = false): NameSearchOutcome {
  return { kind: 'found', response: { results, mayBeIncomplete } }
}

let wrapper: VueWrapper | undefined
let pending: Array<{ text: string, settle: (outcome: NameSearchOutcome) => void }>

function mountSearch(locale: 'gl' | 'es' = 'gl'): VueWrapper {
  wrapper = mount(LocationSearch, { props: { locale }, attachTo: document.body })
  return wrapper
}

async function search(text: string): Promise<void> {
  await wrapper!.find('[data-search-form] input').setValue(text)
  await wrapper!.find('[data-search-form] button[type="submit"]').trigger('click')
  await flushPromises()
}

async function settle(outcome: NameSearchOutcome): Promise<void> {
  pending.at(-1)!.settle(outcome)
  await flushPromises()
}

const status = () => wrapper!.find('[data-search-status]').text()
const results = () => wrapper!.findAll('[data-search-results] label').map((label) => label.text())

beforeEach(() => {
  pending = []
  vi.mocked(requestGeographicNameSearch).mockImplementation((text) => new Promise((resolve) => {
    pending.push({ text, settle: resolve })
  }))
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.clearAllMocks()
})

describe('LocationSearch before submission', () => {
  it.each(['gl', 'es'] as const)('explains processing, attributes sources and offers coordinates in %s', (locale) => {
    const text = searchMessages[locale]
    mountSearch(locale)

    expect(wrapper!.find('h2').text()).toBe(text.heading)
    expect(wrapper!.text()).toContain(text.disclosure)
    expect(wrapper!.text()).toContain(text.coordinateAlternative)
    const links = wrapper!.findAll('[data-search-attribution] a')
    expect(links.map((link) => [link.text(), link.attributes('href'), link.attributes('rel')])).toEqual(
      searchAttributions.map(({ text: label, href }) => [label, href, 'noreferrer noopener']),
    )
    const input = wrapper!.find('[data-search-form] input')
    expect(wrapper!.find(`label[for="${input.attributes('id')}"]`).text()).toBe(text.label)
    expect(input.attributes('aria-describedby')).toBeTruthy()
    expect(wrapper!.find('[data-search-form]').attributes('role')).toBe('search')
    expect(status()).toBe('')
  })

  it('sends nothing while typing', async () => {
    mountSearch()
    await wrapper!.find('[data-search-form] input').setValue('Monte Pindo')

    expect(requestGeographicNameSearch).not.toHaveBeenCalled()
  })

  it('refuses invalid text with a correction and no request or retry', async () => {
    mountSearch()
    await search(' a ')

    expect(requestGeographicNameSearch).not.toHaveBeenCalled()
    expect(status()).toBe(searchMessages.gl.status.invalid_request)
    expect(wrapper!.find('[data-search-retry]').exists()).toBe(false)
  })
})

describe('LocationSearch submission', () => {
  it('submits with the button and announces loading', async () => {
    mountSearch()
    await search('  Monte Pindo ')

    expect(pending.map(({ text }) => text)).toEqual(['Monte Pindo'])
    expect(status()).toBe(searchMessages.gl.status.loading)
  })

  it('submits through the same native form', async () => {
    mountSearch()
    await wrapper!.find('[data-search-form] input').setValue('Pindo')
    await wrapper!.find('[data-search-form]').trigger('submit')

    expect(pending.map(({ text }) => text)).toEqual(['Pindo'])
  })

  it('lists results in server order with kind, municipality and limited notice, none chosen', async () => {
    mountSearch()
    await search('Santiago')
    await settle(found([POPULATION, NGBE]))

    expect(status()).toBe('Atopáronse 2 lugares.')
    expect(results()).toEqual([
      'Santiago de Compostela — Poboación (CartoCiudad), concello de Santiago de Compostela',
      'Monte Pindo — Orografía ou área xeográfica, NGBE 4.1.2, concello de Carnota',
    ])
    expect(wrapper!.find('[data-search-results] legend').text()).toBe(searchMessages.gl.results)
    expect(wrapper!.text()).toContain(searchMessages.gl.limited)
    expect(wrapper!.text()).toContain(searchMessages.gl.choiceNotice)
    expect(wrapper!.text()).not.toContain(searchMessages.gl.incomplete)
    expect(wrapper!.findAll('input[type="radio"]').every((radio) => !(radio.element as HTMLInputElement).checked)).toBe(true)
  })

  it('names one result in the singular', async () => {
    mountSearch('es')
    await search('Pindo')
    await settle(found([NGBE]))

    expect(status()).toBe(searchMessages.es.status.foundOne)
    expect(results()).toEqual(['Monte Pindo — Orografía o área geográfica, NGBE 4.1.2, municipio de Carnota'])
  })

  it('labels every admitted NGBE family and an unknown one without inventing a class', async () => {
    const codes = ['2.1.3', '5.2', '6.1.1', '7.1']
    mountSearch()
    await search('Lugar')
    await settle(found(codes.map((code, index) => ({ ...NGBE, id: String(index), name: `Lugar ${index}`, kind: { code: 'ngbe', ngbeCode: code } }))))

    expect(results()).toEqual([
      'Lugar 0 — Poboación, NGBE 2.1.3, concello de Carnota',
      'Lugar 1 — Hidrografía continental, NGBE 5.2, concello de Carnota',
      'Lugar 2 — Relevo ou hidrografía costeira, NGBE 6.1.1, concello de Carnota',
      'Lugar 3 — Entidade xeográfica, NGBE 7.1, concello de Carnota',
    ])
  })

  it('adds province, then coordinates, then source identity only to otherwise identical results', async () => {
    const shared = { name: 'San Martiño', municipality: 'Ourense' }
    mountSearch()
    await search('San Martiño')
    await settle(found([
      { ...POPULATION, ...shared, id: 'p1', province: 'Ourense' },
      { ...POPULATION, ...shared, id: 'p2', province: 'Lugo' },
      { ...NGBE, ...shared, id: '01', province: undefined, kind: { code: 'ngbe', ngbeCode: '4.1' } },
      { ...NGBE, ...shared, id: '02', province: undefined, kind: { code: 'ngbe', ngbeCode: '4.1' }, coordinate: { latitude: 42.1, longitude: -7.5 } },
      { ...POPULATION, name: 'Outro', municipality: undefined, province: undefined, id: 'p3' },
      { ...POPULATION, name: 'Outro', municipality: undefined, province: undefined, id: 'p4' },
    ]))

    expect(results()).toEqual([
      'San Martiño — Poboación (CartoCiudad), concello de Ourense, provincia de Ourense',
      'San Martiño — Poboación (CartoCiudad), concello de Ourense, provincia de Lugo',
      'San Martiño — Orografía ou área xeográfica, NGBE 4.1, concello de Ourense, latitude 42.8806, lonxitude -9.1234',
      'San Martiño — Orografía ou área xeográfica, NGBE 4.1, concello de Ourense, latitude 42.1, lonxitude -7.5',
      'Outro — Poboación (CartoCiudad), identificador CartoCiudad p3',
      'Outro — Poboación (CartoCiudad), identificador CartoCiudad p4',
    ])
  })

  it('renders source markup as literal text', async () => {
    mountSearch()
    await search('Pindo')
    await settle(found([{ ...NGBE, name: '<img src=x onerror=alert(1)>Pindo', municipality: '<b>Carnota</b>' }]))

    expect(wrapper!.find('[data-search-results] img').exists()).toBe(false)
    expect(wrapper!.find('[data-search-results] b').exists()).toBe(false)
    expect(results()[0]).toContain('<img src=x onerror=alert(1)>Pindo')
  })

  it('explains an incomplete list', async () => {
    mountSearch()
    await search('Pindo')
    await settle(found([NGBE], true))

    expect(wrapper!.text()).toContain(searchMessages.gl.incomplete)
  })

  it.each([false, true])('invites refinement or coordinates on an empty list (incomplete: %s) without retry', async (incomplete) => {
    mountSearch()
    await search('Inexistente')
    await settle(found([], incomplete))

    expect(status()).toBe(searchMessages.gl.status.empty)
    expect(wrapper!.find('[data-search-results]').exists()).toBe(false)
    expect(wrapper!.text().includes(searchMessages.gl.incomplete)).toBe(incomplete)
    expect(wrapper!.find('[data-search-retry]').exists()).toBe(false)
  })
})

describe('LocationSearch failures', () => {
  it.each([
    [{ kind: 'refused', code: 'busy' }, 'busy'],
    [{ kind: 'refused', code: 'source_unavailable' }, 'source_unavailable'],
    [{ kind: 'failed', cause: 'unexpected_response' }, 'unexpected_response'],
    [{ kind: 'failed', cause: 'network' }, 'network'],
    [{ kind: 'failed', cause: 'timeout' }, 'timeout'],
  ] as const)('announces %o distinctly and retries the submitted text', async (outcome, key) => {
    mountSearch()
    await search('Pindo')
    await settle(outcome)

    expect(status()).toBe(searchMessages.gl.status[key])
    const retry = wrapper!.find('[data-search-retry]')
    expect(retry.text()).toBe(searchMessages.gl.retry)
    await retry.trigger('click')
    await flushPromises()

    expect(pending.map(({ text }) => text)).toEqual(['Pindo', 'Pindo'])
    expect(status()).toBe(searchMessages.gl.status.loading)
    expect(wrapper!.find('[data-search-retry]').attributes('aria-disabled')).toBe('true')
  })

  it('keeps an activated retry mounted after it succeeds', async () => {
    mountSearch()
    await search('Pindo')
    await settle({ kind: 'failed', cause: 'network' })
    await wrapper!.find('[data-search-retry]').trigger('click')
    await settle(found([NGBE]))

    expect(wrapper!.find('[data-search-retry]').attributes('aria-disabled')).toBe('true')
  })

  it('announces a server refusal of the text as a correction without retry', async () => {
    mountSearch('es')
    await search('Pindo')
    await settle({ kind: 'refused', code: 'invalid_request' })

    expect(status()).toBe(searchMessages.es.status.invalid_request)
    expect(wrapper!.find('[data-search-retry]').exists()).toBe(false)
  })
})

describe('LocationSearch result choice', () => {
  it('chooses one result by keyboard-operable radio without requesting anything', async () => {
    mountSearch()
    await search('Santiago')
    await settle(found([POPULATION, NGBE]))
    const radios = wrapper!.findAll<HTMLInputElement>('[data-search-results] input[type="radio"]')
    expect(new Set(radios.map((radio) => radio.attributes('name'))).size).toBe(1)

    await radios[1]!.setValue(true)

    expect(radios.map((radio) => radio.element.checked)).toEqual([false, true])
    expect(requestGeographicNameSearch).toHaveBeenCalledTimes(1)
    expect(document.activeElement).not.toBe(radios[0]!.element)
  })

  it('clears results, choice and status when the text changes', async () => {
    mountSearch()
    await search('Santiago')
    await settle(found([POPULATION, NGBE]))
    await wrapper!.findAll('[data-search-results] input[type="radio"]')[0]!.setValue(true)

    await wrapper!.find('[data-search-form] input').setValue('Santiag')

    expect(wrapper!.find('[data-search-results]').exists()).toBe(false)
    expect(status()).toBe('')
    expect(requestGeographicNameSearch).toHaveBeenCalledTimes(1)
  })

  it('shows only loading, without the previous list or choice, when the same text is submitted again', async () => {
    mountSearch()
    await search('Santiago')
    await settle(found([POPULATION, NGBE]))
    await wrapper!.findAll('[data-search-results] input[type="radio"]')[1]!.setValue(true)

    await wrapper!.find('[data-search-form] button[type="submit"]').trigger('click')
    await flushPromises()

    expect(pending.map(({ text }) => text)).toEqual(['Santiago', 'Santiago'])
    expect(status()).toBe(searchMessages.gl.status.loading)
    expect(wrapper!.find('[data-search-results]').exists()).toBe(false)
    await settle(found([POPULATION, NGBE]))
    expect(wrapper!.findAll<HTMLInputElement>('[data-search-results] input[type="radio"]').map((radio) => radio.element.checked)).toEqual([false, false])
  })

  it('does not move focus when a search settles', async () => {
    mountSearch()
    await search('Pindo')
    const input = wrapper!.find<HTMLInputElement>('[data-search-form] input').element
    input.focus()
    await settle(found([NGBE]))

    expect(document.activeElement).toBe(input)
  })
})

describe('LocationSearch events for a consumer', () => {
  const invalidations = () => wrapper!.emitted('invalidate')?.length ?? 0

  it('publishes the exact source and identifier of an admitted choice without requesting anything', async () => {
    mountSearch()
    await search('Santiago')
    await settle(found([POPULATION, NGBE]))

    await wrapper!.findAll('[data-search-results] input[type="radio"]')[1]!.setValue(true)

    expect(wrapper!.emitted('choose')).toEqual([[{ source: 'ngbe', id: '000123' }]])
    expect(requestGeographicNameSearch).toHaveBeenCalledTimes(1)
  })

  it('publishes nothing when a search settles', async () => {
    mountSearch()
    await search('Santiago')
    const before = invalidations()
    await settle(found([POPULATION, NGBE]))

    expect(wrapper!.emitted('choose')).toBeUndefined()
    expect(invalidations()).toBe(before)
  })

  it('invalidates synchronously when the text is edited, before any later settlement', async () => {
    mountSearch()
    await search('Santiago')
    await settle(found([POPULATION]))
    const before = invalidations()
    const input = wrapper!.find<HTMLInputElement>('[data-search-form] input').element

    input.value = 'Santiag'
    input.dispatchEvent(new Event('input'))

    expect(invalidations()).toBe(before + 1)
  })

  it.each(['Pindo', ' a '])('invalidates synchronously on every submission, valid or not (%j)', async (text) => {
    mountSearch()
    await wrapper!.find('[data-search-form] input').setValue(text)
    const before = invalidations()

    wrapper!.find<HTMLFormElement>('[data-search-form]').element.requestSubmit()

    expect(invalidations()).toBe(before + 1)
  })

  it('invalidates synchronously when a retry starts, and not when no retry is admitted', async () => {
    mountSearch()
    await search('Pindo')
    await settle({ kind: 'failed', cause: 'network' })
    const retry = wrapper!.find<HTMLButtonElement>('[data-search-retry]').element
    const before = invalidations()

    retry.click()
    expect(invalidations()).toBe(before + 1)
    await flushPromises()
    retry.click()

    expect(invalidations()).toBe(before + 1)
    expect(pending).toHaveLength(2)
  })

  it.each([
    ['locale', { locale: 'es' }],
    ['opened entry', { entry: 1 }],
  ] as const)('invalidates when the %s changes', async (_, props) => {
    mountSearch()
    await search('Santiago')
    await settle(found([POPULATION]))
    const before = invalidations()

    await wrapper!.setProps(props)

    expect(invalidations()).toBe(before + 1)
    expect(wrapper!.find('[data-search-results]').exists()).toBe(false)
  })
})

describe('search messages', () => {
  it('keeps the same keys and placeholders in both locales', () => {
    const shape = (value: unknown): unknown => (typeof value === 'string'
      ? (value.match(/\{\w+\}/g) ?? []).sort()
      : Object.fromEntries(Object.entries(value as object).map(([key, nested]) => [key, shape(nested)])))

    expect(shape(searchMessages.es)).toEqual(shape(searchMessages.gl))
  })
})
