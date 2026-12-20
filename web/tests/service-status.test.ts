import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'

import SpanishPage from '../app/pages/es/estado-del-servicio/index.vue'
import GalicianPage from '../app/pages/estado-do-servizo/index.vue'

const { getReadiness, getForecastStatus } = vi.hoisted(() => ({
  getReadiness: vi.fn(),
  getForecastStatus: vi.fn(),
}))
vi.mock('../generated', () => ({ getReadiness, getForecastStatus }))

beforeEach(() => {
  vi.stubGlobal('useHead', vi.fn())
  getReadiness.mockReset()
  getForecastStatus.mockReset()
})

afterEach(() => vi.unstubAllGlobals())

const badgesOf = (view: ReturnType<typeof mount>) => view.findAll('[data-tone]').map(badge => [badge.attributes('data-tone'), badge.text()])

describe('service status', () => {
  it.each([
    { locale: 'gl', page: GalicianPage, title: 'Estado do servizo', path: '/estado-do-servizo/', alternate: '/es/estado-del-servicio/', awaiting: 'Pendente de comprobar.', badge: 'Pendente' },
    { locale: 'es', page: SpanishPage, title: 'Estado del servicio', path: '/es/estado-del-servicio/', alternate: '/estado-do-servizo/', awaiting: 'Pendiente de comprobar.', badge: 'Pendiente' },
  ])('prerenders both readings as unchecked in $locale', async ({ locale, page, title, path, alternate, awaiting, badge }) => {
    const html = await renderToString(createSSRApp(page))
    const document = new DOMParser().parseFromString(html, 'text/html')
    expect(document.querySelector('h1')?.textContent).toBe(title)
    // The language switch lives in the site header (tests/language-switch.test.ts).
    expect(document.querySelector('a[hreflang]')).toBeNull()
    expect(useHead).toHaveBeenCalledWith(expect.objectContaining({
      htmlAttrs: { lang: locale },
      link: expect.arrayContaining([
        { rel: 'canonical', href: `https://saefora.com${path}` },
        { rel: 'alternate', hreflang: locale === 'gl' ? 'es' : 'gl', href: `https://saefora.com${alternate}` },
      ]),
    }))
    expect([...document.querySelectorAll('[role="status"]')].map(element => element.textContent?.trim())).toEqual([awaiting, awaiting])
    expect([...document.querySelectorAll('[data-tone]')].map(element => [element.getAttribute('data-tone'), element.textContent?.trim()])).toEqual([
      ['neutral', badge],
      ['neutral', badge],
    ])
    expect(document.querySelector('time')).toBeNull()
    expect(getReadiness).not.toHaveBeenCalled()
    expect(getForecastStatus).not.toHaveBeenCalled()
    expect(html).not.toMatch(/\bspace-y-/)
  })

  it('displays the stale model time even while readiness is pending and after a 503', async () => {
    let finishReadiness: (value: object) => void = () => {}
    getReadiness.mockReturnValue(new Promise(resolve => { finishReadiness = resolve }))
    getForecastStatus.mockResolvedValue({
      data: { promotedRun: { referenceTime: '2026-11-29T23:59:59Z', stale: true } },
    })
    const view = mount(GalicianPage)
    await flushPromises()
    expect(view.get('#api-status').text()).toBe('Pendente de comprobar.')
    expect(view.get('time').attributes('datetime')).toBe('2026-11-29T23:59:59Z')
    expect(view.get('#forecast-status').text()).toContain('Leva máis de 36 horas sen actualizarse.')
    expect(badgesOf(view)).toEqual([['neutral', 'Pendente'], ['warning', 'Sen actualizar']])
    finishReadiness({ response: { status: 503 } })
    await flushPromises()
    expect(view.get('#api-status').text()).toBe('A API non está dispoñible agora mesmo.')
    expect(view.get('#forecast-status').text()).toContain('Leva máis de 36 horas sen actualizarse.')
    expect(badgesOf(view)).toEqual([['unfavorable', 'Non dispoñible'], ['warning', 'Sen actualizar']])
    view.unmount()
  })

  it('announces archive absence independently of a readiness network failure', async () => {
    getReadiness.mockRejectedValue(new Error('offline'))
    getForecastStatus.mockResolvedValue({ data: { promotedRun: null } })
    const view = mount(SpanishPage)
    await flushPromises()
    expect(view.get('#api-status').text()).toBe('No se pudo comprobar si la API está disponible.')
    expect(view.get('#forecast-status').text()).toBe('Todavía no hay ninguna predicción cargada.')
    expect(badgesOf(view)).toEqual([['incomplete', 'Sin confirmar'], ['neutral', 'Sin predicción']])
    expect(view.find('time').exists()).toBe(false)
    view.unmount()
  })

  it.each([{ response: { status: 500 } }, { data: {} }])('keeps API readiness when the forecast could not be verified', async (forecast) => {
    getReadiness.mockResolvedValue({ data: { status: 'ready' } })
    getForecastStatus.mockResolvedValue(forecast)
    const view = mount(SpanishPage)
    await flushPromises()
    expect(view.get('#api-status').text()).toBe('La API está disponible.')
    expect(view.get('#forecast-status').text()).toBe('No se pudo comprobar la última predicción disponible.')
    expect(badgesOf(view)).toEqual([['favorable', 'Disponible'], ['incomplete', 'Sin confirmar']])
    expect(view.find('time').exists()).toBe(false)
    view.unmount()
  })

  it('shows a current run without a stale warning and cancels outstanding requests on unmount', async () => {
    getReadiness.mockReturnValue(new Promise(() => {}))
    getForecastStatus.mockResolvedValue({
      data: { promotedRun: { referenceTime: '2026-11-30T00:00:00Z', stale: false } },
    })
    const view = mount(SpanishPage)
    await flushPromises()
    expect(view.get('time').text()).toMatch(/\b0?1:00\b/)
    expect(view.get('#forecast-status').text()).not.toContain('sin actualizarse')
    expect(badgesOf(view)).toEqual([['neutral', 'Pendiente'], ['favorable', 'Al día']])
    const signal = getReadiness.mock.calls[0]?.[0].signal
    expect(signal.aborted).toBe(false)
    view.unmount()
    expect(signal.aborted).toBe(true)
  })
})
