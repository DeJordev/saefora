import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { h } from 'vue'

import DefaultLayout from '../app/layouts/default.vue'

const mainContentId = 'main-content'

afterEach(() => {
  vi.unstubAllGlobals()
})

// The layout relies on Nuxt's auto-imported useRoute, which plain Vitest does
// not inject.
function mountAt(path: string) {
  vi.stubGlobal('useRoute', () => ({ path }))
  return mount(DefaultLayout, {
    slots: { default: () => h('main', { id: mainContentId }, 'Contido') },
  })
}

describe('default layout', () => {
  it.each([
    ['/', 'Saltar ao contido'],
    ['/rutas/fixture/', 'Saltar ao contido'],
    ['/es/', 'Saltar al contenido'],
    ['/es/localizaciones/', 'Saltar al contenido'],
  ])('offers a skip link to the main content first at %s', (path, text) => {
    const wrapper = mountAt(path)
    const links = wrapper.findAll('a')

    expect(links[0]?.attributes('href')).toBe(`#${mainContentId}`)
    expect(links[0]?.text()).toBe(text)
    expect(wrapper.html().indexOf('<a')).toBeLessThan(wrapper.html().indexOf('<main'))
    expect(wrapper.find(`#${mainContentId}`).exists()).toBe(true)
  })
})
