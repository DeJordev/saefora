import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import UiButton from '../app/ui/UiButton.vue'
import UiCard from '../app/ui/UiCard.vue'
import UiDisclosure from '../app/ui/UiDisclosure.vue'
import UiInput from '../app/ui/UiInput.vue'
import UiSheet from '../app/ui/UiSheet.vue'
import UiStatusBadge from '../app/ui/UiStatusBadge.vue'
import UiTabs from '../app/ui/UiTabs.vue'

const baseCss = readFileSync(resolve(import.meta.dirname, '../app/styles/base.css'), 'utf8')
const componentsCss = readFileSync(resolve(import.meta.dirname, '../app/styles/components.css'), 'utf8')

describe('UiButton', () => {
  it('renders a button with 44px minimum target or an anchor when href is provided', () => {
    const button = mount(UiButton, {
      props: { variant: 'primary' },
      slots: { default: 'Consultar' },
    })
    expect(button.element.tagName).toBe('BUTTON')
    expect(button.classes()).toContain('min-h-11')
    expect(button.text()).toBe('Consultar')

    const link = mount(UiButton, {
      props: { variant: 'secondary', href: '/rutas/' },
      slots: { default: 'Ver rutas' },
    })
    expect(link.element.tagName).toBe('A')
    expect(link.attributes('href')).toBe('/rutas/')

    const disabled = mount(UiButton, {
      props: { disabled: true },
      slots: { default: 'Pendente' },
    })
    expect(disabled.attributes('aria-disabled')).toBe('true')
    expect(disabled.attributes('disabled')).toBeDefined()

    const disabledLink = mount(UiButton, {
      props: { variant: 'secondary', href: '/rutas/', disabled: true },
      slots: { default: 'Ver rutas' },
    })
    expect(disabledLink.element.tagName).toBe('A')
    expect(disabledLink.attributes('href')).toBeUndefined()
    expect(disabledLink.attributes('aria-disabled')).toBe('true')
  })
})

describe('UiCard', () => {
  it('supports semantic tags and dashed incomplete styling', () => {
    const card = mount(UiCard, {
      props: { as: 'article', variant: 'dashed' },
      slots: { default: '<p>Contido</p>' },
    })
    expect(card.element.tagName).toBe('ARTICLE')
    expect(card.classes()).toContain('border-dashed')
    expect(card.text()).toBe('Contido')
  })

  it('separates an optional header from the card body', () => {
    const card = mount(UiCard, {
      props: { as: 'section' },
      slots: { header: '<h2>Título</h2><span>Acción</span>', default: '<p>Corpo</p>' },
    })
    const header = card.get('[data-card-header]')

    expect(header.text()).toBe('TítuloAcción')
    expect(header.classes()).not.toContain('mb-4')
    expect(header.element.nextElementSibling?.textContent).toBe('Corpo')
    expect(mount(UiCard, { slots: { default: '<p>Corpo</p>' } }).find('[data-card-header]').exists()).toBe(false)
    expect(componentsCss).toMatch(/\.ui-card\s*\{[^}]*display:\s*flex;[^}]*flex-direction:\s*column;[^}]*gap:\s*var\(--space-m\);/s)
  })
})

describe('UiStatusBadge', () => {
  it.each([
    ['favorable', 'Favorable', 'circle'],
    ['mixed', 'Mixta', 'diamond'],
    ['unfavorable', 'Desfavorable', 'crossed-square'],
    ['incomplete', 'Valoración incompleta', 'dashed-outline'],
  ] as const)('pairs %s colour and text with the %s geometric shape', (tone, label, shape) => {
    const wrapper = mount(UiStatusBadge, { props: { tone, label } })
    expect(wrapper.text()).toBe(label)
    expect(wrapper.get('svg').attributes('data-shape')).toBe(shape)
    expect(wrapper.attributes('data-tone')).toBe(tone)
  })

  it('omits geometric evaluation shapes for neutral metadata badges', () => {
    const wrapper = mount(UiStatusBadge, { props: { tone: 'neutral', label: 'WRF 1 km' } })
    expect(wrapper.text()).toBe('WRF 1 km')
    expect(wrapper.find('svg').exists()).toBe(false)
  })
})

describe('UiInput', () => {
  it('emits updated values and surfaces invalid state accessibly', async () => {
    const wrapper = mount(UiInput, {
      props: { modelValue: '42.8', tabular: true, invalid: true },
    })
    const input = wrapper.get('input')
    expect(input.attributes('aria-invalid')).toBe('true')
    expect(input.classes()).toContain('tabular-nums')

    await input.setValue('42.9')
    expect(wrapper.emitted('update:modelValue')).toEqual([['42.9']])
  })
})

