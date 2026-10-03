import { describe, expect, it, vi } from 'vitest'

import { listRoutes } from '../generated'
import { createClient } from '../generated/client'

// Drives the generated listRoutes operation against a captured fetch, so the
// query it puts on the wire is observed without any real network.
async function requestedQuery(maxDurationMinutes: number | undefined): Promise<URLSearchParams> {
  const fetch = vi.fn<typeof globalThis.fetch>(async () => Response.json({ items: [] }))
  const client = createClient({ baseUrl: 'https://api.test', fetch })

  const result = await listRoutes({
    client,
    query: { limit: 20, bbox: [-9.3, 41.8, -6.7, 43.8], maxDurationMinutes },
  })

  expect(result.error).toBeUndefined()
  expect(fetch).toHaveBeenCalledTimes(1)
  const input = fetch.mock.calls[0]![0]
  const url = new URL(input instanceof Request ? input.url : String(input))
  expect(url.pathname).toBe('/api/v1/routes')
  return url.searchParams
}

describe('generated listRoutes client', () => {
  it('sends a present maximum duration as one numeric query value', async () => {
    const query = await requestedQuery(240)

    expect(query.getAll('maxDurationMinutes')).toEqual(['240'])
    expect(query.get('limit')).toBe('20')
    expect(query.get('bbox')).toBe('-9.3,41.8,-6.7,43.8')
  })

  it('omits an absent maximum duration', async () => {
    const query = await requestedQuery(undefined)

    expect(query.has('maxDurationMinutes')).toBe(false)
    expect(query.get('limit')).toBe('20')
  })
})
