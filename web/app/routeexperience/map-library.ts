/**
 * Compatibility re-export of the shared MapLibre boundary, now owned by
 * `cartography/map-library.ts`. It exists only until the route maps and their
 * tests import the shared module directly, and is then removed.
 */
export {
  GALICIA_VIEW,
  MAP_INTERACTION,
  isReliefError,
  loadMapLibrary,
  type MapLibrary,
  type SourceTypes,
} from '../cartography/map-library'
