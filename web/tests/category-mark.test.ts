import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import CategoryMark from '../app/hikingevaluation/CategoryMark.vue'
import type { WindowCategory } from '../generated/types.gen'

describe('CategoryMark', () => {
  it.each<[WindowCategory, string]>([
    ['favorable', 'circle'],
    ['mixed', 'diamond'],
    ['unfavorable', 'crossed-square'],
    ['incomplete', 'dashed-outline'],
  ])('pairs the %s label with its own %s shape', (category, shape) => {
    const wrapper = mount(CategoryMark, { props: { category, label: `Label of ${category}` } })

    expect(wrapper.get('strong').text()).toBe(`Label of ${category}`)
    expect(wrapper.get('svg').attributes()).toMatchObject({ 'aria-hidden': 'true', 'focusable': 'false' })
    expect(wrapper.get('svg').attributes('data-shape')).toBe(shape)
  })

  it('gives every category a distinct drawing', () => {
    const drawings = (['favorable', 'mixed', 'unfavorable', 'incomplete'] as const)
      .map((category) => mount(CategoryMark, { props: { category, label: category } }).get('svg').html())

    expect(new Set(drawings).size).toBe(4)
  })

  it('leaves the accessible text to the label alone', () => {
    const wrapper = mount(CategoryMark, { props: { category: 'mixed', label: 'Mixta' } })

    expect(wrapper.text()).toBe('Mixta')
  })
})
