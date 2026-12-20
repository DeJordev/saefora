import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'

import RouteMethodology from '../app/routeexperience/RouteMethodology.vue'
import type { RunContext } from '../app/routeexperience/forecast-context'
import { methodologyPolicy, type MethodologyPolicy } from '../app/hikingevaluation/methodology-policy'

type Locale = 'gl' | 'es'

const RUN: RunContext = {
  model: 'WRF', grid: '1km', referenceTime: '2026-10-04T00:00:00Z', ageSeconds: 25_920, staleAges: [],
}

let wrapper: VueWrapper | undefined

function mountMethodology(policy: MethodologyPolicy, run: RunContext | undefined, locale: Locale = 'gl') {
  const methodology: VueWrapper = mount(RouteMethodology, {
    // Emulates a v-model:open owner.
    props: { locale, policy, run, open: false, 'onUpdate:open': (open: boolean) => methodology.setProps({ open }) },
    attachTo: document.body,
  })
  wrapper = methodology
  return methodology
}

function details(methodology: VueWrapper) {
  return methodology.get('details').element as HTMLDetailsElement
}

// Sets the native state as a summary activation does and waits for its toggle event.
async function toggleNatively(methodology: VueWrapper, open: boolean) {
  const element = details(methodology)
  const toggled = new Promise((resolve) => element.addEventListener('toggle', resolve, { once: true }))
  element.open = open
  await toggled
  await methodology.vm.$nextTick()
}

function paragraphs(methodology: VueWrapper) {
  return methodology.findAll('p').map((paragraph) => paragraph.text())
}

function terms(methodology: VueWrapper) {
  return methodology.findAll('dt').map((term) => [term.text(), term.element.nextElementSibling?.textContent?.trim()])
}

