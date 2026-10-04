import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'

import RouteForecastContext, { type RefreshState } from '../app/routeexperience/RouteForecastContext.vue'
import type { ForecastContext, RunContext } from '../app/routeexperience/forecast-context'

type Locale = 'gl' | 'es'

const RUN: RunContext = {
  model: 'WRF', grid: '1km', referenceTime: '2026-10-04T00:00:00Z', ageSeconds: 25_920, staleAges: [],
}

const WITH_RUN: ForecastContext = { consultedAt: '2026-10-04T07:12:00Z', run: RUN }
const WITHOUT_RUN: ForecastContext = { consultedAt: '2026-10-04T07:12:00Z', run: undefined }

let wrapper: VueWrapper | undefined

function mountContext(context: ForecastContext, refresh: RefreshState = 'idle', locale: Locale = 'gl') {
  wrapper = mount(RouteForecastContext, { props: { locale, context, refresh }, attachTo: document.body })
  return wrapper
}

// Each term with its description, in order.
function terms(context: VueWrapper) {
  return context.findAll('dt').map((term) => [term.text(), term.element.nextElementSibling?.textContent?.trim()])
}

function status(context: VueWrapper) {
  return context.get('[role="status"]').text()
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.useRealTimers()
})

describe('RouteForecastContext', () => {
  it.each([
    ['gl', 'Predición consultada', [
      ['Consulta da predición', 'domingo, 4/10/2026, 09:12 (UTC+02:00)'],
      ['Modelo', 'WRF'],
      ['Malla', '1km'],
      ['Instante de referencia da execución', 'domingo, 4/10/2026, 02:00 (UTC+02:00)'],
      ['Antigüidade da execución no momento da consulta', '7 h 12 min 0 s'],
    ]],
    ['es', 'Predicción consultada', [
      ['Consulta de la predicción', 'domingo, 4/10/2026, 09:12 (UTC+02:00)'],
      ['Modelo', 'WRF'],
      ['Malla', '1km'],
      ['Instante de referencia de la ejecución', 'domingo, 4/10/2026, 02:00 (UTC+02:00)'],
      ['Antigüedad de la ejecución en el momento de la consulta', '7 h 12 min 0 s'],
    ]],
  ] as const)('labels the %s consultation apart from its run', (locale, title, expected) => {
    const context = mountContext(WITH_RUN, 'idle', locale)

    expect(context.get('h2').text()).toBe(title)
    expect(terms(context)).toEqual(expected)
    expect(context.findAll('time').map((time) => time.attributes('datetime'))).toEqual([
      '2026-10-04T07:12:00Z', '2026-10-04T00:00:00Z',
    ])
  })

  it.each([
    ['gl', 'Este resultado non usou ningunha execución da predición.'],
    ['es', 'Este resultado no usó ninguna ejecución de la predicción.'],
  ] as const)('shows only the %s consultation when no run was evaluated', (locale, noRun) => {
    const context = mountContext(WITHOUT_RUN, 'idle', locale)

    expect(terms(context).map(([term]) => term)).toHaveLength(1)
    expect(context.text()).toContain(noRun)
    expect(context.findAll('time')).toHaveLength(1)
  })

  it.each([
    ['gl', '1 h 0 min 59,999 s'],
    ['es', '1 h 0 min 59,999 s'],
  ] as const)('shows a fractional %s age without rounding up', (locale, age) => {
    const context = mountContext({ ...WITH_RUN, run: { ...RUN, ageSeconds: 3_659.9996 } }, 'idle', locale)

    expect(terms(context).at(-1)?.[1]).toBe(age)
  })

  it('keeps the supplied age while time passes', async () => {
    vi.useFakeTimers({ now: Date.parse('2026-10-04T07:12:00Z') })
    const context = mountContext(WITH_RUN)

    vi.advanceTimersByTime(3_600_000)
    await context.vm.$nextTick()

    expect(terms(context).at(-1)?.[1]).toBe('7 h 12 min 0 s')
    expect(context.emitted('refresh')).toBeUndefined()
  })

  it.each([
    ['gl', 'Execución antiga: segue usándose aínda que xa debería haber unha máis recente. Antigüidade indicada no aviso: 25 h 0 min 0 s.'],
    ['es', 'Ejecución antigua: se sigue utilizando aunque ya debería existir una más reciente. Antigüedad indicada en el aviso: 25 h 0 min 0 s.'],
  ] as const)('shows each supplied %s stale-run warning with its own age', (locale, warning) => {
    const context = mountContext({ ...WITH_RUN, run: { ...RUN, ageSeconds: 90_500, staleAges: [90_000] } }, 'idle', locale)

    expect(context.get('[data-run-warning]').text()).toBe(warning)
    expect(terms(context).at(-1)?.[1]).toBe('25 h 8 min 20 s')
  })

  it('shows no stale warning the server did not supply, however old the run', () => {
    const context = mountContext({ ...WITH_RUN, run: { ...RUN, ageSeconds: 900_000 } })

    expect(context.find('[data-run-warning]').exists()).toBe(false)
  })

  it('renders provider strings as text', () => {
    const context = mountContext({ ...WITH_RUN, run: { ...RUN, model: '<b>WRF</b>' } })

    expect(terms(context)[1]).toEqual(['Modelo', '<b>WRF</b>'])
    expect(context.find('dd b').exists()).toBe(false)
  })

  it.each([
    ['gl', 'Actualizar predición'],
    ['es', 'Actualizar predicción'],
  ] as const)('offers an explicit %s refresh that emits once per activation', async (locale, label) => {
    const context = mountContext(WITH_RUN, 'idle', locale)
    const button = context.get('button')

    expect(button.text()).toBe(label)
    expect(button.attributes('type')).toBe('button')
    expect(button.attributes('aria-disabled')).toBeUndefined()
    expect(status(context)).toBe('')
    await button.trigger('click')

    expect(context.emitted('refresh')).toHaveLength(1)
  })

  it.each([
    ['gl', 'Actualizando a predición. Mentres tanto amósase a consulta anterior.'],
    ['es', 'Actualizando la predicción. Mientras tanto se muestra la consulta anterior.'],
  ] as const)('keeps the %s control mounted, focused and inert while updating', async (locale, progress) => {
    const context = mountContext(WITH_RUN, 'idle', locale)
    ;(context.get('button').element as HTMLButtonElement).focus()

    await context.setProps({ refresh: 'updating' })
    await context.get('button').trigger('click')
    await context.get('button').trigger('click')

    expect(status(context)).toBe(progress)
    expect(context.get('button').attributes('aria-disabled')).toBe('true')
    expect(document.activeElement).toBe(context.get('button').element)
    expect(context.emitted('refresh')).toBeUndefined()
    expect(terms(context)[0]?.[1]).toBe('domingo, 4/10/2026, 09:12 (UTC+02:00)')
  })

  it.each([
    ['gl', 'Predición actualizada.', 'Actualizar predición'],
    ['es', 'Predicción actualizada.', 'Actualizar predicción'],
  ] as const)('announces a %s successful update on the same control', async (locale, updated, label) => {
    const context = mountContext(WITH_RUN, 'updating', locale)
    ;(context.get('button').element as HTMLButtonElement).focus()

    await context.setProps({ refresh: 'updated' })

    expect(status(context)).toBe(updated)
    expect(context.get('button').text()).toBe(label)
    expect(document.activeElement).toBe(context.get('button').element)
  })

  it.each([
    ['gl', 'Non foi posible actualizar a predición. Amósase a consulta anterior, coas súas datas. Téntao de novo.'],
    ['es', 'No ha sido posible actualizar la predicción. Se muestra la consulta anterior, con sus fechas. Inténtalo de nuevo.'],
  ] as const)('explains a %s failed update and offers retry from the same control', async (locale, failed) => {
    const context = mountContext(WITH_RUN, 'updating', locale)
    const control = context.get('button').element
    ;(control as HTMLButtonElement).focus()

    await context.setProps({ refresh: 'failed' })
    await context.get('button').trigger('click')

    expect(status(context)).toBe(failed)
    expect(context.get('button').text()).toBe('Reintentar')
    expect(context.get('button').element).toBe(control)
    expect(document.activeElement).toBe(control)
    expect(context.emitted('refresh')).toHaveLength(1)
    expect(terms(context)[0]?.[1]).toBe('domingo, 4/10/2026, 09:12 (UTC+02:00)')
  })

  it('withholds the control while keeping the consultation context', () => {
    const context = mountContext(WITHOUT_RUN, 'withheld')

    expect(context.find('button').exists()).toBe(false)
    expect(terms(context)).toHaveLength(1)
  })

  it('reports whether its control owns focus', () => {
    const context = mountContext(WITH_RUN)
    const exposed = context.vm as unknown as { controlHasFocus(): boolean }

    expect(exposed.controlHasFocus()).toBe(false)
    ;(context.get('button').element as HTMLButtonElement).focus()
    expect(exposed.controlHasFocus()).toBe(true)
  })
})
