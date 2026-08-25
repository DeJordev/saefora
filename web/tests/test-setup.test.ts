import { describe, expect, it } from 'vitest'

describe('frontend test setup', () => {
  it('provides a DOM for Vue component tests', () => {
    expect(document.createElement('main').tagName).toBe('MAIN')
  })
})
