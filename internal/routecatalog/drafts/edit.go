package drafts

import (
	"context"
	"fmt"
	"math"
)

// Edit validates and applies changes to a private draft revision.
func (uc *UseCase) Edit(ctx context.Context, input EditInput) (Draft, error) {
	if input.RevisionNumber <= 0 || input.RevisionNumber > math.MaxInt32 {
		return Draft{}, ErrInvalidRevisionNumber
	}

	stored, err := uc.store.GetDraftForUpdate(ctx, input.RouteID, input.RevisionNumber)
	if err != nil {
		return Draft{}, err
	}

	if stored.CurrentPublicRevisionID != nil && *stored.CurrentPublicRevisionID == stored.RevisionID {
		return Draft{}, ErrNotEditable
	}

	params, err := buildUpdateParams(input, stored)
	if err != nil {
		return Draft{}, err
	}

	if err := uc.store.UpdateEditorial(ctx, params); err != nil {
		return Draft{}, fmt.Errorf("update route editorial: %w", err)
	}

	return uc.Get(ctx, input.RouteID, input.RevisionNumber)
}

func buildUpdateParams(input EditInput, stored StoredRevisionForUpdate) (UpdateEditorialParams, error) {
	source, err := resolveSource(input.Source, stored.Source)
	if err != nil {
		return UpdateEditorialParams{}, err
	}

	p := UpdateEditorialParams{
		RevisionID: stored.RevisionID,
		Source:     source,
	}

	if err := resolveTextParams(input, stored, &p); err != nil {
		return UpdateEditorialParams{}, err
	}
	if err := resolveRightsParams(input, stored, &p); err != nil {
		return UpdateEditorialParams{}, err
	}
	if err := resolveMetricsAndPoints(input, stored, &p); err != nil {
		return UpdateEditorialParams{}, err
	}

	return p, nil
}