describe('UiTabs', () => {
  it('selects the initial tab and switches panels on click', async () => {
    const wrapper = mount(UiTabs, {
      props: {
        ariaLabel: 'Días dispoñibles',
        items: [
          { value: 'day1', label: 'Xov 04', badge: '5' },
          { value: 'day2', label: 'Ven 05', badge: '3' },
        ],
      },
      slots: {
        day1: '<p>Xanelas do xoves</p>',
        day2: '<p>Xanelas do venres</p>',
      },
    })

    const triggers = wrapper.findAll('[role="tab"]')
    expect(triggers).toHaveLength(2)
    expect(triggers[0]?.attributes('data-state')).toBe('active')
    expect(wrapper.text()).toContain('Xanelas do xoves')

    await triggers[1]!.trigger('mousedown', { button: 0 })
    expect(wrapper.emitted('update:modelValue')).toEqual([['day2']])
    expect(triggers[1]?.attributes('data-state')).toBe('active')
    expect(wrapper.text()).toContain('Xanelas do venres')

    await triggers[0]!.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('update:modelValue')).toEqual([['day2'], ['day1']])
    expect(triggers[0]?.attributes('data-state')).toBe('active')
  })
})

describe('UiDisclosure', () => {
  it('uses native details/summary semantics and spaces multiple body children with flex gap', () => {
    const wrapper = mount(UiDisclosure, {
      props: { summary: 'Ver condicións', open: true },
      slots: { default: '<p class="m-0">Precipitación: 0 mm</p><p class="m-0">Vento: 10 km/h</p>' },
    })
    const details = wrapper.get('details')
    const body = details.get('div')
    expect(details.attributes('open')).toBeDefined()
    expect(wrapper.get('summary').text()).toBe('Ver condicións')
    expect(body.classes()).toEqual(expect.arrayContaining(['flex', 'flex-col', 'gap-3']))
    expect(wrapper.text()).toContain('Precipitación: 0 mm')
  })
})

describe('foundation CSS layers (WP-21)', () => {
  it('lets .fact-list fill its container width instead of clipping at --measure', () => {
    const factListBlock = componentsCss.match(/\.fact-list\s*\{[^}]*\}/s)?.[0] ?? ''
    expect(factListBlock).toContain('display: grid')
    expect(factListBlock).not.toContain('var(--measure)')
  })

  it('scopes heading text-wrap: balance to .editorial and unifies base form controls on design tokens', () => {
    const globalHeadingBlock = baseCss.match(/h1,\s*h2,\s*h3,\s*h4\s*\{[^}]*\}/s)?.[0] ?? ''
    expect(globalHeadingBlock).not.toContain('text-wrap: balance')
    expect(baseCss).toMatch(/\.editorial\s+:where\(h1,\s*h2,\s*h3,\s*h4\)\s*\{[^}]*text-wrap:\s*balance;/s)
    expect(baseCss).toContain('accent-color: var(--color-primary);')
    expect(baseCss).not.toContain('border-radius: 0.25rem;')
    expect(baseCss).not.toContain('solid var(--color-ink);')
    expect(baseCss).toContain('solid var(--color-border-strong);')
    expect(baseCss).toContain(':user-invalid')
    expect(baseCss).toContain('min-block-size: var(--target-min);')
  })
})

describe('UiSheet', () => {
  it('opens and closes an accessible drawer dialog', async () => {
    const wrapper = mount(UiSheet, {
      attachTo: document.body,
      props: {
        title: 'Menú',
        description: 'Navegación principal',
        locale: 'gl',
        disablePortal: true,
      },
      slots: {
        trigger: '<button type="button">Abrir menú</button>',
        default: '<a href="/rutas/">Rutas</a>',
      },
    })

    try {
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      await wrapper.get('button').trigger('click')

      const dialog = wrapper.get('[role="dialog"]')
      expect(dialog.text()).toContain('Menú')
      expect(dialog.text()).toContain('Navegación principal')
      expect(dialog.text()).toContain('Rutas')

      await dialog.get('button[aria-label="Pechar"]').trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)

      await wrapper.get('button').trigger('click')
      const reopened = wrapper.get('[role="dialog"]')
      await reopened.trigger('keydown', { key: 'Escape' })
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
    }
  })
})
