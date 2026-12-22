package postgres

import (
	"context"
	"fmt"

	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/territory"
)

var _ territory.Store = (*Store)(nil)

// ListUnassignedRevisions returns up to limit current public revisions without
// a concello assignment for edition.
func (s *Store) ListUnassignedRevisions(ctx context.Context, edition string, limit int) ([]int64, error) {
	ids, err := generated.New(s.pool).ListUnassignedRevisions(ctx, generated.ListUnassignedRevisionsParams{BoundaryEdition: edition, RowLimit: int32(limit)})
	if err != nil {
		return nil, fmt.Errorf("list unassigned revisions: %w", err)
	}
	return ids, nil
}

// AssignMunicipalities computes and saves in one statement the concellos of
// revisionIDs under edition.
func (s *Store) AssignMunicipalities(ctx context.Context, edition string, revisionIDs []int64, municipalities []territory.Municipality) (int, error) {
	params := generated.AssignRevisionMunicipalitiesParams{BoundaryEdition: edition, RevisionIds: revisionIDs}
	for _, m := range municipalities {
		params.Codes = append(params.Codes, m.Code)
		params.Wkbs = append(params.Wkbs, m.WKB)
	}
	assigned, err := generated.New(s.pool).AssignRevisionMunicipalities(ctx, params)
	if err != nil {
		return 0, fmt.Errorf("assign revision municipalities: %w", err)
	}
	return int(assigned), nil
}
