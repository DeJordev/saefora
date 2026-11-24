// Package publication makes an approved manual route revision, or a validated
// synced one, public and takes a public revision out of public view by
// withdrawal or permission expiry.
//
// Promotion is fail-closed: a revision becomes the route's public revision
// only after target staging has durably confirmed every ordered forecast
// target, at an instant when the publication permission of a manual revision
// is still valid. A synced revision has no permission and is published only by
// its own source's actor. The public revision pointer, the withdrawal marker,
// an immutable publication decision and the pending retirement of the replaced
// revision's references commit together, so a failed or competing promotion
// leaves the prior public state and decision history untouched. The same
// operation publishes a route for the first time, replaces its public revision
// and restores a withdrawn route with a new revision.
//
// Promotion never registers forecast targets. Only after a replacement
// commits does it retire the replaced revision's references, through the
// Retirer, so a registry outage leaves the new publication in place with its
// retirement pending for a later attempt.
//
// Promotion serializes with staging, cancellation and retirement of the same
// revision, and with every other promotion of the same route.
//
// Withdrawal and expiry never move the public pointer. A withdrawal records
// the actor's decision; an expiry record has no actor and dates the instant
// from which the revision was already ineligible. Both commit before a single
// retirement attempt, whose incomplete outcome stays pending for
// reconciliation.
package publication
