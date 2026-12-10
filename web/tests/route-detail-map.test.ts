import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp, nextTick } from 'vue'
import { renderToString } from 'vue/server-renderer'

import RouteDetailMap from '../app/routeexperience/RouteDetailMap.vue'
import { ROUTE_MAP_READY_TIMEOUT_MS } from '../app/routeexperience/route-map'
import { messages, type Locale } from '../app/i18n/messages'
import { deferredLibrary, flush, render, type FakeMapLibrary } from './support/fake-map-library'

const ROUTE_ID = '0b5c3f2e-6a1d-4c8e-9f7a-2d4b6e8a0c11'
const OTHER_ID = '7e9d1c3b-5a2f-4e6d-8c0b-1a3f5e7d9b22'
const TOKEN = 'A'.repeat(42) + '_'
const OTHER_TOKEN = 'B'.repeat(42) + '-'
const STYLE_URL = 'https://tiles.example/style.json'
const TRACK = { type: 'LineString', coordinates: [[-8.21, 42.69], [-8.2, 42.7], [-8.25, 42.72]] }

type Props = {
  locale: Locale
  routeId: string
  publicationToken: string
  track: unknown
  styleUrl: string
  loadLibrary: FakeMapLibrary['load']
}

let wrapper: VueWrapper | undefined
let harness: FakeMapLibrary

beforeEach(() => {
  harness = deferredLibrary()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
  vi.useRealTimers()
})

function mountMap(overrides: Partial<Props> = {}) {
  const props: Props = {
    locale: 'gl',
    routeId: ROUTE_ID,
    publicationToken: TOKEN,
    track: TRACK,
    styleUrl: STYLE_URL,
    loadLibrary: harness.load,
    ...overrides,
  }
  wrapper = mount(RouteDetailMap, { props, attachTo: document.body })
  return wrapper
}

function control(map: VueWrapper) {
  return map.get<HTMLButtonElement>('button[data-map-control]')
}

function status(map: VueWrapper) {
  return map.get('[role="status"]').text()
}

function container(map: VueWrapper) {
  return map.find('[data-map-canvas]')
}

/** Lets the map opened on mount reach its container. */
async function opened() {
  await nextTick()
  await nextTick()
}

async function failOpen(map: VueWrapper) {
  await opened()
  await harness.reject()
  await nextTick()
  return map
}

describe('RouteDetailMap generated HTML', () => {
  it.each<Locale>(['gl', 'es'])('explains the external cartography and reserves the map without loading it (%s)', async (locale) => {
    const text = messages[locale].routeMap
    const html = await renderToString(createSSRApp(RouteDetailMap, {
      locale, routeId: ROUTE_ID, publicationToken: TOKEN, track: TRACK, styleUrl: STYLE_URL, loadLibrary: harness.load,
    }))
    expect(html).toContain(text.notice)
    expect(html).toContain(`<noscript>${text.noScript}</noscript>`)
    expect(html).toContain('data-map-canvas')
    expect(html).not.toContain('data-map-control')
    expect(html).not.toContain(text.loading)
    expect(harness.load).not.toHaveBeenCalled()
  })
})

