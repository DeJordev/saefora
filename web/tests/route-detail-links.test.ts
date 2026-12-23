import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import { detailBreadcrumbs } from '../app/routeexperience/detail-page'
import { detailTerritory } from '../app/routeexperience/detail-territory'
import RouteTerritoryLinks from '../app/routeexperience/RouteTerritoryLinks.vue'

const chantada = { code: '27016', name: 'Chantada', province: 'Lugo' }
const taboada = { code: '27060', name: 'Taboada', province: 'Lugo' }
const rodeiro = { code: '36047', name: 'Rodeiro', province: 'Pontevedra' }

// A route around one point, `east` degrees from the first one.
const route = (id: string, east: number, ...municipalities: (typeof chantada)[]) => ({
  origin: 'manual' as const,
  id,
  name: { gl: `Ruta ${id}` },
  distanceMeters: 5000,
  ...(municipalities.length > 0 && { municipalities }),
  track: { type: 'LineString' as const, coordinates: [[-8 + east, 42], [-8 + east, 42.01]] },
})

describe('territory links of one route detail', () => {
  const routes = [
    route('a', 0, chantada, taboada, rodeiro),
    route('g', 0.6, chantada),
    route('b', 0.1, chantada),
    route('c', 0.2, taboada),
    route('f', 0.5, taboada),
    route('e', 0.4, { code: '27028', name: 'Lugo', province: 'Lugo' }),
    route('d', 0.3, { code: '27028', name: 'Lugo', province: 'Lugo' }),
    route('x', 0, rodeiro),
    route('z', 0),
  ]

  it('links the main province and only the concellos that have a page', () => {
    const territory = detailTerritory(routes, 'a')!

    expect(territory.province).toEqual({ name: 'Lugo', segments: ['lugo'] })
    expect(territory.concellos).toEqual([
      { name: 'Chantada', segments: ['lugo', 'chantada'] },
      { name: 'Taboada', segments: ['lugo', 'taboada'] },
    ])
  })

  it('offers the five nearest other routes of the main province', () => {
    expect(detailTerritory(routes, 'a')!.nearby.map(({ id }) => id)).toEqual(['b', 'c', 'd', 'e', 'f'])
    expect(detailTerritory(routes, 'b')!.nearby[0]).toEqual({ id: 'a', name: { gl: 'Ruta a' }, distanceMeters: 5000 })
  })

  it('has nothing for a route without territory or outside the generation', () => {
    expect(detailTerritory(routes, 'z')).toBeNull()
    expect(detailTerritory(routes, 'unknown')).toBeNull()
  })

  it('links the province breadcrumb to its page only when it was generated', () => {
    const publication = { route: routes[0], publicationToken: '' } as never
    const paths = (territory?: ReturnType<typeof detailTerritory>) =>
      detailBreadcrumbs('es', publication, territory ?? undefined).map(({ path }) => path)

    expect(paths(detailTerritory(routes, 'a'))[1]).toBe('/es/senderismo/lugo/')
    expect(paths()[1]).toBeUndefined()
    // A live publication may have moved since the pages were generated.
    expect(paths(detailTerritory(routes, 'x'))[1]).toBeUndefined()
  })

  it('shows the province, concello and nearby route links', () => {
    const shown = mount(RouteTerritoryLinks, { props: { locale: 'en', territory: detailTerritory(routes, 'b')! } })

    expect(shown.findAll('a').map((link) => [link.text(), link.attributes('href')]).slice(0, 3)).toEqual([
      ['Hiking in Lugo province', '/en/hiking/lugo/'],
      ['Hiking in Chantada (municipality)', '/en/hiking/lugo/chantada/'],
      ['Ruta a', '/en/routes/a/'],
    ])
    expect(shown.text()).toContain('5 km')
  })
})
