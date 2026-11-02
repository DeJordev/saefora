import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Locale } from '../app/i18n/messages'
import LocationConsultation from '../app/locationexperience/LocationConsultation.vue'

const SELECTED = { latitude: 42.8806, longitude: -8.5457 }
const POINT = { forecastCoordinate: { latitude: 42.88, longitude: -8.55 }, effectivePoints: [] }
const FIRST_RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T00:00:00Z', runAgeSeconds: 32_400, warnings: [] }
const NEXT_RUN = { model: 'WRF', grid: '1km', referenceTime: '2026-10-21T12:00:00Z', runAgeSeconds: 3_600, warnings: [] }
const FIRST_TIME = '2026-10-21T09:00:00Z'
const NEXT_TIME = '2026-10-21T13:00:00Z'
const FIRST_DAY = '2026-10-21'
const SECOND_DAY = '2026-10-22'

type Fields = Record<string, unknown>

function window(start: string, category = 'favorable', hours = 2): Fields {
  const end = new Date(Date.parse(start) + hours * 3_600_000).toISOString().replace('.000Z', 'Z')
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => ({ indicator, category, absences: [] }))
  return { start, end, category, indicators, snowAbsences: [], snowReadings: [], warnings: [] }
}

function ready(starts: string[], forecast: Fields = FIRST_RUN, hours = 2): Fields {
  return { status: 'ready', policyVersion: 'hiking-2026-10', forecast, point: POINT, candidates: starts.map((start) => window(start, 'favorable', hours)) }
}

