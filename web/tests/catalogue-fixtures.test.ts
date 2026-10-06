// @vitest-environment node
import { EventEmitter } from 'node:events'

import type { Page } from '@playwright/test'
import { describe, expect, it } from 'vitest'

import { CatalogueFixture } from './support/catalogue-fixtures'

const url = 'http://127.0.0.1/api/v1/routes?limit=20'
const resourceError = 'Failed to load resource: the server responded with a status of 500 (Internal Server Error)'

// Emits the same observations as Page without launching a browser. These tests
// exercise acceptance decisions; real Chromium scenarios verify the event data.
function observedPage() {
  const events = new EventEmitter()
  return { events, page: events as unknown as Page }
}

function consoleError(events: EventEmitter, text: string, location = url) {
  events.emit('console', { type: () => 'error', text: () => text, location: () => ({ url: location }) })
}

function failedResponse(events: EventEmitter) {
  events.emit('response', { status: () => 500, url: () => url })
}

const induced = { responses: [{ status: 500, url }] }

describe('catalogue console acceptance', () => {
  it('accepts the resource diagnostic of an explicitly induced HTTP failure', () => {
    const { events, page } = observedPage()
    const fixture = new CatalogueFixture(page)
    failedResponse(events)
    consoleError(events, resourceError)
    expect(() => fixture.expectClean(induced)).not.toThrow()
  })

  it('rejects an unrelated console error even at the induced resource URL', () => {
    const { events, page } = observedPage()
    const fixture = new CatalogueFixture(page)
    failedResponse(events)
    consoleError(events, resourceError)
    consoleError(events, 'Unexpected application failure')
    expect(() => fixture.expectClean(induced)).toThrow(/console errors/)
  })

  it('rejects a resource diagnostic with a different status or URL', () => {
    for (const [text, location] of [[resourceError.replace('500', '404'), url], [resourceError, `${url}&cursor=other`]]) {
      const { events, page } = observedPage()
      const fixture = new CatalogueFixture(page)
      failedResponse(events)
      consoleError(events, text!, location)
      expect(() => fixture.expectClean(induced)).toThrow(/console errors/)
    }
  })
})

describe('catalogue teardown acceptance', () => {
  it('rejects errors emitted after the last explicit observation check', async () => {
    const { events, page } = observedPage()
    page.unrouteAll = async () => {}
    const fixture = new CatalogueFixture(page)
    fixture.expectClean()
    events.emit('pageerror', new Error('Late application failure'))
    await expect(fixture.dispose()).rejects.toThrow(/page errors/)
  })

  it('waits for a held handler and rejects its failure during cleanup', async () => {
    const { page } = observedPage()
    let answer!: (route: unknown) => Promise<void>
    page.route = async (_url, handler) => { answer = handler as typeof answer }
    page.unrouteAll = async () => {}
    const fixture = new CatalogueFixture(page)
    await fixture.install()
    const hold = fixture.hold()
    fixture.answerList({ query: { limit: '20' }, body: { items: [] }, hold })
    const pending = answer({
      request: () => ({ url: () => url }),
      fulfill: async () => { throw new Error('Late handler failure') },
    })
    fixture.expectClean()
    await expect(fixture.dispose()).rejects.toThrow(/list route handler errors/)
    await pending
  })

  it('removes routes even when a pending handler rejects', async () => {
    const { page } = observedPage()
    let answer!: (route: unknown) => Promise<void>
    let removed = false
    page.route = async (_url, handler) => { answer = handler as typeof answer }
    page.unrouteAll = async () => { removed = true }
    const fixture = new CatalogueFixture(page)
    await fixture.install()
    const pending = answer({
      request: () => ({ url: () => url }),
      abort: async () => { throw new Error('Route abort failed') },
    })
    void pending.catch(() => {}) // dispose owns and reports this rejection.
    await expect(fixture.dispose()).rejects.toThrow('Route abort failed')
    expect(removed, 'routes removed after failed handler').toBe(true)
  })

  it('preserves the precise induced failure tolerance at cleanup', async () => {
    const { events, page } = observedPage()
    page.unrouteAll = async () => {}
    const fixture = new CatalogueFixture(page)
    failedResponse(events)
    consoleError(events, resourceError)
    fixture.expectClean(induced)
    await expect(fixture.dispose()).resolves.toBeUndefined()
  })
})

describe('catalogue per-route request boundary', () => {
  it.each(['/api/v1/routes/owned-route', '/api/v1/routes/owned-route/evaluation'])('rejects a successful request to %s', (path) => {
    const { events, page } = observedPage()
    const fixture = new CatalogueFixture(page)
    const target = new URL(path, url).toString()
    events.emit('request', { url: () => target })
    events.emit('response', { status: () => 200, url: () => target })
    expect(() => fixture.expectClean()).toThrow(/per-route requests/)
  })

  it('allows the list and ordinary catalogue assets', () => {
    const { events, page } = observedPage()
    const fixture = new CatalogueFixture(page)
    for (const path of ['/api/v1/routes?limit=20', '/rutas/', '/_nuxt/catalogue.js']) {
      events.emit('request', { url: () => new URL(path, url).toString() })
    }
    expect(() => fixture.expectClean()).not.toThrow()
  })
})
