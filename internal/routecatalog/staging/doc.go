// Package staging prepares the ordered forecast targets of one approved route
// revision without publishing it, and retires them when that private staging
// closes.
//
// Each evaluation point gets an immutable source reference formed from the
// route id, revision number and point ordinal, so staging a replacement never
// moves the references of a published revision. Route persistence and
// forecast-core's registry share no transaction: an intent for every expected
// reference is saved before the first registry call, each confirmed target
// revision id is saved individually, and a repeated request retries only
// unconfirmed points through the registry's idempotent Register. Staging is
// ready only when every reference is confirmed; ready never implies public.
//
// The Store serializes all work on one revision, so a late registration cannot
// reactivate a staging that cancellation or permission expiry has closed.
package staging
