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
	p := UpdateEditorialParams{
		RevisionID:          stored.RevisionID,
		RightsReviewedAt:    applyTimePatch(input.RightsReviewedAt, stored.RightsReviewedAt),
		AccessReviewedAt:    applyTimePatch(input.AccessReviewedAt, stored.AccessReviewedAt),
		PermissionExpiresAt: applyTimePatch(input.PermissionExpiresAt, stored.PermissionExpiresAt),
	}

	var err error
	p.Source, err = resolveSource(input.Source, stored.Source)
	if err != nil {
		return UpdateEditorialParams{}, err
	}

	if err = populateTextAndRights(&p, input, stored); err != nil {
		return UpdateEditorialParams{}, err
	}

	if err = populateMetricsAndPoints(&p, input, stored); err != nil {
		return UpdateEditorialParams{}, err
	}

	return p, nil
}

func populateTextAndRights(p *UpdateEditorialParams, input EditInput, stored StoredRevisionForUpdate) error {
	textParams, err := buildTextAndSpanishParams(input, stored)
	if err != nil {
		return err
	}
	p.NameGL = textParams.nameGL
	p.ShortDescriptionGL = textParams.shortDescGL
	p.NameES = textParams.nameES
	p.ShortDescriptionES = textParams.shortDescES
	p.SpanishReviewStatus = textParams.spanishStatus

	rightsParams, err := buildRightsParams(input, stored)
	if err != nil {
		return err
	}
	p.Author = rightsParams.author
	p.RightsBasis = rightsParams.rightsBasis
	p.RightsDescription = rightsParams.rightsDesc
	p.PublicAttribution = rightsParams.publicAttr
	p.PermissionEvidenceReference = rightsParams.permRef

	rightsRevStatus, accessRevStatus, err := buildReviewStatusParams(input, stored)
	if err != nil {
		return err
	}
	p.RightsReviewStatus = rightsRevStatus
	p.AccessReviewStatus = accessRevStatus
	return nil
}

func populateMetricsAndPoints(p *UpdateEditorialParams, input EditInput, stored StoredRevisionForUpdate) error {
	var err error
	p.IntendedDurationMinutes, err = resolveDuration(input.IntendedDurationMinutes, stored.IntendedDurationMinutes)
	if err != nil {
		return err
	}

	p.EditorialAscentMeters, p.EditorialAscentSource, err = resolveAscent(input, stored)
	if err != nil {
		return err
	}

	p.ReplacePoints, p.Points, err = resolvePoints(input.Points, stored.RawGPX)
	if err != nil {
		return err
	}

	return nil
}
