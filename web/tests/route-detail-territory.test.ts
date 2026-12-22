import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import type { RouteMunicipality, SyncedRouteDetail } from '../generated/types.gen'
import { locales } from '../app/i18n/locales'
import { messages, type Locale } from '../app/i18n/messages'
import RouteBreadcrumbs from '../app/routeexperience/RouteBreadcrumbs.vue'
import RouteFacts from '../app/routeexperience/RouteFacts.vue'
import { detailPath, cataloguePath } from '../app/routeexperience/navigation-query'
import { detailBreadcrumbs, detailHead } from '../app/routeexperience/detail-page'
import { routePublication } from '../app/routeexperience/route-publication'
import { siteChromeMessages } from '../app/sitechrome/messages'
import { sourceMessages } from '../app/trustandmethodology/source-messages'

const ROUTE_ID = '4c7a1d90-5b1e-4a35-8f0d-3e2b9a6c7d10'
const TOKEN = 'A'.repeat(43)
const SANTIAGO = { code: '15078', name: 'Santiago de Compostela', province: 'A Coruña' }
const LALIN = { code: '36024', name: 'Lalín', province: 'Pontevedra' }

const expectedMainMunicipality: Record<Locale, string> = {
  gl: ' Concello principal: Santiago de Compostela (A Coruña).',
  es: ' Municipio principal: Santiago de Compostela (A Coruña).',
  en: ' Main municipality: Santiago de Compostela (A Coruña).',
  fr: ' Commune principale : Santiago de Compostela (A Coruña).',
  de: ' Hauptgemeinde: Santiago de Compostela (A Coruña).',
}

const expectedBoundaryAttribution: Record<Locale, RegExp> = {
  gl: /límites municipais da mesma edición.*Obra derivada de BDLJE CC-BY 4\.0 ign\.es/,
  es: /límites municipales de la misma edición.*Obra derivada de BDLJE CC-BY 4\.0 ign\.es/,
  en: /municipal boundaries of the same edition.*Obra derivada de BDLJE CC-BY 4\.0 ign\.es/,
  fr: /limites communales de la même édition.*Obra derivada de BDLJE CC-BY 4\.0 ign\.es/,
  de: /Gemeindegrenzen derselben Ausgabe.*Obra derivada de BDLJE CC-BY 4\.0 ign\.es/,
}

function route(municipalities?: RouteMunicipality[]): SyncedRouteDetail {
  return {
    origin: 'synced',
    id: ROUTE_ID,
    name: { text: 'SIGÜEIRO-SANTIAGO', lang: 'und' },
    displayName: 'Sigüeiro – Santiago',
    distanceMeters: 16139,
    ascentMeters: 266,
    intendedDurationMinutes: 283,
    rights: { author: 'a', source: 'https://source.example', rightsBasis: 'open_license', publicAttribution: 'b' },
    source: {
      provider: 'xunta', url: 'https://source.example', license: 'CC BY-SA 4.0', licenseUrl: 'https://license.example',
      attribution: 'b', attributionUrl: 'https://attribution.example', extractedOn: '2026-11-20',
      updatedOn: '2026-11-20', updatedOnKind: 'extraction', durationKind: 'estimated',
      elevationSource: { model: 'IGN MDT25', license: 'CC BY 4.0', licenseUrl: 'https://elevation.example', attribution: 'scne.es' },
    },
    evaluationPoints: [{ order: 1, latitude: 42.96, longitude: -8.44 }],
    track: { type: 'LineString', coordinates: [[-8.44, 42.96], [-8.54, 42.88]] },
    ...(municipalities && { municipalities }),
  }
}

const publication = (municipalities?: RouteMunicipality[]) => ({ route: route(municipalities), publicationToken: TOKEN })

