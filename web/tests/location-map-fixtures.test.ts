// @vitest-environment node
import type { BrowserContext } from '@playwright/test'
import { describe, expect, it } from 'vitest'

import { defaultStyleURL, serveLocationCartography } from './support/location-map-fixtures'

const origin = 'http://127.0.0.1:4173'

type Fulfilment = { status: number, contentType?: string, body: string }
type FakeRoute = {
  request: () => { url: () => string, method: () => string }
  fulfill: (response: Fulfilment) => Promise<void>
  abort: (reason: string) => Promise<void>
}

// Captures the single route the cartography installs, without a browser. The
// real Chromium proof verifies that MapLibre accepts the answers.
async function served(styleURL?: string) {
  const state = {
    matches: undefined as unknown as (url: URL) => boolean,
    handle: undefined as unknown as (route: FakeRoute) => Promise<void>,
  }
  const context = {
    route: async (matches: (url: URL) => boolean, handle: (route: FakeRoute) => Promise<void>) => {
      Object.assign(state, { matches, handle })
    },
  } as unknown as BrowserContext
  const cartography = await serveLocationCartography(context, origin, styleURL)

  async function ask(url: string, method = 'GET') {
    const outcome = { fulfilled: [] as Fulfilment[], aborted: [] as string[] }
    await state.handle({
      request: () => ({ url: () => url, method: () => method }),
      fulfill: async (response) => { outcome.fulfilled.push(response) },
      abort: async (reason) => { outcome.aborted.push(reason) },
    })
    return outcome
  }
  return { cartography, ask, matches: (url: string) => state.matches(new URL(url)) }
}

describe('location cartography', () => {
  it('answers the configured style with a style that requests nothing further', async () => {
    const { cartography, ask } = await served()

    const { fulfilled, aborted } = await ask(defaultStyleURL)

    expect(aborted).toEqual([])
    expect(fulfilled).toHaveLength(1)
    expect(fulfilled[0]).toMatchObject({ status: 200, contentType: 'application/json' })
    const style = JSON.parse(fulfilled[0]!.body)
    expect(style).toMatchObject({ version: 8, sources: {} })
    expect(style.layers.map((layer: { type: string }) => layer.type)).toEqual(['background'])
    expect(style).not.toHaveProperty('glyphs')
    expect(style).not.toHaveProperty('sprite')
    expect(cartography.styleRequests).toEqual([defaultStyleURL])
    expect(cartography.foreign).toEqual([])
  })

  it('answers 500 for the style only while its failure is requested', async () => {
    const { cartography, ask } = await served()

    cartography.failStyle = true
    const failed = await ask(defaultStyleURL)
    cartography.failStyle = false
    const recovered = await ask(defaultStyleURL)

    expect(failed.fulfilled).toEqual([{ status: 500, body: '' }])
    expect(recovered.fulfilled[0]).toMatchObject({ status: 200 })
    expect(cartography.styleRequests).toEqual([defaultStyleURL, defaultStyleURL])
  })

  it.each([
    ['another host', 'GET', 'https://example.org/style.json'],
    ['another resource of the style host', 'GET', new URL('/1.0.0/mapabase/8/120/94.pbf', defaultStyleURL).href],
    ['the style with a query', 'GET', `${defaultStyleURL}?key=1`],
    ['another method on the style', 'POST', defaultStyleURL],
    ['an API request that left the site', 'POST', 'https://example.org/api/v1/location-evaluations'],
  ])('aborts and records %s without forwarding it', async (_, method, url) => {
    const { cartography, ask } = await served()

    const { fulfilled, aborted } = await ask(url, method)

    expect(fulfilled).toEqual([])
    expect(aborted).toEqual(['blockedbyclient'])
    expect(cartography.foreign).toEqual([`${method} ${url}`])
    expect(cartography.styleRequests).toEqual([])
  })

  it('answers only an explicitly configured style URL', async () => {
    const configured = 'https://tiles.example.test/background.json'
    const { cartography, ask } = await served(configured)

    expect((await ask(configured)).fulfilled[0]).toMatchObject({ status: 200 })
    expect((await ask(defaultStyleURL)).aborted).toEqual(['blockedbyclient'])
    expect(cartography.styleURL).toBe(configured)
    expect(cartography.foreign).toEqual([`GET ${defaultStyleURL}`])
  })

  it('intercepts every HTTP request that leaves the site and nothing else', async () => {
    const { matches } = await served()

    expect(matches(defaultStyleURL)).toBe(true)
    expect(matches('http://127.0.0.1:9/elsewhere')).toBe(true)
    expect(matches(`${origin}/localizacions/`)).toBe(false)
    expect(matches(`${origin}/api/v1/location-evaluations`)).toBe(false)
    expect(matches('blob:http://127.0.0.1:4173/2f6c1d0a')).toBe(false)
    expect(matches('data:application/json,{}')).toBe(false)
  })

  it('keeps the records of each installation apart', async () => {
    const first = await served()
    const second = await served()

    first.cartography.failStyle = true
    await first.ask('https://example.org/')
    await second.ask(defaultStyleURL)

    expect(second.cartography).toMatchObject({ failStyle: false, foreign: [], styleRequests: [defaultStyleURL] })
    expect(first.cartography.styleRequests).toEqual([])
  })
})
