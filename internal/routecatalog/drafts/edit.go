package drafts

import (
	"context"
	"fmt"
	"math"

	"github.com/DeJordev/saefora/internal/routecatalog"
)

// Edit validates and applies changes to a private draft revision in place.
// Validation freezes content, so editing a validated or approved revision
// prepares a new linked draft under the same route and returns it; the
// original revision and its decisions stay intact. This is also how the
// public revision, or a withdrawn route's last public revision, starts a
// correction: its content is never changed in place. A rejected revision is
// corrected through review instead.
func (uc *UseCase) Edit(ctx context.Context, input EditInput) (Draft, error) {
	if input.RevisionNumber <= 0 || input.RevisionNumber > math.MaxInt32 {
		return Draft{}, ErrInvalidRevisionNumber
	}

	edited, err := uc.store.EditDraft(ctx, input.RouteID, input.RevisionNumber, func(stored StoredRevisionForUpdate) (UpdateEditorialParams, error) {
		derive, err := derivesNewDraft(stored.EditorialState)
		if err != nil {
			return UpdateEditorialParams{}, err
		}
		public := stored.CurrentPublicRevisionID != nil && *stored.CurrentPublicRevisionID == stored.RevisionID
		if public && !derive {
			return UpdateEditorialParams{}, ErrNotEditable
		}
		params, err := buildUpdateParams(input, stored)
		if err != nil {
			return UpdateEditorialParams{}, err
		}
		params.DeriveRevision = derive
		return params, nil
	})
	if err != nil {
		return Draft{}, fmt.Errorf("update route editorial: %w", err)
	}

	return uc.Get(ctx, input.RouteID, edited)
}

func derivesNewDraft(state routecatalog.EditorialState) (bool, error) {
	switch state {
	case routecatalog.StateDraft:
		return false, nil
	case routecatalog.StateValidated, routecatalog.StateApproved:
		return true, nil
	default:
		return false, ErrNotEditable
	}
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
