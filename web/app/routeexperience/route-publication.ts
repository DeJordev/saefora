/**
 * Recognition of a current route publication: the public route detail paired
 * with the publication token that identifies its revision. Validation is
 * structural and only covers the fields the route detail presents, so an
 * unexpected body never renders partially.
 */
import type {
  Camino, ElevationSource, LocalizedText, ManualRouteDetail, RouteDetail, RouteSource, SourceName, SyncedRouteDetail,
} from '../../generated/types.gen'

/** A route detail and the token of the publication it belongs to, kept together. */
export type RoutePublication = {
  route: RouteDetail
  publicationToken: string
}

// Lowercase only, as the static route guard and canonical paths accept.
const ROUTE_ID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/
const PUBLICATION_TOKEN = /^[A-Za-z0-9_-]{43}$/
const CALENDAR_DAY = /^\d{4}-\d{2}-\d{2}$/
// The only addresses a source may link to; any other scheme is unsafe.
const WEB_ADDRESS = /^https:\/\/\S+$/

const CAMINOS: readonly Camino[] = [
  'frances', 'ingles', 'primitivo', 'fisterra_muxia', 'portugues', 'sueste_via_da_prata', 'norte', 'inverno', 'portugues_da_costa',
]

/** Reports whether a value has the canonical public route identifier (lowercase UUID) shape. */
export function isRouteId(value: string): boolean {
  return ROUTE_ID.test(value)
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

function isLocalizedText(value: unknown): value is LocalizedText {
  return isObject(value) && typeof value.gl === 'string' && (value.es === undefined || typeof value.es === 'string')
}

function isMeasure(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0
}

function isText(value: unknown): value is string {
  return typeof value === 'string' && value !== ''
}

function isCalendarDay(value: unknown): value is string {
  return typeof value === 'string' && CALENDAR_DAY.test(value)
}

function isWebAddress(value: unknown): value is string {
  return typeof value === 'string' && WEB_ADDRESS.test(value)
}

function isOneOf<Value>(value: unknown, values: readonly Value[]): value is Value {
  return (values as readonly unknown[]).includes(value)
}

// Absent while the route is unassigned; never an empty list.
function isTerritory(value: unknown): boolean {
  return value === undefined || (Array.isArray(value) && value.length > 0 && value.every((municipality) => (
    isObject(municipality) && isText(municipality.code) && isText(municipality.name) && isText(municipality.province)
  )))
}

// The facts every route presents, whatever its origin.
function hasRouteFacts(value: Record<string, unknown>): boolean {
  return typeof value.id === 'string'
    && isMeasure(value.distanceMeters)
    && isMeasure(value.ascentMeters)
    && Number.isInteger(value.intendedDurationMinutes)
    && (value.intendedDurationMinutes as number) > 0
    && isObject(value.rights)
    && typeof value.rights.publicAttribution === 'string'
    && isTerritory(value.municipalities)
}

// Only a manual route carries localized text and an access review.
function isManualRoute(value: unknown): value is ManualRouteDetail {
  return isObject(value)
    && value.origin !== 'synced'
    && hasRouteFacts(value)
    && isLocalizedText(value.name)
    && isLocalizedText(value.shortDescription)
    && isCalendarDay(value.accessReviewedOn)
}

function isSourceName(value: unknown): value is SourceName {
  return isObject(value) && isText(value.text) && isOneOf(value.lang, ['gl', 'es', 'und'])
}

// Attribution terms that the route source and its elevation source share.
function isLicensed(value: Record<string, unknown>): boolean {
  return isText(value.license) && isWebAddress(value.licenseUrl) && isText(value.attribution)
}

function isDated(value: Record<string, unknown>): boolean {
  return isCalendarDay(value.extractedOn)
    && isCalendarDay(value.updatedOn)
    && isOneOf(value.updatedOnKind, ['source_record', 'source_file', 'extraction'])
}

function isElevationSource(value: unknown): value is ElevationSource {
  return isObject(value) && isText(value.model) && isLicensed(value)
}

function isRouteSource(value: unknown): value is RouteSource {
  return isObject(value)
    && isOneOf(value.provider, ['osm', 'xunta'])
    && isWebAddress(value.url)
    && isLicensed(value)
    && isWebAddress(value.attributionUrl)
    && isDated(value)
    && isOneOf(value.durationKind, ['declared', 'estimated'])
    && isOneOf(value.character, [undefined, 'tourist_route'])
    && isElevationSource(value.elevationSource)
}

function isSyncedRoute(value: unknown): value is SyncedRouteDetail {
  return isObject(value)
    && value.origin === 'synced'
    && hasRouteFacts(value)
    && isSourceName(value.name)
    && isText(value.displayName)
    && isOneOf(value.camino, [undefined, ...CAMINOS])
    && (value.shortDescription === undefined || isLocalizedText(value.shortDescription))
    && isText((value.rights as Record<string, unknown>).author)
    && isRouteSource(value.source)
}

/**
 * Returns the publication carried by a response body when it has the
 * presented shape and belongs to the requested route; otherwise undefined.
 * Only the route and token are kept.
 */
export function routePublication(body: unknown, routeId: string): RoutePublication | undefined {
  if (!isObject(body) || typeof body.publicationToken !== 'string' || !PUBLICATION_TOKEN.test(body.publicationToken)) {
    return undefined
  }
  const { route } = body
  if (!(isManualRoute(route) || isSyncedRoute(route)) || route.id !== routeId) {
    return undefined
  }
  return { route, publicationToken: body.publicationToken }
}
