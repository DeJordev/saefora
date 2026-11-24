/**
 * Recognition of a current route publication: the public route detail paired
 * with the publication token that identifies its revision. Validation is
 * structural and only covers the fields the route detail presents, so an
 * unexpected body never renders partially.
 */
import type { LocalizedText, ManualRouteDetail } from '../../generated/types.gen'

/** A manual route detail and the token of the publication it belongs to, kept together. */
export type RoutePublication = {
  route: ManualRouteDetail
  publicationToken: string
}

// Lowercase only, as the static route guard and canonical paths accept.
const ROUTE_ID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/
const PUBLICATION_TOKEN = /^[A-Za-z0-9_-]{43}$/
const CALENDAR_DAY = /^\d{4}-\d{2}-\d{2}$/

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

// Only a manual route carries localized text and an access review.
function isPresentedRoute(value: unknown): value is ManualRouteDetail {
  return isObject(value)
    && typeof value.id === 'string'
    && isLocalizedText(value.name)
    && isLocalizedText(value.shortDescription)
    && isMeasure(value.distanceMeters)
    && isMeasure(value.ascentMeters)
    && Number.isInteger(value.intendedDurationMinutes)
    && (value.intendedDurationMinutes as number) > 0
    && isObject(value.rights)
    && typeof value.rights.publicAttribution === 'string'
    && typeof value.accessReviewedOn === 'string'
    && CALENDAR_DAY.test(value.accessReviewedOn)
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
  if (!isPresentedRoute(body.route) || body.route.id !== routeId) {
    return undefined
  }
  return { route: body.route, publicationToken: body.publicationToken }
}