describe('route territory', () => {
  it('accepts a route with or without municipalities and rejects a malformed list', () => {
    expect(routePublication(publication(), ROUTE_ID)).toBeDefined()
    expect(routePublication(publication([SANTIAGO]), ROUTE_ID)).toBeDefined()
    for (const broken of [[], [{ ...SANTIAGO, province: '' }], [{ code: '15078' }], 'Lalín']) {
      expect(routePublication(publication(broken as RouteMunicipality[]), ROUTE_ID)).toBeUndefined()
    }
  })

  it('names the main concello in the title and description across all locales', () => {
    for (const locale of locales) {
      const head = detailHead(locale, publication([SANTIAGO, LALIN]))
      expect(head.title).toContain(' · Santiago de Compostela · ')
      expect(head.meta.find((meta) => 'name' in meta && meta.name === 'description')?.content?.endsWith(expectedMainMunicipality[locale])).toBe(true)
      expect(detailHead(locale, publication()).title).not.toContain('Santiago de Compostela')
    }
    expect(detailHead('gl', publication([SANTIAGO, LALIN])).title)
      .toBe('Sigüeiro – Santiago · Ruta de sendeirismo · Santiago de Compostela · 16,1 km · Sae Fora')
    expect(detailHead('gl', publication()).title).toBe('Sigüeiro – Santiago · Ruta de sendeirismo · 16,1 km · Sae Fora')
  })

  it('places the province between the catalogue and the route, unlinked while it has no page, across all locales', () => {
    for (const locale of locales) {
      const catalogueName = siteChromeMessages[locale].sections.routes
      expect(detailBreadcrumbs(locale, publication([SANTIAGO])).map(({ name, path }) => [name, path])).toEqual([
        [catalogueName, cataloguePath(locale)],
        ['A Coruña', undefined],
        ['Sigüeiro – Santiago', detailPath(locale, ROUTE_ID)],
      ])
      const data = JSON.parse(detailHead(locale, publication([SANTIAGO])).script[0]!.innerHTML)
      expect(data.itemListElement[1]).toEqual({ '@type': 'ListItem', 'position': 2, 'name': 'A Coruña' })

      const shown = mount(RouteBreadcrumbs, { props: { locale, publication: publication([SANTIAGO]) } })
      const crumbs = shown.findAll('[data-crumb]')
      expect(crumbs.map((crumb) => crumb.text())).toEqual([catalogueName, 'A Coruña', 'Sigüeiro – Santiago'])
      expect(crumbs[1]!.element.tagName).toBe('SPAN')
      expect(crumbs[1]!.attributes('lang')).toBe('gl')
      expect(shown.findAll('a')).toHaveLength(1)
    }
  })

  it('shows singular and plural concello and province labels untranslated, and omits an unassigned territory, across all locales', () => {
    for (const locale of locales) {
      const labels = messages[locale].routeFacts
      const single = mount(RouteFacts, { props: { locale, route: route([SANTIAGO]) } })
      const singleTerms = single.findAll('[data-route-territory] dt').map((el) => el.text())
      const singleValues = single.findAll('[data-route-territory] dd')
      expect(singleTerms).toEqual([labels.municipality[0], labels.province[0]])
      expect(singleValues.map((el) => el.text())).toEqual(['Santiago de Compostela', 'A Coruña'])
      expect(singleValues.map((el) => el.attributes('lang'))).toEqual(['gl', 'gl'])

      const multiple = mount(RouteFacts, { props: { locale, route: route([SANTIAGO, LALIN]) } })
      const multipleTerms = multiple.findAll('[data-route-territory] dt').map((el) => el.text())
      const multipleValues = multiple.findAll('[data-route-territory] dd')
      expect(multipleTerms).toEqual([labels.municipality[1], labels.province[1]])
      expect(multipleValues.map((el) => el.text())).toEqual(['Santiago de Compostela, Lalín', 'A Coruña, Pontevedra'])
      expect(multipleValues.map((el) => el.attributes('lang'))).toEqual(['gl', 'gl'])

      expect(mount(RouteFacts, { props: { locale, route: route() } }).find('[data-route-territory]').exists()).toBe(false)
    }
  })

  it('describes municipal boundaries and BDLJE attribution in all locales', () => {
    for (const locale of locales) {
      const geography = sourceMessages[locale].sections[2]
      expect(geography?.entries.some((entry) => expectedBoundaryAttribution[locale].test(entry.description))).toBe(true)
    }
  })
})