function evaluated(evaluation: Fields, consultedAt = FIRST_TIME, durationHours = 2): Response {
  const body = { selected: SELECTED, durationHours, consultedAt, evaluation }
  return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

function refused(status: number, code: string): Response {
  return new Response(JSON.stringify({ code }), { status, headers: { 'Content-Type': 'application/json' } })
}

const BOTH_DAYS = ['2026-10-21T10:00:00Z', '2026-10-21T14:00:00Z', '2026-10-22T10:00:00Z']
const FIRST = () => evaluated(ready(BOTH_DAYS))
const NEXT = () => evaluated(ready(['2026-10-21T15:00:00Z', '2026-10-22T11:00:00Z'], NEXT_RUN), NEXT_TIME)
const TEMPORARY = () => evaluated({ status: 'temporary_failure' }, NEXT_TIME)
const RUN_BEARING = { policyVersion: 'hiking-2026-10', forecast: NEXT_RUN, point: POINT, candidates: [] }

let fetchSpy: ReturnType<typeof vi.fn<(request: Request) => Promise<Response>>>
let wrapper: VueWrapper | undefined

beforeEach(() => {
  fetchSpy = vi.fn()
  vi.stubGlobal('fetch', fetchSpy)
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  history.replaceState(null, '', '/')
})

// Hands each request to the test, which settles it later.
function controlledRequests() {
  const pending: Array<{ request: Request, settle: (response: Response) => void }> = []
  fetchSpy.mockImplementation((request) => new Promise((resolve) => {
    pending.push({ request, settle: resolve })
  }))
  return pending
}

async function consulted(first: Response, locale?: Locale): Promise<VueWrapper> {
  fetchSpy.mockResolvedValueOnce(first)
  wrapper = mount(LocationConsultation, { attachTo: document.body, props: locale === undefined ? {} : { locale } })
  await wrapper.get('#location-latitude').setValue('42,8806')
  await wrapper.get('#location-longitude').setValue('-8,5457')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  return wrapper
}

async function activate(view: VueWrapper, control: '[data-refresh]' | '[data-retry]') {
  await view.get(control).trigger('click')
  await flushPromises()
}

const status = (view: VueWrapper) => view.get('[role="status"]').text()
const context = (view: VueWrapper) => view.find('[data-consultation-context]')
const rowStarts = (view: VueWrapper) => view.findAll('#candidates-heading ~ ol > li time:first-child').map((time) => time.attributes('datetime'))
const shownDay = (view: VueWrapper) => (view.find('#location-day').exists() ? (view.get('#location-day').element as HTMLSelectElement).value : undefined)

describe('LocationConsultation refresh offer', () => {
  it('offers no update before a consultation or while the first one loads', async () => {
    const pending = controlledRequests()
    wrapper = mount(LocationConsultation, { attachTo: document.body })
    expect(wrapper.find('[data-refresh]').exists()).toBe(false)

    await wrapper.get('#location-latitude').setValue('42,8806')
    await wrapper.get('#location-longitude').setValue('-8,5457')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(pending).toHaveLength(1)
    expect(wrapper.find('[data-refresh]').exists()).toBe(false)
  })

  it.each([
    ['ready', FIRST],
    ['no usable run', () => evaluated({ status: 'no_forecast', reason: 'no_usable_run' })],
    ['no horizon', () => evaluated({ status: 'no_forecast', reason: 'no_horizon', ...RUN_BEARING })],
    ['insufficient horizon', () => evaluated({ status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...RUN_BEARING })],
  ])('offers an available update and no retry after an accepted %s outcome', async (_, response) => {
    const view = await consulted(response())

    expect(view.get('[data-refresh]').text()).toBe('Actualizar')
    expect(view.get('[data-refresh]').attributes('aria-disabled')).toBeUndefined()
    expect(view.find('[data-retry]').exists()).toBe(false)
  })

  it.each([
    ['temporary failure', TEMPORARY],
    ['busy refusal', () => refused(503, 'busy')],
    ['outside Galicia', () => refused(422, 'outside_galicia')],
  ])('offers no update after a first %s', async (_, response) => {
    const view = await consulted(response())

    expect(view.find('[data-refresh]').exists()).toBe(false)
  })
})

describe('LocationConsultation pending refresh', () => {
  it('consults the confirmed point and duration again, not an unconfirmed edit', async () => {
    const view = await consulted(FIRST())
    fetchSpy.mockResolvedValueOnce(evaluated(ready(BOTH_DAYS, FIRST_RUN, 4), FIRST_TIME, 4))
    await view.get('#location-duration').setValue('4')
    await flushPromises()
    fetchSpy.mockResolvedValueOnce(evaluated(ready(BOTH_DAYS, NEXT_RUN, 4), NEXT_TIME, 4))

    await view.get('#location-latitude').setValue('43,5')
    await activate(view, '[data-refresh]')

    expect(fetchSpy).toHaveBeenCalledTimes(3)
    expect(await fetchSpy.mock.calls[2]![0].json()).toEqual({ ...SELECTED, durationHours: 4 })
    expect((view.get('#location-latitude').element as HTMLInputElement).value).toBe('43,5')
  })

  it('keeps the previous result, its time and day visible and announces the update', async () => {
    const view = await consulted(FIRST())
    await view.get('#location-day').setValue(SECOND_DAY)
    const pending = controlledRequests()

    await activate(view, '[data-refresh]')

    expect(pending).toHaveLength(1)
    expect(status(view)).toBe('Actualizando a valoración meteorolóxica do punto.')
    expect(view.get('[data-previous-result]').text()).toBe(
      'Este é o resultado da consulta anterior; mantense ata que unha nova consulta teña éxito.',
    )
    expect(context(view).text()).toContain('21/10/2026, 11:00 (UTC+02:00)')
    expect(context(view).text()).toContain('execución do mércores, 21/10/2026, 02:00')
    expect(shownDay(view)).toBe(SECOND_DAY)
    expect(rowStarts(view)).toEqual(['2026-10-22T10:00:00Z'])
  })

  it('keeps the activated update focused and unavailable, admitting one request', async () => {
    const view = await consulted(FIRST())
    const pending = controlledRequests()
    const refresh = view.get('[data-refresh]').element as HTMLButtonElement
    refresh.focus()

    await activate(view, '[data-refresh]')
    await activate(view, '[data-refresh]')

    expect(pending).toHaveLength(1)
    expect(document.activeElement).toBe(refresh)
    expect(view.get('[data-refresh]').attributes('aria-disabled')).toBe('true')
    pending[0]!.settle(NEXT())
    await flushPromises()
    expect(view.get('[data-refresh]').element).toBe(refresh)
    expect(document.activeElement).toBe(refresh)
    expect(view.get('[data-refresh]').attributes('aria-disabled')).toBeUndefined()
  })

  it('writes no history entry while refreshing or settling', async () => {
    const view = await consulted(FIRST())
    const push = vi.spyOn(history, 'pushState')
    const replace = vi.spyOn(history, 'replaceState')
    fetchSpy.mockResolvedValueOnce(NEXT())

    await activate(view, '[data-refresh]')

    expect(push).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
  })
})

describe('LocationConsultation accepted refresh', () => {
  it('replaces the result, consultation time and run while keeping an available day', async () => {
    const view = await consulted(FIRST())
    await view.get('#location-day').setValue(SECOND_DAY)
    fetchSpy.mockResolvedValueOnce(NEXT())

    await activate(view, '[data-refresh]')

    expect(fetchSpy).toHaveBeenCalledTimes(2)
    expect(view.find('[data-previous-result]').exists()).toBe(false)
    expect(status(view)).toBe('Valoración cargada: 2 xanelas candidatas en total.')
    expect(context(view).text()).toContain('21/10/2026, 15:00 (UTC+02:00)')
    expect(context(view).text()).not.toContain('11:00 (UTC+02:00)')
    expect(context(view).text()).toContain('21/10/2026, 14:00 (UTC+02:00), con 1 h')
    expect(shownDay(view)).toBe(SECOND_DAY)
    expect(rowStarts(view)).toEqual(['2026-10-22T11:00:00Z'])
  })

  it('falls back to the first day with its explanation when the shown day disappears', async () => {
    const view = await consulted(FIRST())
    await view.get('#location-day').setValue(SECOND_DAY)
    fetchSpy.mockResolvedValueOnce(evaluated(ready(['2026-10-21T15:00:00Z'], NEXT_RUN), NEXT_TIME))

    await activate(view, '[data-refresh]')

    expect(shownDay(view)).toBe(FIRST_DAY)
    expect(view.get('[data-day-status]').text()).not.toBe('')
  })

  it.each([
    ['no usable run', { status: 'no_forecast', reason: 'no_usable_run' }, 'Non hai ningunha execución da predición dispoñible para este punto, polo que non se ofrecen xanelas candidatas.'],
    ['no horizon', { status: 'no_forecast', reason: 'no_horizon', ...RUN_BEARING }, 'A predición dispoñible xa non cobre ningunha hora futura, polo que non se ofrecen xanelas candidatas.'],
    ['insufficient horizon', { status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...RUN_BEARING },
      'O horizonte da predición dispoñible non cobre unha xanela completa de 2 horas, polo que non se ofrecen xanelas candidatas.'],
  ])('replaces the previous windows with an accepted %s outcome and offers another update', async (_, evaluation, message) => {
    const view = await consulted(FIRST())
    fetchSpy.mockResolvedValueOnce(evaluated(evaluation, NEXT_TIME))

    await activate(view, '[data-refresh]')

    expect(status(view)).toBe(message)
    expect(view.find('#location-day').exists()).toBe(false)
    expect(view.find('[data-previous-result]').exists()).toBe(false)
    expect(context(view).text()).toContain('15:00 (UTC+02:00)')
    expect(view.get('[data-refresh]').attributes('aria-disabled')).toBeUndefined()
  })

  it('drops the provenance when the accepted replacement has no usable run', async () => {
    const view = await consulted(FIRST())
    expect(context(view).text()).toContain('Procedencia xeográfica da predición')
    fetchSpy.mockResolvedValueOnce(evaluated({ status: 'no_forecast', reason: 'no_usable_run' }, NEXT_TIME))

    await activate(view, '[data-refresh]')

    expect(context(view).text()).not.toContain('Procedencia xeográfica da predición')
    expect(context(view).text()).not.toContain('Predición WRF')
  })

  it('clears the previous result when a refresh is refused as outside Galicia', async () => {
    const view = await consulted(FIRST())
    fetchSpy.mockResolvedValueOnce(refused(422, 'outside_galicia'))

    await activate(view, '[data-refresh]')

    expect(status(view)).toBe('O punto está fóra de Galicia. Sae Fora só valora puntos situados en Galicia.')
    expect(context(view).exists()).toBe(false)
    expect(view.find('#location-day').exists()).toBe(false)
    expect(view.find('[data-retry]').exists()).toBe(false)
    expect(view.get('[data-confirmed-point]').text()).toContain('42.8806')
  })
})

describe('LocationConsultation failed refresh', () => {
  it.each([
    ['temporary evaluation', TEMPORARY, 'Non foi posible valorar a predición neste momento. Téntao de novo.'],
    ['busy refusal', () => refused(503, 'busy'), 'O servizo está ocupado neste momento. Téntao de novo nuns segundos.'],
    ['network failure', () => Promise.reject(new TypeError('offline')), 'Non foi posible conectar co servizo. Téntao de novo.'],
  ] as const)('keeps the previous result and original time after a %s and offers a retry', async (_, response, message) => {
    const view = await consulted(FIRST())
    await view.get('#location-day').setValue(SECOND_DAY)
    fetchSpy.mockImplementationOnce(() => Promise.resolve().then(response))

    await activate(view, '[data-refresh]')

    expect(status(view)).toBe(message)
    expect(view.get('[data-previous-result]').exists()).toBe(true)
    expect(context(view).text()).toContain('21/10/2026, 11:00 (UTC+02:00)')
    expect(shownDay(view)).toBe(SECOND_DAY)
    expect(rowStarts(view)).toEqual(['2026-10-22T10:00:00Z'])
    expect(view.get('[data-retry]').attributes('aria-disabled')).toBeUndefined()
    expect(view.get('[data-refresh]').attributes('aria-disabled')).toBe('true')
  })

  it('keeps the same baseline while retrying and replaces it when the retry is accepted', async () => {
    const view = await consulted(FIRST())
    fetchSpy.mockResolvedValueOnce(TEMPORARY())
    await activate(view, '[data-refresh]')
    const pending = controlledRequests()

    await activate(view, '[data-retry]')
    await activate(view, '[data-retry]')

    expect(pending).toHaveLength(1)
    expect(await pending[0]!.request.json()).toEqual({ ...SELECTED, durationHours: 2 })
    expect(status(view)).toBe('Actualizando a valoración meteorolóxica do punto.')
    expect(view.get('[data-previous-result]').exists()).toBe(true)
    expect(context(view).text()).toContain('11:00 (UTC+02:00)')
    pending[0]!.settle(NEXT())
    await flushPromises()

    expect(view.find('[data-previous-result]').exists()).toBe(false)
    expect(context(view).text()).toContain('15:00 (UTC+02:00)')
    expect(view.get('[data-retry]').attributes('aria-disabled')).toBe('true')
    expect(view.get('[data-refresh]').attributes('aria-disabled')).toBeUndefined()
  })

  it('discards the previous result when a new point is confirmed during a refresh', async () => {
    const view = await consulted(FIRST())
    const pending = controlledRequests()
    await activate(view, '[data-refresh]')

    await view.get('#location-latitude').setValue('43,3623')
    await view.get('form').trigger('submit')
    await flushPromises()

    expect(pending).toHaveLength(2)
    expect(status(view)).toBe('Consultando a valoración meteorolóxica do punto.')
    expect(context(view).exists()).toBe(false)
    expect(view.find('[data-refresh]').exists()).toBe(false)
    pending[0]!.settle(NEXT())
    await flushPromises()
    expect(context(view).exists()).toBe(false)
  })

  it('discards the previous result when the duration changes during a refresh', async () => {
    const view = await consulted(FIRST())
    const pending = controlledRequests()
    await activate(view, '[data-refresh]')

    await view.get('#location-duration').setValue('4')
    await flushPromises()

    expect(pending).toHaveLength(2)
    expect(await pending[1]!.request.json()).toEqual({ ...SELECTED, durationHours: 4 })
    expect(context(view).exists()).toBe(false)
    expect(view.find('[data-previous-result]').exists()).toBe(false)
  })
})

describe('LocationConsultation Spanish refresh', () => {
  it('announces the update, the previous result and a failure in Spanish', async () => {
    const view = await consulted(FIRST(), 'es')
    expect(view.get('[data-refresh]').text()).toBe('Actualizar')
    const pending = controlledRequests()

    await activate(view, '[data-refresh]')

    expect(status(view)).toBe('Actualizando la valoración meteorológica del punto.')
    expect(view.get('[data-previous-result]').text()).toBe(
      'Este es el resultado de la consulta anterior; se mantiene hasta que una nueva consulta tenga éxito.',
    )
    pending[0]!.settle(TEMPORARY())
    await flushPromises()
    expect(status(view)).toBe('No ha sido posible valorar la predicción en este momento. Inténtalo de nuevo.')
    expect(context(view).text()).toContain('21/10/2026, 11:00 (UTC+02:00)')
    expect(view.get('[data-retry]').text()).toBe('Reintentar')
  })
})

const at = (instant: string) => ({ pointOrder: 1, instant })
const WIND = { indicator: 'wind', category: 'mixed', ...at('2026-10-21T15:00:00Z'), value: 38.5, windDirectionDegrees: 270 }
const RAIN = { indicator: 'precipitation', category: 'unfavorable', ...at('2026-10-21T17:00:00Z'), value: 4.5 }
const STALE_RUN = { ...FIRST_RUN, runAgeSeconds: 100_800, warnings: [{ code: 'stale_run', ageSeconds: 100_800 }] }

function partial(start: string, category: string, absent: string, limitingCondition?: Fields): Fields {
  const indicators = ['precipitation', 'wind', 'temperature', 'daylight'].map((indicator) => (indicator === 'temperature'
    ? { indicator, category: 'incomplete', absences: [{ indicator, cause: absent, ...at(start) }] }
    : { indicator, category: category === 'incomplete' ? 'favorable' : category, absences: [] }))
  return { ...window(start, category), indicators, limitingCondition }
}

// A stale run with every non-favourable category and explicit temperature absences.
const STALE_PARTIAL = {
  status: 'ready', policyVersion: 'hiking-2026-10', forecast: STALE_RUN, point: POINT, candidates: [
    partial('2026-10-21T13:00:00Z', 'mixed', 'source_absent', WIND),
    partial('2026-10-21T15:00:00Z', 'unfavorable', 'source_absent', RAIN),
    partial('2026-10-21T17:00:00Z', 'incomplete', 'missing'),
  ],
}

/** A row's visible summary, excluding its nested condition disclosure. */
const summaries = (view: VueWrapper) => view.findAll('#candidates-heading ~ ol > li').map((row) => [...row.element.childNodes]
  .filter((node) => node.nodeName !== 'DETAILS').map((node) => node.textContent).join('').trim())

describe('LocationConsultation availability distinctions', () => {
  const UNFAVOURABLE = { ...STALE_PARTIAL, forecast: FIRST_RUN }

  it.each([
    ['gl', 'no usable run', { status: 'no_forecast', reason: 'no_usable_run' }, 0, 'Non hai ningunha execución da predición dispoñible para este punto, polo que non se ofrecen xanelas candidatas.'],
    ['gl', 'exhausted horizon', { status: 'no_forecast', reason: 'no_horizon', ...RUN_BEARING }, 0, 'A predición dispoñible xa non cobre ningunha hora futura, polo que non se ofrecen xanelas candidatas.'],
    ['gl', 'insufficient horizon', { status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...RUN_BEARING }, 0,
      'O horizonte da predición dispoñible non cobre unha xanela completa de 2 horas, polo que non se ofrecen xanelas candidatas.'],
    ['gl', 'no favourable window', UNFAVOURABLE, 3,
      'Ningunha xanela candidata de ningún día ten unha valoración favorable; cada día amosa as súas xanelas coa súa categoría.'],
    ['es', 'no usable run', { status: 'no_forecast', reason: 'no_usable_run' }, 0, 'No hay ninguna ejecución de la predicción disponible para este punto, por lo que no se ofrecen ventanas candidatas.'],
    ['es', 'exhausted horizon', { status: 'no_forecast', reason: 'no_horizon', ...RUN_BEARING }, 0, 'La predicción disponible ya no cubre ninguna hora futura, por lo que no se ofrecen ventanas candidatas.'],
    ['es', 'insufficient horizon', { status: 'insufficient_horizon', reason: 'horizon_shorter_than_duration', ...RUN_BEARING }, 0,
      'El horizonte de la predicción disponible no cubre una ventana completa de 2 horas, por lo que no se ofrecen ventanas candidatas.'],
    ['es', 'no favourable window', UNFAVOURABLE, 3,
      'Ninguna ventana candidata de ningún día tiene una valoración favorable; cada día muestra sus ventanas con su categoría.'],
  ] as const)('in %s, tells an accepted %s apart and offers only an update', async (locale, _, evaluation, rows, message) => {
    const view = await consulted(evaluated(evaluation), locale)

    expect(status(view)).toBe(message)
    expect(summaries(view)).toHaveLength(rows)
    expect(view.find('#location-day').exists()).toBe(rows > 0)
    expect(view.find('[data-refresh]').exists()).toBe(true)
    expect(view.find('[data-retry]').exists()).toBe(false)
    expect(view.find('[data-previous-result]').exists()).toBe(false)
  })

  it.each([
    ['gl', 'Non foi posible valorar a predición neste momento. Téntao de novo.'],
    ['es', 'No ha sido posible valorar la predicción en este momento. Inténtalo de nuevo.'],
  ] as const)('in %s, tells a first temporary failure apart, with its time and only a retry', async (locale, message) => {
    const view = await consulted(TEMPORARY(), locale)

    expect(status(view)).toBe(message)
    expect(context(view).text()).toContain('21/10/2026, 15:00 (UTC+02:00)')
    expect(view.find('[data-previous-result]').exists()).toBe(false)
    expect(view.find('#location-day').exists()).toBe(false)
    expect(view.find('[data-refresh]').exists()).toBe(false)
    expect(view.get('[data-retry]').attributes('aria-disabled')).toBeUndefined()
  })

  it('keeps a stale partial run\'s categories, limiters and absences after an update', async () => {
    const view = await consulted(FIRST())
    fetchSpy.mockResolvedValueOnce(evaluated(STALE_PARTIAL, NEXT_TIME))

    await activate(view, '[data-refresh]')

    expect(summaries(view)).toEqual([
      'mércores, 21/10/2026, 15:00 (UTC+02:00) – 17:00 (UTC+02:00): Mixta. Condición limitante principal: vento.',
      'mércores, 21/10/2026, 17:00 (UTC+02:00) – 19:00 (UTC+02:00): Desfavorable. Condición limitante principal: precipitación.',
      'mércores, 21/10/2026, 19:00 (UTC+02:00) – 21:00 (UTC+02:00): Valoración incompleta: faltan datos necesarios e non se asigna categoría.',
    ])
    const temperatures = view.findAll('[data-indicator="temperature"]').map((indicator) => indicator.text())
    expect(temperatures[0]).toContain('a fonte non ofreceu o dato')
    expect(temperatures[1]).toContain('a fonte non ofreceu o dato')
    expect(temperatures[2]).toContain('falta o dato')
    expect(view.findAll('[data-principal]')).toHaveLength(2)
    expect(status(view)).toBe('Ningunha xanela candidata de ningún día ten unha valoración favorable; cada día amosa as súas xanelas coa súa categoría.')
  })

  it('shows a stale run\'s age and warning apart from the consultation time', async () => {
    const view = await consulted(FIRST())
    fetchSpy.mockResolvedValueOnce(evaluated(STALE_PARTIAL, NEXT_TIME))

    await activate(view, '[data-refresh]')

    const paragraphs = context(view).findAll(':scope > p').map((paragraph) => paragraph.text())
    expect(paragraphs.slice(0, 3)).toEqual([
      'Consulta feita o mércores, 21/10/2026, 15:00 (UTC+02:00).',
      'Predición WRF 1km da execución do mércores, 21/10/2026, 02:00 (UTC+02:00), con 28 h de antigüidade.',
      'Esta execución é antiga: debería existir unha máis recente.',
    ])
  })

  it('tells a failed update apart from a first failure by keeping the previous result', async () => {
    const view = await consulted(FIRST())
    fetchSpy.mockResolvedValueOnce(TEMPORARY())

    await activate(view, '[data-refresh]')

    expect(status(view)).toBe('Non foi posible valorar a predición neste momento. Téntao de novo.')
    expect(view.find('[data-previous-result]').exists()).toBe(true)
    expect(context(view).text()).toContain('21/10/2026, 11:00 (UTC+02:00)')
    expect(context(view).text()).not.toContain('15:00 (UTC+02:00)')
    expect(rowStarts(view)).toHaveLength(2)
  })

  it.each([
    ['outside Galicia', 422, 'outside_galicia', 'O punto está fóra de Galicia. Sae Fora só valora puntos situados en Galicia.'],
    ['an invalid request', 400, 'invalid_request', 'O servizo non aceptou a consulta.'],
  ])('ends an update refused as %s without a result, update or retry', async (_, code, refusal, message) => {
    const view = await consulted(FIRST())
    fetchSpy.mockResolvedValueOnce(refused(code, refusal))

    await activate(view, '[data-refresh]')

    expect(status(view)).toBe(message)
    expect(context(view).exists()).toBe(false)
    expect(rowStarts(view)).toHaveLength(0)
    expect(view.find('[data-retry]').exists()).toBe(false)
    expect(view.get('[data-refresh]').attributes('aria-disabled')).toBe('true')
  })
})
