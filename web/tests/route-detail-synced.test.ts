import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import RouteDetail from '../app/routeexperience/RouteDetail.vue'
import { detailHead, readStaticPublication } from '../app/routeexperience/detail-page'
import { routePublication } from '../app/routeexperience/route-publication'
import { getRouteEvaluation } from '../generated'
import type { RouteSource, SyncedRouteDetail } from '../generated/types.gen'

vi.mock('../generated', () => ({
  getRouteEvaluation: vi.fn(),
}))

const ROUTE_ID = '4c7a1d90-5b1e-4a35-8f0d-3e2b9a6c7d10'
const TOKEN = 'A'.repeat(42) + '_'

function xuntaSource(overrides: Partial<RouteSource> = {}): RouteSource {
  return {
    provider: 'xunta',
    url: 'https://source.example/0049',
    license: 'CC BY-SA 4.0',
    licenseUrl: 'https://license.example',
    attribution: 'Fonte dos datos: Xunta de Galicia',
    attributionUrl: 'https://attribution.example',
    extractedOn: '2026-11-20',
    updatedOn: '2023-02-01',
    updatedOnKind: 'source_file',
    durationKind: 'estimated',
    character: 'tourist_route',
    elevationSource: {
      model: 'IGN MDT25', license: 'CC BY 4.0', licenseUrl: 'https://elevation.example', attribution: 'scne.es',
    },
    ...overrides,
  }
}

function osmSource(overrides: Partial<RouteSource> = {}): RouteSource {
  return xuntaSource({
    provider: 'osm',
    license: 'ODbL 1.0',
    attribution: '© Contribuidores de OpenStreetMap',
    updatedOn: '2026-06-01',
    updatedOnKind: 'source_record',
    durationKind: 'declared',
    character: undefined,
    ...overrides,
  })
}

function route(overrides: Partial<SyncedRouteDetail> = {}): SyncedRouteDetail {
  return {
    origin: 'synced',
    id: ROUTE_ID,
    name: { text: 'SIGÜEIRO-SANTIAGO', lang: 'und' },
    displayName: 'Sigüeiro – Santiago',
    camino: 'ingles',
    distanceMeters: 16139,
    ascentMeters: 266,
    intendedDurationMinutes: 283,
    rights: {
      author: 'Turismo de Galicia',
      source: 'https://source.example/0049',
      rightsBasis: 'open_license',
      publicAttribution: 'Fonte dos datos: Xunta de Galicia',
    },
    source: xuntaSource(),
    evaluationPoints: [{ order: 1, latitude: 42.96, longitude: -8.44, altitudeMeters: 240 }],
    track: { type: 'LineString', coordinates: [[-8.44, 42.96], [-8.54, 42.88]] },
    ...overrides,
  }
}

let wrapper: VueWrapper | undefined

function mountDetail(locale: 'gl' | 'es', shown: SyncedRouteDetail) {
  wrapper = mount(RouteDetail, {
    props: { locale, routeId: ROUTE_ID, initial: { route: shown, publicationToken: TOKEN } },
    attachTo: document.body,
  })
  return wrapper
}

// Rows of one description list as [term, value].
function rows(detail: VueWrapper, list: string) {
  return detail.findAll(`${list} > dt`).map((term) => [term.text(), term.element.nextElementSibling?.textContent?.trim()])
}

function notices(detail: VueWrapper) {
  return detail.findAll('[data-route-source] > p').map((notice) => notice.text())
}

beforeEach(() => {
  vi.mocked(getRouteEvaluation).mockReset()
  vi.mocked(getRouteEvaluation).mockImplementation(() => new Promise(() => {}) as ReturnType<typeof getRouteEvaluation>)
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
})