describe('RouteDetailMap automatic loading', () => {
  it.each<Locale>(['gl', 'es'])('names the block and starts one attempt on mount without a control (%s)', async (locale) => {
    const text = messages[locale].routeMap
    const map = mountMap({ locale })
    expect(map.get('h2').text()).toBe(text.title)
    expect(map.get('section').attributes('aria-labelledby')).toBe(map.get('h2').attributes('id'))
    expect(map.text()).toContain(text.notice)
    await opened()
    expect(harness.load).toHaveBeenCalledTimes(1)
    expect(map.find('[data-map-control]').exists()).toBe(false)
    expect(status(map)).toBe(text.loading)
    expect(container(map).exists()).toBe(true)
    await harness.resolve()
    render(harness.maps[0]!)
    await nextTick()
    expect(status(map)).toBe(text.ready)
  })

  it.each<Locale>(['gl', 'es'])('credits the IGN in HTML with links to the licence and data policy (%s)', (locale) => {
    const text = messages[locale].routeMap
    const credit = mountMap({ locale }).get('[data-map-credit]')
    expect(credit.text()).toContain('© Instituto Geográfico Nacional')
    expect(credit.text()).toContain('CC BY 4.0')
    const links = credit.findAll('a').map((link) => [link.text(), link.attributes('href')])
    expect(links).toEqual([
      ['scne.es', 'https://www.scne.es/'],
      [text.dataPolicy, 'https://www.ign.es/web/ign/portal/politica-datos'],
    ])
  })

  it.each<Locale>(['gl', 'es'])('states the map is unavailable for a malformed track and loads nothing (%s)', async (locale) => {
    const map = mountMap({ locale, track: { type: 'LineString', coordinates: [[-8.2, 42.7]] } })
    await opened()
    expect(map.text()).toContain(messages[locale].routeMap.unavailable)
    expect(map.find('button').exists()).toBe(false)
    expect(container(map).exists()).toBe(false)
    expect(harness.load).not.toHaveBeenCalled()
  })

  it.each<Locale>(['gl', 'es'])('creates the map in its container from the configured style with localized controls (%s)', async (locale) => {
    const map = mountMap({ locale })
    await opened()
    await harness.resolve()
    const options = harness.maps[0]!.options
    expect(options.container).toBe(container(map).element)
    expect(options.style).toBe(STYLE_URL)
    expect(options.locale).toEqual(messages[locale].routeMap.controls)
  })

  it('draws the recognized track and announces ready without moving focus', async () => {
    const outside = document.createElement('button')
    document.body.append(outside)
    outside.focus()
    const map = mountMap()
    await opened()
    await harness.resolve()
    render(harness.maps[0]!)
    await nextTick()
    const source = harness.maps[0]!.sources[0]!.source as { data: { geometry: { coordinates: unknown } } }
    expect(source.data.geometry.coordinates).toEqual(TRACK.coordinates)
    expect(status(map)).toBe(messages.gl.routeMap.ready)
    expect(document.activeElement).toBe(outside)
    expect(harness.load).toHaveBeenCalledTimes(1)
  })
})

describe('RouteDetailMap failure and retry', () => {
  it.each<Locale>(['gl', 'es'])('offers a retry with safe text when the map fails, without taking focus (%s)', async (locale) => {
    const map = mountMap({ locale })
    await opened()
    await harness.resolve()
    harness.maps[0]!.emit('error', { error: new Error('https://tiles.example/secret.pbf 500') })
    await nextTick()
    expect(status(map)).toBe(messages[locale].routeMap.failed)
    expect(map.text()).not.toContain('tiles.example')
    expect(control(map).text()).toBe(messages[locale].routeMap.retry)
    expect(control(map).attributes('aria-disabled')).toBeUndefined()
    expect(document.activeElement).toBe(document.body)
    expect(container(map).exists()).toBe(false)
  })

  it('fails when the library cannot be imported', async () => {
    const map = await failOpen(mountMap())
    expect(status(map)).toBe(messages.gl.routeMap.failed)
  })

  it('fails after the readiness bound without retrying on its own', async () => {
    vi.useFakeTimers()
    const map = mountMap()
    await opened()
    vi.advanceTimersByTime(ROUTE_MAP_READY_TIMEOUT_MS)
    await nextTick()
    expect(status(map)).toBe(messages.gl.routeMap.failed)
    vi.advanceTimersByTime(ROUTE_MAP_READY_TIMEOUT_MS * 4)
    expect(harness.load).toHaveBeenCalledTimes(1)
  })

  it('retries with a new map after the failed one was removed, keeping the focused control', async () => {
    const map = mountMap()
    await opened()
    await harness.resolve()
    harness.maps[0]!.emit('webglcontextlost')
    await nextTick()
    control(map).element.focus()
    await control(map).trigger('click')
    await nextTick()
    await control(map).trigger('click')
    await nextTick()
    expect(harness.maps[0]!.removals).toBe(1)
    expect(harness.load).toHaveBeenCalledTimes(2)
    expect(status(map)).toBe(messages.gl.routeMap.loading)
    expect(document.activeElement).toBe(control(map).element)
    expect(control(map).attributes('aria-disabled')).toBe('true')
    await harness.resolve()
    render(harness.maps[1]!)
    await nextTick()
    expect(status(map)).toBe(messages.gl.routeMap.ready)
    expect(control(map).text()).toBe(messages.gl.routeMap.retry)
  })

  it('moves focus to the retry control when a failure removes a focused map descendant', async () => {
    const map = mountMap()
    await opened()
    await harness.resolve()
    render(harness.maps[0]!)
    await nextTick()
    const zoom = document.createElement('button')
    container(map).element.append(zoom)
    zoom.focus()
    // MapLibre removes its own controls before the failure is reported.
    harness.maps[0]!.remove = () => zoom.remove()
    harness.maps[0]!.emit('error', {})
    await nextTick()
    await nextTick()
    expect(document.activeElement).toBe(control(map).element)
  })

  it('never steals focus from another control on failure', async () => {
    const outside = document.createElement('button')
    document.body.append(outside)
    const map = mountMap()
    await opened()
    outside.focus()
    await failOpen(map)
    expect(document.activeElement).toBe(outside)
  })
})

