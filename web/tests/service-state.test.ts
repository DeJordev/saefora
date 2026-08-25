import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import ServiceState from '../app/components/ServiceState.vue'
import { getReadiness } from '../generated'
import type { GetReadinessError } from '../generated/types.gen'

vi.mock('../generated', () => ({
  getReadiness: vi.fn(),
}))

const mockedGetReadiness = vi.mocked(getReadiness)

describe('ServiceState', () => {
  beforeEach(() => {
    mockedGetReadiness.mockReset()
  })

  it.each([
    ['gl', 'Comprobando a dispoñibilidade do servizo.', 'O servizo está dispoñible.'],
    ['es', 'Comprobando la disponibilidad del servicio.', 'El servicio está disponible.'],
  ] as const)('shows %s loading before one generated request resolves ready', async (locale, loading, available) => {
    let resolveReadiness: (result: { data: { status: 'ready' }; error: undefined }) => void
    const readiness = new Promise<{ data: { status: 'ready' }; error: undefined }>((resolve) => {
      resolveReadiness = resolve
    })
    mockedGetReadiness.mockReturnValue(readiness)

    const wrapper = mount(ServiceState, { props: { locale } })

    expect(wrapper.get('[role="status"]').text()).toBe(loading)
    expect(mockedGetReadiness).toHaveBeenCalledTimes(1)

    resolveReadiness!({ data: { status: 'ready' }, error: undefined })
    await flushPromises()

    expect(wrapper.text()).toContain(available)
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
  })

  it.each([
    ['gl', 'O servizo non está dispoñible neste momento.'],
    ['es', 'El servicio no está disponible en este momento.'],
  ] as const)('shows %s safe unavailable state for every non-ready result', async (locale, unavailable) => {
    const generatedErrors: Array<{ data: undefined; error: GetReadinessError }> = [
      { data: undefined, error: { status: 'unavailable' } },
      { data: undefined, error: { status: 'error' } },
    ]
    const results = [
      ...generatedErrors,
      { data: undefined, error: undefined },
      { data: { status: 'unexpected' }, error: undefined },
    ]

    for (const result of results) {
      mockedGetReadiness.mockResolvedValueOnce(result)

      const wrapper = mount(ServiceState, { props: { locale } })
      await flushPromises()

      expect(wrapper.get('[role="status"]').text()).toBe(unavailable)
      expect(wrapper.text()).not.toContain('unavailable')
    }
  })

  it.each([
    ['gl', 'O servizo non está dispoñible neste momento.'],
    ['es', 'El servicio no está disponible en este momento.'],
  ] as const)('shows %s safe unavailable state when the generated request rejects', async (locale, unavailable) => {
    mockedGetReadiness.mockRejectedValue(new Error('database host secret.example'))

    const wrapper = mount(ServiceState, { props: { locale } })
    await flushPromises()

    expect(wrapper.get('[role="status"]').text()).toBe(unavailable)
    expect(wrapper.text()).not.toContain('secret.example')
  })
})
