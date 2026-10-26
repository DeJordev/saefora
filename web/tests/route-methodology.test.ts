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
        'Toda a xanela entre a saída e a posta do sol, extremos incluídos',
        'Noutro caso, dentro dos 30 minutos anteriores á saída ou posteriores á posta do sol',
        'Fóra desas marxes, ou se a xanela alcanza a seguinte data UTC'],
    ], 'Límites da política hiking-v1. Os límites inferiores de cada tramo inclúense.'],
    ['es', [
      ['Indicador', 'Favorable', 'Mixta', 'Desfavorable'],
      ['Precipitación de la hora anterior', '< 0,2 mm', '≥ 0,2 y < 2 mm', '≥ 2 mm'],
      ['Viento medio', '< 20 km/h', '≥ 20 y < 35 km/h', '≥ 35 km/h'],
      ['Temperatura del aire', '≥ 5 y < 25 °C', '≥ 0 y < 5 °C, o ≥ 25 y < 30 °C', '< 0 o ≥ 30 °C'],
      ['Luz diurna',
        'Toda la ventana entre la salida y la puesta del sol, extremos incluidos',
        'En otro caso, dentro de los 30 minutos anteriores a la salida o posteriores a la puesta del sol',
        'Fuera de esos márgenes, o si la ventana alcanza la siguiente fecha UTC'],
    ], 'Límites de la política hiking-v1. Los límites inferiores de cada tramo se incluyen.'],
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
      'Esta valoración aplicou a política hiking-v1.',
      'O vento chega en m/s: multiplícase por 3,6 e redondéase a 0,1 km/h antes de comparalo cos límites. Os refachos non se valoran.',
      'A luz diúrna usa a saída e a posta do sol da data UTC do inicio da xanela, aínda que as horas das xanelas se amosan na hora de Europe/Madrid.',
      'Valórase a xanela completa en todos os puntos de avaliación, sen simular o avance pola ruta. A temperatura, o vento e a cota de neve examínanse desde o inicio ata o final, ambos incluídos. A precipitación describe a hora anterior, polo que se examina desde unha hora despois do inicio ata o final.',
      'A evidencia menos favorable determina cada categoría, nesta orde: desfavorable, incompleta, mixta e favorable. Unha condición desfavorable coñecida prevalece aínda que falten datos; se non a hai, a falta dun dato necesario pode impedir unha categoría completa.',
      'Os avisos de cota de neve e de execución antiga son informativos e non cambian as categorías. Que non haxa aviso de neve non significa que non haxa neve.',
      'A predición é unha estimación con incerteza, non unha observación. Unha categoría favorable non garante o tempo futuro nin certifica que a ruta ou a actividade sexan seguras.',
      'A data de revisión do acceso non garante que hoxe se poida acceder á ruta.',
    ]],
    ['es', [
      'Esta valoración aplicó la política hiking-v1.',
      'El viento llega en m/s: se multiplica por 3,6 y se redondea a 0,1 km/h antes de compararlo con los límites. Las rachas no se valoran.',
      'La luz diurna usa la salida y la puesta del sol de la fecha UTC del inicio de la ventana, aunque las horas de las ventanas se muestran en la hora de Europe/Madrid.',
      'Se valora la ventana completa en todos los puntos de evaluación, sin simular el avance por la ruta. La temperatura, el viento y la cota de nieve se examinan desde el inicio hasta el final, ambos incluidos. La precipitación describe la hora anterior, por lo que se examina desde una hora después del inicio hasta el final.',
      'La evidencia menos favorable determina cada categoría, en este orden: desfavorable, incompleta, mixta y favorable. Una condición desfavorable conocida prevalece aunque falten datos; si no la hay, la falta de un dato necesario puede impedir una categoría completa.',
      'Los avisos de cota de nieve y de ejecución antigua son informativos y no cambian las categorías. Que no haya aviso de nieve no significa que no haya nieve.',
      'La predicción es una estimación con incertidumbre, no una observación. Una categoría favorable no garantiza el tiempo futuro ni certifica que la ruta o la actividad sean seguras.',
      'La fecha de revisión del acceso no garantiza que hoy se pueda acceder a la ruta.',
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
    ['gl', 'Esta consulta non ten ningunha execución da predición.'],
    ['es', 'Esta consulta no tiene ninguna ejecución de la predicción.'],
  ] as const)('invents no run when the %s consultation has none', (locale, noRun) => {
    const methodology = mountMethodology(DOCUMENTED, undefined, locale)

    expect(terms(methodology)).toEqual([[locale === 'gl' ? 'Fonte da predición' : 'Fuente de la predicción', 'MeteoGalicia (MeteoSIX)']])
    expect(methodology.find('time').exists()).toBe(false)
    expect(paragraphs(methodology)).toContain(noRun)
  })

  it.each([
    ['gl', 'Esta consulta non ten dispoñible ningunha política de valoración aplicada. Descríbese a política documentada hiking-v1, sen afirmar que se usase nesta consulta.'],
    ['es', 'Esta consulta no tiene disponible ninguna política de valoración aplicada. Se describe la política documentada hiking-v1, sin afirmar que se usase en esta consulta.'],
  ] as const)('describes the documented policy in %s without claiming it was applied', (locale, identity) => {
    const methodology = mountMethodology(DOCUMENTED, undefined, locale)
    const text = paragraphs(methodology)

    expect(text[0]).toBe(identity)
    expect(text.some((paragraph) => /aplicou|aplicó/.test(paragraph))).toBe(false)
    expect(methodology.get('table > caption').text()).toContain('hiking-v1')
    expect(table(methodology)).toHaveLength(5)
  })

  it.each([
    ['gl', 'Esta valoración aplicou a política hiking-v9. Os seus criterios non están dispoñibles nesta páxina.', 'A predición é'],
    ['es', 'Esta valoración aplicó la política hiking-v9. Sus criterios no están disponibles en esta página.', 'La predicción es'],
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
      'Esta valoración aplicou a política <b>x</b> $& $1 {version}. Os seus criterios non están dispoñibles nesta páxina.',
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