describe('RouteDetail of a synced route', () => {
  it('shows a Xunta tourist stage in Galician with its provenance and limits', () => {
    const detail = mountDetail('gl', route())

    expect(detail.get('h1').text()).toBe('Sigüeiro – Santiago')
    expect(detail.get('[data-camino]').text()).toBe('Etapa do Camiño Inglés')
    expect(detail.get('h1').attributes('lang')).toBe('')
    expect(rows(detail, '[data-route-metrics] div')).toEqual([
      ['Duración prevista', '4 h 43 min (estimada por Sae Fora)'],
      ['Distancia', '16,1 km'],
      ['Desnivel positivo', '266 m'],
    ])
    expect(detail.get('[data-route-source] h2').text()).toBe('Orixe dos datos')
    expect(rows(detail, '[data-route-source] > dl')).toEqual([
      ['Fonte', 'Xunta de Galicia (Abert@s)'],
      ['Nome na fonte', 'SIGÜEIRO-SANTIAGO'],
      ['Autoría', 'Turismo de Galicia'],
      ['Atribución', 'Fonte dos datos: Xunta de Galicia'],
      ['Licenza', 'CC BY-SA 4.0'],
      ['Actualización do ficheiro', '1/2/2023'],
      ['Data de extracción', '20/11/2026'],
      ['Modelo de elevacións', 'IGN MDT25: scne.es, CC BY 4.0'],
    ])
    expect(notices(detail)).toEqual([
      'A fonte marca este trazado como turístico, non como oficial.',
      'Sae Fora non comprobou o estado da ruta nin o seu acceso.',
    ])
    expect(detail.findAll('[data-route-source] a').map((link) => [link.text(), link.attributes('href')])).toEqual([
      ['Xunta de Galicia (Abert@s)', 'https://source.example/0049'],
      ['Fonte dos datos: Xunta de Galicia', 'https://attribution.example'],
      ['CC BY-SA 4.0', 'https://license.example'],
      ['CC BY 4.0', 'https://elevation.example'],
    ])
    expect(detail.findAll('[data-route-source] time').map((day) => day.attributes('datetime'))).toEqual(['2023-02-01', '2026-11-20'])
  })

  it('shows an OpenStreetMap route in Spanish as community data', () => {
    const detail = mountDetail('es', route({
      name: { text: 'Ruta da Pedra e da Auga', lang: 'gl' }, displayName: 'Ruta da Pedra e da Auga', camino: undefined, source: osmSource(),
    }))

    expect(detail.get('h1').attributes('lang')).toBe('gl')
    expect(detail.find('[data-camino]').exists()).toBe(false)
    expect(rows(detail, '[data-route-metrics] div')[0]).toEqual(['Duración prevista', '4 h 43 min (indicada por la fuente)'])
    expect(rows(detail, '[data-route-source] > dl').map(([term]) => term)).toEqual([
      'Fuente', 'Autoría', 'Atribución', 'Licencia', 'Actualizada en la fuente',
      'Fecha de extracción', 'Modelo de elevaciones',
    ])
    expect(notices(detail)).toEqual([
      'Datos aportados por la comunidad de OpenStreetMap, incluida la referencia como ruta homologada.',
      'Sae Fora no ha comprobado el estado de la ruta ni su acceso.',
    ])
  })

  it('identifies an extraction date as such when the source has no date of its own', () => {
    const detail = mountDetail('gl', route({ source: xuntaSource({ updatedOn: '2026-11-20', updatedOnKind: 'extraction' }) }))

    const dates = rows(detail, '[data-route-source] > dl').filter(([, value]) => value?.includes('/2026') || value?.includes('/2023'))
    expect(dates).toEqual([['Data de extracción', '20/11/2026']])
  })

  it('shows no description or access review that the source does not give', () => {
    const detail = mountDetail('gl', route())

    expect(detail.find('[data-description]').exists()).toBe(false)
    expect(detail.text()).not.toContain('Última revisión do acceso')
    expect(detail.text()).not.toContain('data de revisión do acceso')
    expect(detail.text()).not.toContain('data da última revisión')
    // The methodology carries the same limit in place of the review date.
    expect(detail.findAll('details p').at(-1)?.text()).toBe('Sae Fora non comprobou o estado da ruta nin o seu acceso.')
  })

  it('marks a source description as Galician in the Spanish interface', () => {
    const detail = mountDetail('es', route({ shortDescription: { gl: 'Descrición da fonte.' } }))

    expect(detail.get('[data-description]').text()).toBe('Descrición da fonte.')
    expect(detail.get('[data-description]').attributes('lang')).toBe('gl')
  })

  it('focuses the unavailable message when withdrawal removes a focused source link', async () => {
    vi.mocked(getRouteEvaluation).mockResolvedValue({
      error: {},
      response: new Response(null, { status: 404 }),
    } as Awaited<ReturnType<typeof getRouteEvaluation>>)
    const detail = mountDetail('gl', route())
    detail.get<HTMLAnchorElement>('[data-route-source] a').element.focus()

    await flushPromises()

    expect(detail.find('[data-route-source]').exists()).toBe(false)
    expect(document.activeElement).toBe(detail.get('article > [role="status"]').element)
  })

  it('keeps presenting the live publication that replaces the static one', async () => {
    vi.mocked(getRouteEvaluation).mockResolvedValue({
      data: { route: route({ name: { text: 'Nome novo', lang: 'gl' }, displayName: 'Nome novo' }), publicationToken: `${'B'.repeat(42)}-` },
      response: new Response(null, { status: 200 }),
    } as Awaited<ReturnType<typeof getRouteEvaluation>>)
    const detail = mountDetail('gl', route())

    await flushPromises()

    expect(detail.get('h1').text()).toBe('Nome novo')
    expect(detail.find('[data-route-source]').exists()).toBe(true)
  })
})

