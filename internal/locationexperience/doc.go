// Package locationexperience owns the public point consultation: it joins
// the Galicia eligibility of one selected coordinate to the transient hiking
// evaluation of that single point. The root package holds the shared request,
// result and error types and the ports its use cases consume; each use case
// lives in a direct subpackage.
//
// A consultation is ephemeral. It registers no forecast target, creates no
// archive entry and keeps no personal history; only forecast-core's existing
// technical point cache may retain data. The selected coordinate is personal
// input: errors never carry it and nothing in this capability logs it.
//
// Geographic-name search shares the same rules. Its text, candidate
// identifiers and coordinates are personal input, never stored or logged.
// A search candidate is transient and is not a confirmed location: a chosen
// candidate must still be resolved to a point, and that point must pass its
// own eligibility check before any consultation.
//
// Geographic-name resolution contracts take only the selected source and
// identifier and yield current source metadata with one representative
// point. Resolution never checks eligibility: confirmation still validates
// that point. The internal resolve use case composes these contracts; the
// public API exposes it as a geographic-name resolution operation.
package locationexperience
