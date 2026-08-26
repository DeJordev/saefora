import { describe, expect, it } from 'vitest'

import { unexpectedHTTPResponses } from './network'

describe('unexpectedHTTPResponses', () => {
  it('returns every non-success response when no response is allowed', () => {
    const responses = [{ status: 500, url: 'http://127.0.0.1:41234/_nuxt/entry.js' }]

    expect(unexpectedHTTPResponses(responses)).toEqual(responses)
  })

  it('accepts only the exact contractual response for a resource', () => {
    const readinessResponse = { status: 503, url: 'http://127.0.0.1:41234/api/v1/health/ready' }
    const unexpectedResponse = { status: 404, url: 'http://127.0.0.1:41234/_nuxt/entry.js' }

    expect(unexpectedHTTPResponses([readinessResponse, unexpectedResponse], [readinessResponse])).toEqual([unexpectedResponse])
  })
})