describe('synced route publication', () => {
  const publication = (shown: unknown) => ({ route: shown, publicationToken: TOKEN })

  it('is described in the document head and read for static generation', async () => {
    const read = async () => JSON.stringify(publication(route()))

    await expect(readStaticPublication(ROUTE_ID, read)).resolves.toEqual(publication(route()))
  })

  it.each([
    ['gl', 'Etapa do Camiño Inglés', '16,1 km'],
    ['es', 'Etapa del Camino Inglés', '16,1 km'],
    ['en', 'Stage of the English Way', '16.1 km'],
    ['fr', 'Étape du Chemin anglais', '16,1 km'],
    ['de', 'Etappe: Englischer Weg', '16,1 km'],
  ] as const)('names its Camiño and magnitudes in the %s document head', (locale, stage, distance) => {
    const head = detailHead(locale, publication(route()))
    const description = head.meta[0]!.content

    expect(head.title).toBe(`Sigüeiro – Santiago · ${stage} · ${distance} · Sae Fora`)
    for (const fact of [`Sigüeiro – Santiago. ${stage}. `, distance, '266 m', '4 h 43 min']) {
      expect(description).toContain(fact)
    }
    expect(description).not.toMatch(/[{}]/)
  })

  it.each([
    ['localized manual text as its name', route({ name: { gl: 'Nome' } as never })],
    ['the content of a manual route', {
      ...route({ source: undefined as never }), name: { gl: 'Nome' }, shortDescription: { gl: 'Descrición' }, accessReviewedOn: '2026-09-05',
    }],
    ['an empty name', route({ name: { text: '', lang: 'und' } })],
    ['an unsupported name language', route({ name: { text: 'Nome', lang: 'pt' as never } })],
    ['no display name', route({ displayName: undefined as never })],
    ['an unknown Camiño', route({ camino: 'toString' as never })],
    ['a malformed description', route({ shortDescription: 'Descrición' as never })],
    ['a non-numeric distance', route({ distanceMeters: '12' as never })],
    ['no attribution', route({ rights: { ...route().rights, publicAttribution: undefined as never } })],
    ['no author', route({ rights: { ...route().rights, author: undefined as never } })],
    ['no source', route({ source: undefined as never })],
    ['an unknown provider', route({ source: xuntaSource({ provider: 'ign' as never }) })],
    ['an unsafe source address', route({ source: xuntaSource({ url: 'javascript:alert(1)' }) })],
    ['an unsafe license address', route({ source: xuntaSource({ licenseUrl: 'http://license.example' }) })],
    ['an unsafe attribution address', route({ source: xuntaSource({ attributionUrl: '//attribution.example' }) })],
    ['no license', route({ source: xuntaSource({ license: '' }) })],
    ['a malformed extraction day', route({ source: xuntaSource({ extractedOn: '20/11/2026' }) })],
    ['a malformed update day', route({ source: xuntaSource({ updatedOn: '2026-11-20T10:00:00Z' }) })],
    ['an unknown update kind', route({ source: xuntaSource({ updatedOnKind: 'portal' as never }) })],
    ['an unknown duration kind', route({ source: xuntaSource({ durationKind: 'editorial' as never }) })],
    ['an unknown character', route({ source: xuntaSource({ character: 'official' as never }) })],
    ['no elevation source', route({ source: xuntaSource({ elevationSource: undefined as never }) })],
    ['an unsafe elevation license address', route({
      source: xuntaSource({ elevationSource: { ...xuntaSource().elevationSource, licenseUrl: 'data:text/html,x' } }),
    })],
  ])('is not recognized with %s', (_, shown) => {
    expect(routePublication(publication(shown), ROUTE_ID)).toBeUndefined()
  })
})