function table(methodology: VueWrapper) {
  return methodology.get('table').findAll('tr').map((row) => row.findAll('th, td').map((cell) => cell.text()))
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

const APPLIED = methodologyPolicy('hiking-v1')
const DOCUMENTED = methodologyPolicy(undefined)

describe('RouteMethodology', () => {
  it.each([
    ['gl', 'Como valoramos as condicións'],
    ['es', 'Cómo valoramos las condiciones'],
  ] as const)('starts as a closed native %s disclosure', (locale, summary) => {
    const methodology = mountMethodology(APPLIED, RUN, locale)

    expect(methodology.get('details > summary').text()).toBe(summary)
    expect(details(methodology).open).toBe(false)
    expect(methodology.find('[aria-live]').exists()).toBe(false)
    expect(methodology.find('[role="status"]').exists()).toBe(false)
  })

  it.each([
    ['gl', [
      ['Indicador', 'Favorable', 'Mixta', 'Desfavorable'],
      ['Precipitación da hora anterior', '< 0,2 mm', '≥ 0,2 e < 2 mm', '≥ 2 mm'],
      ['Vento medio', '< 20 km/h', '≥ 20 e < 35 km/h', '≥ 35 km/h'],
      ['Temperatura do aire', '≥ 5 e < 25 °C', '≥ 0 e < 5 °C, ou ≥ 25 e < 30 °C', '< 0 ou ≥ 30 °C'],
      ['Luz diúrna',
        'Todo o tramo entre a saída e a posta do sol',
        'Dentro dos 30 minutos antes da saída ou despois da posta do sol',
        'Fóra desas marxes, ou se o tramo pasa ao día seguinte en horario UTC'],
    ], 'Límites da política hiking-v1. O límite inferior de cada tramo inclúese.'],
    ['es', [
      ['Indicador', 'Favorable', 'Mixta', 'Desfavorable'],
      ['Precipitación de la hora anterior', '< 0,2 mm', '≥ 0,2 y < 2 mm', '≥ 2 mm'],
      ['Viento medio', '< 20 km/h', '≥ 20 y < 35 km/h', '≥ 35 km/h'],
      ['Temperatura del aire', '≥ 5 y < 25 °C', '≥ 0 y < 5 °C, o ≥ 25 y < 30 °C', '< 0 o ≥ 30 °C'],
      ['Luz diurna',
        'Todo el tramo entre la salida y la puesta del sol',
        'Dentro de los 30 minutos antes de la salida o después de la puesta del sol',
        'Fuera de esos márgenes, o si el tramo pasa al día siguiente en horario UTC'],
    ], 'Límites de la política hiking-v1. El límite inferior de cada tramo se incluye.'],
  ] as const)('tabulates the exact hiking-v1 limits in %s with semantic headers', (locale, rows, caption) => {
    const methodology = mountMethodology(APPLIED, RUN, locale)

    expect(methodology.get('table > caption').text()).toBe(caption)
    expect(table(methodology)).toEqual(rows)
    expect(methodology.findAll('thead th').map((header) => header.attributes('scope'))).toEqual(['col', 'col', 'col', 'col'])
    expect(methodology.findAll('tbody th').map((header) => header.attributes('scope'))).toEqual(['row', 'row', 'row', 'row'])
  })

  it('lets the limits table scroll on its own inside a labelled keyboard region', () => {
    const methodology = mountMethodology(APPLIED, RUN)
    const region = methodology.get('[role="region"]')
    const caption = methodology.get('table > caption')

    expect(region.find('table').exists()).toBe(true)
    expect(region.attributes('tabindex')).toBe('0')
    expect(caption.attributes('id')).toBeTruthy()
    expect(region.attributes('aria-labelledby')).toBe(caption.attributes('id'))
  })

  it.each([
    ['gl', [
      'Criterios aplicados: hiking-v1.',
      'O vento chega en m/s: multiplícase por 3,6 e redondéase a 0,1 km/h antes de comparalo. Non se valoran os refachos.',
      'A luz diúrna calcula a saída e a posta do sol co día UTC en que comeza o tramo, aínda que as horas se amosan en horario peninsular (Europe/Madrid).',
      'Valoramos todo o tramo en cada punto da ruta, sen simular o avance. Temperatura, vento e cota de neve revísanse de principio a fin; a precipitación cobre a hora anterior, así que se revisa desde unha hora despois do inicio ata o final.',
      'Manda o dato menos favorable, nesta orde: desfavorable, incompleta, mixta e favorable. Unha condición desfavorable prevalece aínda que falte algún dato; se non a hai, a falta dun dato pode deixar a valoración incompleta.',
      'Os avisos de neve e os de predición antiga son informativos e non cambian a categoría. Que non haxa aviso non quere dicir que non haxa neve.',
      'A predición é unha estimación, non unha certeza. Unha categoría favorable non garante o tempo nin que a ruta ou a actividade sexan seguras.',
      'A data de revisión do acceso non garante que hoxe se poida pasar.',
    ]],
    ['es', [
      'Criterios aplicados: hiking-v1.',
      'El viento llega en m/s: se multiplica por 3,6 y se redondea a 0,1 km/h antes de compararlo. No se valoran las rachas.',
      'La luz diurna calcula la salida y la puesta del sol con el día UTC en que empieza el tramo, aunque las horas se muestran en horario peninsular (Europe/Madrid).',
      'Valoramos todo el tramo en cada punto de la ruta, sin simular el avance. Temperatura, viento y cota de nieve se revisan de principio a fin; la precipitación cubre la hora anterior, así que se revisa desde una hora después del inicio hasta el final.',
      'Manda el dato menos favorable, en este orden: desfavorable, incompleta, mixta y favorable. Una condición desfavorable prevalece aunque falte algún dato; si no la hay, la falta de un dato puede dejar la valoración incompleta.',
      'Los avisos de nieve y los de predicción antigua son informativos y no cambian la categoría. Que no haya aviso no quiere decir que no haya nieve.',
      'La predicción es una estimación, no una certeza. Una categoría favorable no garantiza el tiempo ni que la ruta o la actividad sean seguras.',
      'La fecha de revisión del acceso no garantiza que hoy se pueda pasar.',
    ]],
  ] as const)('explains the applied policy, its rules and limits in %s', (locale, expected) => {
    expect(paragraphs(mountMethodology(APPLIED, RUN, locale))).toEqual(expected)
  })

  it.each([
    ['gl', [
      ['Fonte da predición', 'MeteoGalicia (MeteoSIX)'],
      ['Modelo', 'WRF'],
      ['Malla', '1km'],
      ['Instante de referencia da execución', 'domingo, 4/10/2026, 02:00 (UTC+02:00)'],
    ]],
    ['es', [
      ['Fuente de la predicción', 'MeteoGalicia (MeteoSIX)'],
      ['Modelo', 'WRF'],
      ['Malla', '1km'],
      ['Instante de referencia de la ejecución', 'domingo, 4/10/2026, 02:00 (UTC+02:00)'],
    ]],
  ] as const)('identifies the source and the shown run in %s', (locale, expected) => {
    const methodology = mountMethodology(APPLIED, RUN, locale)

    expect(terms(methodology)).toEqual(expected)
    expect(methodology.get('time').attributes('datetime')).toBe('2026-10-04T00:00:00Z')
  })

  it.each([
    ['gl', 'Esta consulta non ten predición asociada.'],
    ['es', 'Esta consulta no tiene predicción asociada.'],
  ] as const)('invents no run when the %s consultation has none', (locale, noRun) => {
    const methodology = mountMethodology(DOCUMENTED, undefined, locale)

    expect(terms(methodology)).toEqual([[locale === 'gl' ? 'Fonte da predición' : 'Fuente de la predicción', 'MeteoGalicia (MeteoSIX)']])
    expect(methodology.find('time').exists()).toBe(false)
    expect(paragraphs(methodology)).toContain(noRun)
  })

  it.each([
    ['gl', 'Non figura a versión usada nesta consulta. Amosamos os criterios documentados (hiking-v1), sen confirmar que se aplicasen aquí.'],
    ['es', 'No figura la versión usada en esta consulta. Mostramos los criterios documentados (hiking-v1), sin confirmar que se aplicasen aquí.'],
  ] as const)('describes the documented policy in %s without claiming it was applied', (locale, identity) => {
    const methodology = mountMethodology(DOCUMENTED, undefined, locale)
    const text = paragraphs(methodology)

    expect(text[0]).toBe(identity)
    expect(text.some((paragraph) => /aplicou|aplicó/.test(paragraph))).toBe(false)
    expect(methodology.get('table > caption').text()).toContain('hiking-v1')
    expect(table(methodology)).toHaveLength(5)
  })

  it.each([
    ['gl', 'Criterios aplicados: hiking-v9. O detalle non está dispoñible nesta páxina.', 'A predición é'],
    ['es', 'Criterios aplicados: hiking-v9. El detalle no está disponible en esta página.', 'La predicción es'],
  ] as const)('withholds hiking-v1 rules from an unknown %s version', (locale, identity, uncertainty) => {
    const methodology = mountMethodology(methodologyPolicy('hiking-v9'), RUN, locale)
    const text = paragraphs(methodology)

    expect(text[0]).toBe(identity)
    expect(methodology.find('table').exists()).toBe(false)
    expect(methodology.text()).not.toContain('hiking-v1')
    expect(text).toHaveLength(3)
    expect(text[1]).toMatch(new RegExp(`^${uncertainty}`))
    expect(terms(methodology)).toHaveLength(4)
  })

  it('renders a supplied version as escaped text without replacement patterns', () => {
    const methodology = mountMethodology(methodologyPolicy('<b>x</b> $& $1 {version}'), RUN)

    expect(methodology.find('b').exists()).toBe(false)
    expect(paragraphs(methodology)[0]).toBe(
      'Criterios aplicados: <b>x</b> $& $1 {version}. O detalle non está dispoñible nesta páxina.',
    )
  })

  it('reflects and reports its native open state through the open model', async () => {
    const methodology = mountMethodology(APPLIED, RUN)
    await methodology.setProps({ open: true })
    expect(details(methodology).open).toBe(true)

    await toggleNatively(methodology, false)
    expect(methodology.emitted('update:open')?.at(-1)).toEqual([false])
    expect(methodology.props('open')).toBe(false)

    await methodology.setProps({ open: true })
    expect(details(methodology).open).toBe(true)
    await methodology.setProps({ open: false })
    expect(details(methodology).open).toBe(false)
  })

  it('keeps focus on its summary when toggled', async () => {
    const methodology = mountMethodology(APPLIED, RUN)
    const summary = methodology.get('summary').element as HTMLElement
    summary.focus()

    await toggleNatively(methodology, true)

    expect(document.activeElement).toBe(summary)
    expect(methodology.emitted('update:open')).toEqual([[true]])
    expect(methodology.props('open')).toBe(true)
  })
})
