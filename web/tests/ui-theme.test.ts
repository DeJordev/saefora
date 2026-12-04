import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import {
  THEME_STORAGE_KEY,
  applyThemePreference,
  cycleThemePreference,
  readThemePreference,
  themeInitScript,
} from '../app/ui/theme'
import ThemeToggle from '../app/ui/ThemeToggle.vue'

describe('theme preference', () => {
  beforeEach(() => {
    window.localStorage.clear()
    delete document.documentElement.dataset.theme
  })

  afterEach(() => {
    vi.restoreAllMocks()
    window.localStorage.clear()
    delete document.documentElement.dataset.theme
  })

  it('falls back to system when unset or invalid', () => {
    expect(readThemePreference()).toBe('system')

    window.localStorage.setItem(THEME_STORAGE_KEY, 'sepia')
    expect(readThemePreference()).toBe('system')

    window.localStorage.setItem(THEME_STORAGE_KEY, 'dark')
    expect(readThemePreference()).toBe('dark')
  })

  it('applies data-theme and clears storage when returning to system', () => {
    applyThemePreference('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark')

    applyThemePreference('light')
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe('light')

    applyThemePreference('system')
    expect(document.documentElement.dataset.theme).toBeUndefined()
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBeNull()
  })

  it('degrades cleanly in memory when localStorage throws SecurityError', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new DOMException('Blocked', 'SecurityError')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new DOMException('Blocked', 'SecurityError')
    })

    expect(readThemePreference()).toBe('system')
    expect(() => applyThemePreference('dark')).not.toThrow()
    expect(document.documentElement.dataset.theme).toBe('dark')
  })

  it('cycles preferences deterministically and matches inline head init script', () => {
    expect(cycleThemePreference('system')).toBe('light')
    expect(cycleThemePreference('light')).toBe('dark')
    expect(cycleThemePreference('dark')).toBe('system')

    window.localStorage.setItem(THEME_STORAGE_KEY, 'dark')
    new Function(themeInitScript)()
    expect(document.documentElement.dataset.theme).toBe('dark')
  })

  it('toggles theme on click with localized accessible labels', async () => {
    const wrapper = mount(ThemeToggle, { props: { locale: 'gl' } })
    const button = wrapper.get('button')

    expect(button.attributes('data-theme-preference')).toBe('system')
    expect(button.attributes('aria-label')).toContain('segundo o sistema')

    await button.trigger('click')
    expect(button.attributes('data-theme-preference')).toBe('light')
    expect(document.documentElement.dataset.theme).toBe('light')

    await button.trigger('click')
    expect(button.attributes('data-theme-preference')).toBe('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')

    await button.trigger('click')
    expect(button.attributes('data-theme-preference')).toBe('system')
    expect(document.documentElement.dataset.theme).toBeUndefined()
  })

  it('writes only the theme preference key to localStorage and never creates other keys', () => {
    applyThemePreference('light')
    expect(Object.keys(window.localStorage)).toEqual([THEME_STORAGE_KEY])
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe('light')

    applyThemePreference('dark')
    expect(Object.keys(window.localStorage)).toEqual([THEME_STORAGE_KEY])
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark')

    applyThemePreference('system')
    expect(Object.keys(window.localStorage)).toEqual([])
  })
})