describe('RouteDetailMap publication ownership', () => {
  async function readyMap(overrides: Partial<Props> = {}) {
    const map = mountMap(overrides)
    await opened()
    await harness.resolve()
    render(harness.maps[0]!)
    await nextTick()
    return map
  }

  /** Focuses a map control that, as in MapLibre, the map's removal takes away. */
  function focusInsideMap(map: VueWrapper) {
    const zoom = document.createElement('button')
    container(map).element.append(zoom)
    zoom.focus()
    harness.maps[0]!.remove = () => zoom.remove()
  }

  it('keeps the map for the same publication token', async () => {
    const map = await readyMap()
    await map.setProps({ track: structuredClone(TRACK) })
    expect(harness.maps[0]!.removals).toBe(0)
    expect(status(map)).toBe(messages.gl.routeMap.ready)
  })

  it.each([
    ['another token', { publicationToken: OTHER_TOKEN }],
    ['another route', { routeId: OTHER_ID, publicationToken: OTHER_TOKEN }],
  ])('removes the map and loads one for the new publication on %s', async (_, change) => {
    const map = await readyMap()
    await map.setProps({ ...change, track: { type: 'LineString', coordinates: [[-8.3, 42.6], [-8.31, 42.61]] } })
    await opened()
    expect(harness.maps[0]!.removals).toBe(1)
    expect(harness.load).toHaveBeenCalledTimes(2)
    expect(status(map)).toBe(messages.gl.routeMap.loading)
    await harness.resolve()
    render(harness.maps[1]!)
    await nextTick()
    const source = harness.maps[1]!.sources[0]!.source as { data: { geometry: { coordinates: unknown } } }
    expect(source.data.geometry.coordinates).toEqual([[-8.3, 42.6], [-8.31, 42.61]])
    expect(harness.maps[1]!.options.container).toBe(container(map).element)
  })

  it('moves focus from a removed map descendant to the block heading on replacement', async () => {
    const map = await readyMap()
    focusInsideMap(map)
    await map.setProps({ publicationToken: OTHER_TOKEN })
    await nextTick()
    expect(document.activeElement).toBe(map.get('h2').element)
  })

  it('keeps focus elsewhere on replacement', async () => {
    const outside = document.createElement('button')
    document.body.append(outside)
    const map = await readyMap()
    outside.focus()
    await map.setProps({ publicationToken: OTHER_TOKEN })
    await nextTick()
    expect(document.activeElement).toBe(outside)
  })

  it('disposes the map on unmount', async () => {
    const map = await readyMap()
    map.unmount()
    wrapper = undefined
    expect(harness.maps[0]!.removals).toBe(1)
  })

  it('creates nothing when an import settles after unmount', async () => {
    const map = mountMap()
    await opened()
    map.unmount()
    wrapper = undefined
    await harness.resolve()
    await flush()
    expect(harness.maps).toHaveLength(0)
  })

  it('reports whether focus is inside the map block', async () => {
    const map = await readyMap()
    const exposed = map.vm as unknown as { containsFocus(): boolean }
    expect(exposed.containsFocus()).toBe(false)
    focusInsideMap(map)
    expect(exposed.containsFocus()).toBe(true)
  })

  it('opens nothing when unmounted before the mount tick settles', async () => {
    const map = mountMap()
    map.unmount()
    wrapper = undefined
    await nextTick()
    expect(harness.load).not.toHaveBeenCalled()
  })
})
