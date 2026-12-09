import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'

import UiCombobox, { type UiComboboxOption } from '../app/ui/UiCombobox.vue'

const options: readonly UiComboboxOption[] = [
  { value: '10157', label: 'Santiago-EOAS' },
  { value: '10045', label: 'Lugo-Campus' },
  { value: '10124', label: 'Vigo-Campus' },
]

const mounted: ReturnType<typeof mount>[] = []

function mountCombobox(props: Record<string, unknown> = {}) {
  const wrapper = mount(UiCombobox, {
    props: { id: 'station', options, locale: 'gl', ...props },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  return wrapper
}

function visibleLabels(wrapper: ReturnType<typeof mount>): string[] {
  // Reka also gives the empty-state message role="option"; real items carry aria-selected.
  return wrapper.findAll('[role="option"][aria-selected]').map(option => option.text())
}

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
})

describe('UiCombobox', () => {
  it('exposes a labelled combobox input with a 44 px target and the current label', () => {
    const wrapper = mountCombobox({ modelValue: '10045' })
    const input = wrapper.get('input')

    expect(input.attributes('id')).toBe('station')
    expect(input.attributes('role')).toBe('combobox')
    expect(input.classes()).toContain('min-h-11')
    expect((input.element as HTMLInputElement).value).toBe('Lugo-Campus')
    expect(wrapper.get('button').attributes('aria-label')).toBe('Mostrar opcións')
    expect(wrapper.get('button').classes()).toContain('min-w-11')
  })

  it('filters options while typing and shows a localized empty state', async () => {
    const wrapper = mountCombobox()
    const input = wrapper.get('input')

    await input.setValue('campus')
    await flushPromises()
    expect(visibleLabels(wrapper)).toEqual(['Lugo-Campus', 'Vigo-Campus'])

    await input.setValue('ourense')
    await flushPromises()
    expect(visibleLabels(wrapper)).toEqual([])
    expect(wrapper.text()).toContain('Sen resultados')
  })

  it('selects the highlighted option with arrow keys and Enter', async () => {
    const wrapper = mountCombobox()
    const input = wrapper.get('input')

    await input.setValue('campus')
    await flushPromises()
    await input.trigger('keydown', { key: 'ArrowDown' })
    await input.trigger('keydown', { key: 'Enter' })
    await flushPromises()

    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['10124'])
    expect(input.attributes('aria-expanded')).toBe('false')
  })

  it('closes the list with Escape without changing the value', async () => {
    const wrapper = mountCombobox({ modelValue: '10157' })
    const input = wrapper.get('input')

    await input.setValue('lugo')
    await flushPromises()
    expect(input.attributes('aria-expanded')).toBe('true')

    await input.trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(input.attributes('aria-expanded')).toBe('false')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it('uses Spanish control labels for the Spanish locale', async () => {
    const wrapper = mountCombobox({ locale: 'es' })
    expect(wrapper.get('button').attributes('aria-label')).toBe('Mostrar opciones')

    await wrapper.get('input').setValue('zzz')
    await flushPromises()
    expect(wrapper.text()).toContain('Sin resultados')
  })
})
