// Package publicroute reads published routes: the public detail of one route
// and pages of lightweight summaries for the catalogue and map.
//
// A route is visible only while its current public revision is eligible at
// the request instant: the route is not withdrawn and its publication
// permission has not expired. Eligibility does not depend on reconciliation,
// so a route disappears at its expiry instant even before any expiry is
// recorded. Absent, never-published, withdrawn and expired routes are all the
// same ErrNotFound, so a caller cannot tell them apart.
//
// The public view carries only editorial content cleared for publication.
// Spanish appears only when both Spanish fields exist and were reviewed. The
// original GPX, rights description, permission evidence and expiry, review
// states, decisions, actors and forecast references never enter it.
//
// A list page continues by keyset over ascending route id through an opaque
// cursor bound to the page size and area of the request that produced it.
// Every page judges eligibility afresh, so the catalogue may change between
// pages; the cursor is never a frozen snapshot or an authorization.
package publicroute
