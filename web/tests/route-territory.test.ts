import { describe, expect, it } from 'vitest'

import { territoryPages, territoryPath, territorySlug, territoryTree, territoryView } from '../app/routeexperience/territory'
import { sitePageOf } from '../app/sitechrome/site-pages'

const chantada = { code: '27016', name: 'Chantada', province: 'Lugo' }
const rodeiro = { code: '36047', name: 'Rodeiro', province: 'Pontevedra' }
const taboada = { code: '27060', name: 'Taboada', province: 'Lugo' }
const route = (id: string, ...municipalities: (typeof chantada)[]) =>
  ({ id, ...(municipalities.length > 0 && { municipalities }) })

describe('territory of the published routes', () => {
  it('slugs official toponyms without diacritics or punctuation', () => {
    expect(['A Coruña', 'A Pobra do Brollón', 'O Pereiro de Aguiar'].map(territorySlug))
      .toEqual(['a-coruna', 'a-pobra-do-brollon', 'o-pereiro-de-aguiar'])
  })

  it('gives a province every route once and a concello a page only from three routes', () => {
    const tree = territoryTree([
      route('a', chantada, taboada, rodeiro),
      route('b', chantada, taboada),
      route('c', chantada),
      route('d'),
    ])

    expect(tree.map(({ slug, routes }) => [slug, routes.map(({ id }) => id)]))
      .toEqual([['lugo', ['a', 'b', 'c']], ['pontevedra', ['a']]])
    expect(tree[0]!.concellos.map(({ slug, routes }) => [slug, routes.length])).toEqual([['chantada', 3]])
    expect(tree[1]!.concellos).toEqual([])
  })

  it('lists the index, provinces and concellos, and nothing without territory', () => {
    const tree = territoryTree(['a', 'b', 'c'].map((id) => route(id, chantada)))

    expect(territoryPages(tree)).toEqual([[], ['lugo'], ['lugo', 'chantada']])
    expect(territoryPages(territoryTree([route('a')]))).toEqual([])
  })

  it('hangs the pages from each locale’s own directory', () => {
    expect((['gl', 'es', 'en', 'fr', 'de'] as const).map((locale) => territoryPath(locale, ['lugo', 'chantada']))).toEqual([
      '/sendeirismo/lugo/chantada/', '/es/senderismo/lugo/chantada/', '/en/hiking/lugo/chantada/',
      '/fr/randonnee/lugo/chantada/', '/de/wandern/lugo/chantada/',
    ])
    expect(territoryPath('gl', [])).toBe('/sendeirismo/')
  })
})

describe('one territory page', () => {
  const measured = (id: string, distanceMeters: number, intendedDurationMinutes: number, ...places: (typeof chantada)[]) =>
    ({ ...route(id, ...places), distanceMeters, intendedDurationMinutes })
  const tree = territoryTree([
    measured('a', 5000, 90, chantada),
    measured('b', 12000, 200, chantada, rodeiro),
    measured('c', 8000, 60, chantada),
  ])

  it('counts each route once on the index and links the provinces', () => {
    const view = territoryView(tree, [])!

    expect([view.count, view.distance, view.duration, view.routes]).toEqual([3, [5000, 12000], [60, 200], []])
    expect(view.places).toEqual([
      { name: 'Lugo', segments: ['lugo'], count: 3 },
      { name: 'Pontevedra', segments: ['pontevedra'], count: 1 },
    ])
  })

  it('lists a province’s routes with its concello pages, and a concello’s own', () => {
    const lugo = territoryView(tree, ['lugo'])!
    const concello = territoryView(tree, ['lugo', 'chantada'])!

    expect([lugo.province, lugo.concello, lugo.places]).toEqual(
      ['Lugo', undefined, [{ name: 'Chantada', segments: ['lugo', 'chantada'], count: 3 }]])
    expect([concello.province, concello.concello, concello.places, concello.routes.length])
      .toEqual(['Lugo', 'Chantada', [], 3])
  })

  it('has no page for an unknown or too small territory', () => {
    for (const segments of [['ourense'], ['pontevedra', 'rodeiro'], ['lugo', 'chantada', 'x']]) {
      expect(territoryView(tree, segments)).toBeUndefined()
    }
    expect(territoryView([], [])).toBeUndefined()
  })

  it('recognizes territory paths in sitePageOf and maps their alternates', () => {
    const alternates = (rest: string) => ({
      gl: `/sendeirismo/${rest}`,
      es: `/es/senderismo/${rest}`,
      en: `/en/hiking/${rest}`,
      fr: `/fr/randonnee/${rest}`,
      de: `/de/wandern/${rest}`,
    })
    expect(sitePageOf('/sendeirismo')).toEqual({
      locale: 'gl', section: 'routes', position: 'location', carriesAddressState: false, alternatePaths: alternates(''),
    })
    expect(sitePageOf('/sendeirismo/')).toEqual({
      locale: 'gl', section: 'routes', position: 'location', carriesAddressState: false, alternatePaths: alternates(''),
    })
    expect(sitePageOf('/es/senderismo/lugo/')).toEqual({
      locale: 'es', section: 'routes', position: 'location', carriesAddressState: false, alternatePaths: alternates('lugo/'),
    })
    expect(sitePageOf('/de/wandern/lugo/chantada/')).toEqual({
      locale: 'de', section: 'routes', position: 'location', carriesAddressState: false, alternatePaths: alternates('lugo/chantada/'),
    })
  })
})
