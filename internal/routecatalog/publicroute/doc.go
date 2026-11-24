// Package publicroute reads published routes: the public detail of one route,
// pages of lightweight summaries for the catalogue and map, and the coherent
// evaluation input of one route.
//
// A route is visible only while its current public revision is eligible at
// the request instant: the route is not withdrawn and its publication
// permission has not expired. Eligibility does not depend on reconciliation,
// so a route disappears at its expiry instant even before any expiry is
// recorded. Absent, never-published, withdrawn and expired routes are all the
// same ErrNotFound, so a caller cannot tell them apart.
//
// The public view of a manual route carries only editorial content cleared
// for publication. Spanish appears only when both Spanish fields exist and
// were reviewed. The view of a synced route carries instead its source's own
// name and optional Galician description, and its detail the provenance; a
// synced revision without provenance is ErrCorruptData. The original GPX,
// rights description, permission evidence and expiry, review states,
// decisions, actors, source identity keys, portal dates, content digests and
// forecast references never enter it.
//
// Evaluation input pairs the public detail with the server-only identity of
// its revision and the confirmed forecast target of every evaluation point,
// all read from one snapshot. A point without exactly one confirmed, active
// target at its own vertex makes the whole input ErrCorruptData. Revision and
// target identifiers never enter a public representation. A later
// publication check, a fresh read outside that snapshot, reports whether the
// revision is unchanged, replaced or unavailable at its own instant;
// unavailability takes precedence and storage failures stay errors.
//
// A list page may be limited to an area and to a maximum intended
// duration, both applied before the page limit. It continues by keyset over
// ascending route id through an opaque cursor bound to the page size, area
// and maximum duration of the request that produced it.
// Every page judges eligibility afresh, so the catalogue may change between
// pages; the cursor is never a frozen snapshot or an authorization.
package publicroute
