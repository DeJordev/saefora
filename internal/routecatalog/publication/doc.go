// Package publication makes an approved route revision public.
//
// Promotion is fail-closed: a revision becomes the route's public revision
// only after target staging has durably confirmed every ordered forecast
// target, at an instant when its publication permission is still valid. The
// public revision pointer and an immutable publication decision commit
// together, so a failed or competing promotion leaves the prior public state
// and decision history untouched. Promotion never calls forecast-core's
// registry; it only exposes target revision ids that staging already saved.
//
// Promotion serializes with staging, cancellation and retirement of the same
// revision, and with every other promotion of the same route.
package publication
