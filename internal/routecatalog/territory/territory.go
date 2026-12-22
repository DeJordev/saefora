// Package territory assigns to each public route revision the concellos it
// crosses. A revision belongs to every concello holding at least 10 % of its
// length, or only to the longest one when none does. The assignment is derived
// data kept with the boundary edition that produced it; it never decides
// whether a route is published.
package territory

import (
	"context"
	"fmt"
)

// Municipality is one concello boundary: its official code and its
// MultiPolygon WKB in EPSG:4258.
type Municipality struct {
	Code string
	WKB  []byte
}

// Store reads the revisions lacking an assignment and saves new ones.
type Store interface {
	// ListUnassignedRevisions returns up to limit current public revisions
	// without an assignment for edition.
	ListUnassignedRevisions(ctx context.Context, edition string, limit int) ([]int64, error)
	// AssignMunicipalities saves the assignment of revisionIDs, replacing those
	// of other editions, and returns how many revisions received one.
	AssignMunicipalities(ctx context.Context, edition string, revisionIDs []int64, municipalities []Municipality) (int, error)
}

// Report counts one pass. A pending revision crossing no concello stays
// unassigned without being an error.
type Report struct {
	Pending  int
	Assigned int
}

// UseCase assigns missing concellos under one boundary edition.
type UseCase struct {
	store   Store
	edition string
	load    func() ([]Municipality, error)
}

// NewUseCase returns a use case that loads the boundaries only when a revision
// needs them.
func NewUseCase(store Store, edition string, load func() ([]Municipality, error)) *UseCase {
	return &UseCase{store: store, edition: edition, load: load}
}

// Assign completes up to limit revisions. It is idempotent: an assigned
// revision is not listed again for the same edition.
func (u *UseCase) Assign(ctx context.Context, limit int) (Report, error) {
	ids, err := u.store.ListUnassignedRevisions(ctx, u.edition, limit)
	if err != nil {
		return Report{}, fmt.Errorf("list unassigned revisions: %w", err)
	}
	report := Report{Pending: len(ids)}
	if len(ids) == 0 {
		return report, nil
	}
	municipalities, err := u.load()
	if err != nil {
		return report, fmt.Errorf("load concello boundaries: %w", err)
	}
	report.Assigned, err = u.store.AssignMunicipalities(ctx, u.edition, ids, municipalities)
	if err != nil {
		return report, fmt.Errorf("assign concellos: %w", err)
	}
	return report, nil
}
