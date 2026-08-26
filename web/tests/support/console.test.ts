import { describe, expect, it } from 'vitest'

import { unexpectedConsoleErrors } from './console'

const readinessURL = 'http://127.0.0.1:41234/api/v1/health/ready'

describe('unexpectedConsoleErrors', () => {
  it('returns every error when the scenario tolerates no resource', () => {
    const errors = [{ text: 'Uncaught TypeError', url: 'http://127.0.0.1:41234/_nuxt/entry.js' }]

    expect(unexpectedConsoleErrors(errors)).toEqual(errors)
  })

  it('drops the error reported for the tolerated resource', () => {
    const errors = [
      { text: 'Failed to load resource: the server responded with a status of 503', url: readinessURL },
    ]

    expect(unexpectedConsoleErrors(errors, readinessURL)).toEqual([])
  })

  it('keeps an error from another resource while tolerating the readiness request', () => {
    const unrelated = { text: 'Uncaught TypeError', url: 'http://127.0.0.1:41234/_nuxt/entry.js' }

    expect(unexpectedConsoleErrors([{ text: 'anything', url: readinessURL }, unrelated], readinessURL)).toEqual([unrelated])
  })

  it('keeps an error that merely mentions the tolerated status but came from another resource', () => {
    const disguised = {
      text: 'Failed to load resource: the server responded with a status of 503',
      url: 'http://127.0.0.1:41234/_nuxt/entry.js',
    }

    expect(unexpectedConsoleErrors([disguised], readinessURL)).toEqual([disguised])
  })
})
