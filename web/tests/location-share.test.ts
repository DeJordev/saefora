import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Locale } from '../app/i18n/messages'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'

const POINT = { latitude: 42.8806, longitude: -8.5457 }
const RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 0, warnings: [] }
const firstDate = '2026-10-21'
const secondDate = '2026-10-22'
const button = '[data-share] button'
const status = '[data-share-status]'
const fallback = '#location-share-url'
let wrapper: VueWrapper | undefined
let fetchSpy: ReturnType<typeof vi.fn>
let writeText: ReturnType<typeof vi.fn>

function evaluation(empty = false, selected = POINT, durationHours = 2): Response {
  const candidates = empty ? [] : [firstDate, secondDate].map((date) => ({
    start: `${date}T10:00:00Z`, end: `${date}T${10 + durationHours}:00:00Z`, category: 'favorable',
    indicators: ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => ({ indicator, category: 'favorable', absences: [] })),
    snowAbsences: [], snowReadings: [], warnings: [],
  }))
  return new Response(JSON.stringify({
    selected, durationHours, consultedAt: '2026-10-21T09:00:00Z',
    evaluation: { status: 'ready', policyVersion: 'hiking-2026-10', forecast: RUN,
      point: { forecastCoordinate: POINT, effectivePoints: [] }, candidates },
  }), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

function deferredCopy() {
  let resolve!: () => void
  let reject!: (error: Error) => void
  writeText.mockImplementationOnce(() => new Promise<void>((yes, no) => { resolve = yes; reject = no }))
  return { resolve: () => resolve(), reject: () => reject(new Error('private clipboard error')) }
}

beforeEach(() => {
  fetchSpy = vi.fn().mockImplementation(async (request: Request) => {
    const { latitude, longitude, durationHours } = await request.json()
    return evaluation(false, { latitude, longitude }, durationHours)
  })
  writeText = vi.fn().mockResolvedValue(undefined)
  vi.stubGlobal('fetch', fetchSpy)
  vi.spyOn(navigator, 'clipboard', 'get').mockReturnValue({ writeText } as unknown as Clipboard)
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  history.replaceState(null, '', '/')
})

async function open(locale: Locale = 'gl', fragment = 'lat=42.8806&lon=-8.5457&durationHours=2') {
  const path = locale === 'gl' ? '/localizacions/' : '/es/localizaciones/'
  history.replaceState({ owner: 'router' }, '', `${path}?private=query#${fragment}&unknown=secret`)
  wrapper = mount(LocationConsultation, { attachTo: document.body, props: { locale } })
  await flushPromises()
  return wrapper
}

async function copy(view: VueWrapper) {
  const control = view.get(button)
  ;(control.element as HTMLButtonElement).focus()
  await control.trigger('click')
  await flushPromises()
}

function expected(locale: Locale = 'gl', date: string | null = firstDate, hours = 2) {
  const path = locale === 'gl' ? '/localizacions/' : '/es/localizaciones/'
  return `${location.origin}${path}#lat=42.8806&lon=-8.5457&durationHours=${hours}${date === null ? '' : `&date=${date}`}`
}

// AC 11/13/14: the real mounted composition owns confirmed state and visible days.
describe('copying a location consultation', () => {
  it('has no share control or clipboard effect without a confirmed selection', async () => {
    const view = await open('gl', '')
    expect(view.find(button).exists()).toBe(false)
    expect(writeText).not.toHaveBeenCalled()
    expect(fetchSpy).not.toHaveBeenCalled()
    await view.get('#location-latitude').setValue('42.8806')
    await view.get('#location-longitude').setValue('-8.5457')
    expect(view.find(button).exists()).toBe(false)
  })

  it.each(['gl', 'es'] as const)('copies a clean absolute %s link after a visible notice, without a request or history change', async (locale) => {
    const view = await open(locale)
    const notice = view.get('[data-share-notice]')
    expect(notice.text()).toContain('coordenadas')
    expect(notice.text()).toContain(locale === 'gl' ? 'dispoñibles' : 'disponibles')
    expect(view.get(button).text()).toBe(locale === 'gl' ? 'Copiar ligazón' : 'Copiar enlace')
    expect(notice.element.compareDocumentPosition(view.get(button).element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(writeText).not.toHaveBeenCalled()
    const original = location.href
    const push = vi.spyOn(history, 'pushState')
    const replace = vi.spyOn(history, 'replaceState')

    await copy(view)

    expect(writeText).toHaveBeenCalledExactlyOnceWith(expected(locale))
    expect(view.get(status).attributes('role')).toBe('status')
    expect(view.get(status).text()).toBe(locale === 'gl' ? 'Ligazón copiada.' : 'Enlace copiado.')
    expect(document.activeElement).toBe(view.get(button).element)
    expect(view.find(fallback).exists()).toBe(false)
    expect(fetchSpy).toHaveBeenCalledTimes(1)
    expect(push).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
    expect(location.href).toBe(original)
  })

  it('copies the displayed chosen day and confirmed coordinates instead of editable drafts', async () => {
    const view = await open()
    await view.get(`#location-day button[data-day-date="${secondDate}"]`).trigger('click')
    await view.get('#location-latitude').setValue('43.3623')
    await view.get('#location-longitude').setValue('invalid draft')
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(expected('gl', secondDate))
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it('copies a new confirmation even when the address still describes the original point', async () => {
    const view = await open()
    await view.get('#location-latitude').setValue('43.3623')
    await view.get('#location-longitude').setValue('-8.4115')
    await view.get('[data-coordinate-form]').trigger('submit')
    await flushPromises()
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(`${location.origin}/localizacions/#lat=43.3623&lon=-8.4115&durationHours=2&date=${firstDate}`)
    expect(fetchSpy).toHaveBeenCalledTimes(2)
  })

  it('copies a changed duration while loading without the remembered day, then includes the reconciled day', async () => {
    const view = await open()
    await view.get(`#location-day button[data-day-date="${secondDate}"]`).trigger('click')
    let settle!: (response: Response) => void
    fetchSpy.mockImplementationOnce(() => new Promise<Response>((resolve) => { settle = resolve }))
    await view.get('#location-duration').setValue('4')
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(expected('gl', null, 4))
    settle(evaluation(false, POINT, 4))
    await flushPromises()
    expect(view.get(status).text()).toBe('')
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(expected('gl', secondDate, 4))
    expect(fetchSpy).toHaveBeenCalledTimes(2)
  })

  it('announces manual copying in Galician without leaking the clipboard error', async () => {
    const view = await open()
    writeText.mockRejectedValueOnce(new Error('private clipboard error'))
    await copy(view)
    expect(view.get(status).text()).toBe('Non foi posible copiar a ligazón. Podes copiala manualmente no campo seguinte.')
    expect(view.get('label[for="location-share-url"]').text()).toBe('Ligazón para copiar manualmente')
    expect((view.get(fallback).element as HTMLInputElement).value).toBe(expected())
    expect(view.text()).not.toContain('private clipboard error')
  })

  it.each(['loading', 'failure', 'empty'] as const)('shares selection during %s without a pending or remembered invisible day', async (outcome) => {
    if (outcome === 'loading') fetchSpy.mockImplementationOnce(() => new Promise(() => {}))
    if (outcome === 'failure') fetchSpy.mockRejectedValueOnce(new Error('private upstream error'))
    if (outcome === 'empty') fetchSpy.mockResolvedValueOnce(evaluation(true))
    const view = await open('gl', `lat=42.8806&lon=-8.5457&date=${secondDate}`)
    await copy(view)
    expect(writeText).toHaveBeenLastCalledWith(expected('gl', null))
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it.each(['missing', 'rejected', 'throws', 'deadline'] as const)('offers a labelled readonly manual fallback after %s, keeping focus', async (failure) => {
    const view = await open('es')
    if (failure === 'missing') vi.spyOn(navigator, 'clipboard', 'get').mockReturnValue(undefined as unknown as Clipboard)
    if (failure === 'rejected') writeText.mockRejectedValueOnce(new Error('private clipboard error'))
    if (failure === 'throws') writeText.mockImplementationOnce(() => { throw new Error('private clipboard error') })
    if (failure === 'deadline') {
      deferredCopy()
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    }
    await copy(view)
    if (failure === 'deadline') {
      await vi.advanceTimersByTimeAsync(2999)
      expect(view.find(fallback).exists()).toBe(false)
      await vi.advanceTimersByTimeAsync(1)
    }
    expect(view.get(status).text()).toBe('No se ha podido copiar el enlace. Puedes copiarlo manualmente en el campo siguiente.')
    expect(view.get('label[for="location-share-url"]').text()).toBe('Enlace para copiar manualmente')
    const input = view.get(fallback).element as HTMLInputElement
    expect(input.readOnly).toBe(true)
    expect(input.value).toBe(expected('es'))
    expect(document.activeElement).toBe(view.get(button).element)
    input.focus()
    expect(document.activeElement).toBe(input)
    expect(view.text()).not.toContain('private clipboard error')
    expect(fetchSpy).toHaveBeenCalledTimes(1)
    if (failure === 'deadline') expect(vi.getTimerCount()).toBe(0)
  })

  it('admits only one current copy attempt and allows another explicit activation after it settles', async () => {
    const view = await open()
    const pending = deferredCopy()
    await copy(view)
    await copy(view)
    expect(writeText).toHaveBeenCalledTimes(1)
    expect(view.get(button).attributes('aria-disabled')).toBe('true')
    pending.resolve()
    await flushPromises()
    await copy(view)
    expect(writeText).toHaveBeenCalledTimes(2)
  })

  it.each((['point', 'duration', 'day', 'locale', 'unmount'] as const).flatMap((change) =>
    (['resolve', 'reject'] as const).map((settlement) => [change, settlement] as const),
  ))('revokes a pending attempt on %s replacement before late %s', async (change, settlement) => {
    const view = await open()
    const pending = deferredCopy()
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    await copy(view)
    expect(vi.getTimerCount()).toBe(1)
    if (change === 'point') {
      await view.get('#location-latitude').setValue('43.3623')
      await view.get('[data-coordinate-form]').trigger('submit')
    }
    if (change === 'duration') await view.get('#location-duration').setValue('4')
    if (change === 'day') await view.get(`#location-day button[data-day-date="${secondDate}"]`).trigger('click')
    if (change === 'locale') await view.setProps({ locale: 'es' })
    if (change === 'unmount') { view.unmount(); wrapper = undefined }
    await flushPromises()
    expect(vi.getTimerCount()).toBe(0)
    pending[settlement]()
    await flushPromises()
    if (change !== 'unmount') {
      expect(view.get(status).text()).toBe('')
      expect(view.find(fallback).exists()).toBe(false)
    }
    expect(writeText).toHaveBeenCalledTimes(1)
  })

  it.each(['resolve', 'reject'] as const)('ignores late %s after the deadline and a newer day copy', async (settlement) => {
    const view = await open()
    const pending = deferredCopy()
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    await copy(view)
    await vi.advanceTimersByTimeAsync(3000)
    expect(view.find(fallback).exists()).toBe(true)
    await view.get(`#location-day button[data-day-date="${secondDate}"]`).trigger('click')
    expect(view.get(status).text()).toBe('')
    expect(view.find(fallback).exists()).toBe(false)
    await copy(view)
    pending[settlement]()
    await flushPromises()
    expect(view.get(status).text()).toBe('Ligazón copiada.')
    expect(view.find(fallback).exists()).toBe(false)
    expect(writeText).toHaveBeenLastCalledWith(expected('gl', secondDate))
    expect(vi.getTimerCount()).toBe(0)
  })
})
