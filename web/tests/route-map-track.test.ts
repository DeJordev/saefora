import { describe, expect, it } from 'vitest'

import { recognizeRouteMapTrack } from '../app/routeexperience/route-map-track'

const track = {
  type: 'LineString',
  coordinates: [
    [-8.5, 42.8],
    [-8.2, 42.6],
    [-8.9, 43.1],
    [-8.4, 42.7],
  ],
}

describe('recognizeRouteMapTrack', () => {
  it('keeps every vertex in order as longitude, latitude', () => {
    expect(recognizeRouteMapTrack(track)?.coordinates).toEqual(track.coordinates)
  })

  it('bounds every vertex as west, south, east, north', () => {
    expect(recognizeRouteMapTrack(track)?.bounds).toEqual([-8.9, 42.6, -8.2, 43.1])
  })

  it('bounds a track that is degenerate on one axis', () => {
    const meridian = { type: 'LineString', coordinates: [[-8, 42], [-8, 43], [-8, 42.5]] }
    expect(recognizeRouteMapTrack(meridian)?.bounds).toEqual([-8, 42, -8, 43])
  })

  it('accepts the geographic range limits', () => {
    const extremes = { type: 'LineString', coordinates: [[-180, -90], [180, 90]] }
    expect(recognizeRouteMapTrack(extremes)?.bounds).toEqual([-180, -90, 180, 90])
  })

  it('neither mutates nor shares the supplied geometry', () => {
    const supplied = structuredClone(track)
    const recognized = recognizeRouteMapTrack(supplied)
    expect(supplied).toEqual(track)
    expect(recognized?.coordinates).not.toBe(supplied.coordinates)
    expect(recognized?.coordinates[0]).not.toBe(supplied.coordinates[0])
  })

  it.each([
    ['no track', undefined],
    ['null', null],
    ['a string', 'LineString'],
    ['another geometry type', { type: 'Point', coordinates: [-8, 42] }],
    ['missing coordinates', { type: 'LineString' }],
    ['non-array coordinates', { type: 'LineString', coordinates: '-8,42' }],
    ['no position', { type: 'LineString', coordinates: [] }],
    ['a single position', { type: 'LineString', coordinates: [[-8, 42]] }],
    ['a non-array position', { type: 'LineString', coordinates: [[-8, 42], '-7,43'] }],
    ['a one-number position', { type: 'LineString', coordinates: [[-8, 42], [-7]] }],
    ['a three-number position', { type: 'LineString', coordinates: [[-8, 42], [-7, 43, 100]] }],
    ['a string coordinate', { type: 'LineString', coordinates: [[-8, 42], ['-7', 43]] }],
    ['a non-finite coordinate', { type: 'LineString', coordinates: [[-8, 42], [Number.NaN, 43]] }],
    ['an infinite coordinate', { type: 'LineString', coordinates: [[-8, 42], [-7, Number.POSITIVE_INFINITY]] }],
    ['a longitude beyond 180', { type: 'LineString', coordinates: [[-8, 42], [180.1, 43]] }],
    ['a longitude below -180', { type: 'LineString', coordinates: [[-180.1, 42], [-7, 43]] }],
    ['a latitude beyond 90', { type: 'LineString', coordinates: [[-8, 42], [-7, 90.1]] }],
    ['a latitude below -90', { type: 'LineString', coordinates: [[-8, -90.1], [-7, 43]] }],
  ])('makes the map unavailable for %s', (_, malformed) => {
    expect(recognizeRouteMapTrack(malformed)).toBeUndefined()
  })
})
