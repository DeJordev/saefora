package drafts

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

// Patch represents an optional field in an edit request.
// If Specified is false, the field is omitted (keep existing value).
// If Specified is true and Value is nil, the field is cleared to null.
// If Specified is true and Value is non-nil, the field is set to *Value.
type Patch[T any] struct {
	Specified bool
	Value     *T
}

// Keep returns an omitted patch that leaves the stored value unchanged.
func Keep[T any]() Patch[T] { return Patch[T]{Specified: false} }

// Clear returns a patch that explicitly clears the optional field.
func Clear[T any]() Patch[T] { return Patch[T]{Specified: true, Value: nil} }

// Set returns a patch that sets the field to val.
func Set[T any](val T) Patch[T] { return Patch[T]{Specified: true, Value: &val} }

// EditorialAltitude provides a finite, non-negative replacement altitude and its rationale.
type EditorialAltitude struct {
	AltitudeMeters float64
	Source         string
}

// PointSelection specifies a GPX track point by index and optional editorial altitude.
type PointSelection struct {
	GPXIndex          int
	EditorialAltitude *EditorialAltitude
}

// EditInput carries the fields to update on an existing private draft revision.
type EditInput struct {
	RouteID        uuid.UUID
	RevisionNumber int

	Source *string

	NameGL             Patch[string]
	ShortDescriptionGL Patch[string]
	NameES             Patch[string]
	ShortDescriptionES Patch[string]
	SpanishReviewed    *bool

	Author                      Patch[string]
	RightsBasis                 Patch[string]
	RightsDescription           Patch[string]
	PublicAttribution           Patch[string]
	PermissionEvidenceReference Patch[string]
	RightsReviewedAt            Patch[time.Time]
	RightsReviewStatus          Patch[string]
	AccessReviewedAt            Patch[time.Time]
	AccessReviewStatus          Patch[string]
	PermissionExpiresAt         Patch[time.Time]

	IntendedDurationMinutes Patch[int]
	EditorialAscentMeters   Patch[float64]
	EditorialAscentSource   Patch[string]

	Points *[]PointSelection
}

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
	source := stored.Source
	if input.Source != nil {
		trimmed := strings.TrimSpace(*input.Source)
		if trimmed == "" {
			return UpdateEditorialParams{}, ErrBlankSource
		}
		source = *input.Source
	}

	nameGL, err := applyTextPatch(input.NameGL, stored.NameGL)
	if err != nil {
		return UpdateEditorialParams{}, err
	}
	shortDescGL, err := applyTextPatch(input.ShortDescriptionGL, stored.ShortDescriptionGL)
	if err != nil {
		return UpdateEditorialParams{}, err
	}
	nameES, err := applyTextPatch(input.NameES, stored.NameES)
	if err != nil {
		return UpdateEditorialParams{}, err
	}
	shortDescES, err := applyTextPatch(input.ShortDescriptionES, stored.ShortDescriptionES)
	if err != nil {
		return UpdateEditorialParams{}, err
	}

	spanishStatus := resolveSpanishStatus(input, stored, nameES, shortDescES)
	if spanishStatus != nil && *spanishStatus != "pending" && *spanishStatus != "reviewed" {
		return UpdateEditorialParams{}, ErrInvalidStatus
	}

	author, err := applyTextPatch(input.Author, stored.Author)
	if err != nil {
		return UpdateEditorialParams{}, err
	}
	rightsBasis, err := applyControlledPatch(input.RightsBasis, stored.RightsBasis, []string{"license", "express_permission"})
	if err != nil {
		return UpdateEditorialParams{}, err
	}
	rightsDesc, err := applyTextPatch(input.RightsDescription, stored.RightsDescription)
	if err != nil {
		return UpdateEditorialParams{}, err
	}
	publicAttr, err := applyTextPatch(input.PublicAttribution, stored.PublicAttribution)
	if err != nil {
		return UpdateEditorialParams{}, err
	}
	permRef, err := applyTextPatch(input.PermissionEvidenceReference, stored.PermissionEvidenceReference)
	if err != nil {
		return UpdateEditorialParams{}, err
	}

	rightsRevStatus, err := applyControlledPatch(input.RightsReviewStatus, stored.RightsReviewStatus, []string{"pending", "permitted", "denied"})
	if err != nil {
		return UpdateEditorialParams{}, err
	}
	accessRevStatus, err := applyControlledPatch(input.AccessReviewStatus, stored.AccessReviewStatus, []string{"pending", "permitted", "denied"})
	if err != nil {
		return UpdateEditorialParams{}, err
	}

	rightsRevAt := applyTimePatch(input.RightsReviewedAt, stored.RightsReviewedAt)
	accessRevAt := applyTimePatch(input.AccessReviewedAt, stored.AccessReviewedAt)
	permExpiresAt := applyTimePatch(input.PermissionExpiresAt, stored.PermissionExpiresAt)

	duration, err := resolveDuration(input.IntendedDurationMinutes, stored.IntendedDurationMinutes)
	if err != nil {
		return UpdateEditorialParams{}, err
	}

	ascent, ascentSource, err := resolveAscent(input, stored)
	if err != nil {
		return UpdateEditorialParams{}, err
	}

	replacePoints, points, err := resolvePoints(input.Points, stored.RawGPX)
	if err != nil {
		return UpdateEditorialParams{}, err
	}

	return UpdateEditorialParams{
		RevisionID:                  stored.RevisionID,
		Source:                      source,
		NameGL:                      nameGL,
		ShortDescriptionGL:          shortDescGL,
		NameES:                      nameES,
		ShortDescriptionES:          shortDescES,
		SpanishReviewStatus:         spanishStatus,
		Author:                      author,
		RightsBasis:                 rightsBasis,
		RightsDescription:           rightsDesc,
		PublicAttribution:           publicAttr,
		PermissionEvidenceReference: permRef,
		RightsReviewedAt:            rightsRevAt,
		RightsReviewStatus:          rightsRevStatus,
		AccessReviewedAt:            accessRevAt,
		AccessReviewStatus:          accessRevStatus,
		PermissionExpiresAt:         permExpiresAt,
		IntendedDurationMinutes:     duration,
		EditorialAscentMeters:       ascent,
		EditorialAscentSource:       ascentSource,
		ReplacePoints:               replacePoints,
		Points:                      points,
	}, nil
}

func applyTextPatch(patch Patch[string], current *string) (*string, error) {
	if !patch.Specified {
		return current, nil
	}
	if patch.Value == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*patch.Value)
	if trimmed == "" {
		return nil, ErrBlankField
	}
	return &trimmed, nil
}

func applyControlledPatch(patch Patch[string], current *string, allowed []string) (*string, error) {
	if !patch.Specified {
		return current, nil
	}
	if patch.Value == nil {
		return nil, nil
	}
	val := strings.TrimSpace(*patch.Value)
	for _, a := range allowed {
		if val == a {
			return &val, nil
		}
	}
	return nil, ErrInvalidStatus
}

func applyTimePatch(patch Patch[time.Time], current *time.Time) *time.Time {
	if !patch.Specified {
		return current
	}
	return patch.Value
}

func resolveSpanishStatus(input EditInput, stored StoredRevisionForUpdate, nameES, shortDescES *string) *string {
	if nameES == nil && shortDescES == nil {
		return nil
	}

	spanishChanged := (input.NameES.Specified && !equalStringPtr(nameES, stored.NameES)) ||
		(input.ShortDescriptionES.Specified && !equalStringPtr(shortDescES, stored.ShortDescriptionES))

	if spanishChanged {
		pending := "pending"
		return &pending
	}

	if input.SpanishReviewed != nil {
		var status string
		if *input.SpanishReviewed {
			status = "reviewed"
		} else {
			status = "pending"
		}
		return &status
	}

	if stored.SpanishReviewStatus != nil {
		return stored.SpanishReviewStatus
	}
	pending := "pending"
	return &pending
}

func resolveDuration(patch Patch[int], current *int) (*int, error) {
	if !patch.Specified {
		return current, nil
	}
	if patch.Value == nil {
		return nil, nil
	}
	if *patch.Value <= 0 {
		return nil, ErrInvalidDuration
	}
	return patch.Value, nil
}

func resolveAscent(input EditInput, stored StoredRevisionForUpdate) (*float64, *string, error) {
	ascent := stored.EditorialAscentMeters
	ascentSource := stored.EditorialAscentSource

	if input.EditorialAscentMeters.Specified {
		if input.EditorialAscentMeters.Value == nil {
			ascent = nil
			ascentSource = nil
		} else {
			val := *input.EditorialAscentMeters.Value
			if val < 0 || math.IsNaN(val) || math.IsInf(val, 0) {
				return nil, nil, ErrInvalidAscent
			}
			ascent = &val
		}
	}

	if input.EditorialAscentSource.Specified {
		if input.EditorialAscentSource.Value == nil {
			ascentSource = nil
		} else {
			trimmed := strings.TrimSpace(*input.EditorialAscentSource.Value)
			if trimmed == "" {
				return nil, nil, ErrInvalidAscent
			}
			ascentSource = &trimmed
		}
	}

	if ascent != nil && (ascentSource == nil || *ascentSource == "") {
		return nil, nil, ErrInvalidAscent
	}
	if ascent == nil && ascentSource != nil {
		return nil, nil, ErrInvalidAscent
	}

	return ascent, ascentSource, nil
}

func resolvePoints(selections *[]PointSelection, rawGPX []byte) (bool, []StoredPoint, error) {
	if selections == nil {
		return false, nil, nil
	}

	pts := *selections
	if len(pts) > 5 {
		return false, nil, ErrInvalidPointCount
	}

	track, err := gpx.Parse(rawGPX)
	if err != nil {
		return false, nil, fmt.Errorf("parse raw gpx for point validation: %w", err)
	}

	storedPoints := make([]StoredPoint, len(pts))
	for i, p := range pts {
		if p.GPXIndex < 0 || p.GPXIndex >= len(track.Points) {
			return false, nil, ErrPointIndexOutOfRange
		}
		if i > 0 && p.GPXIndex <= pts[i-1].GPXIndex {
			return false, nil, ErrInvalidPointOrder
		}

		sp := StoredPoint{
			Ordinal:            i,
			GPXIndex:           p.GPXIndex,
			GPXElevationMeters: track.Points[p.GPXIndex].Elevation,
		}

		if p.EditorialAltitude != nil {
			alt := p.EditorialAltitude.AltitudeMeters
			if alt < 0 || math.IsNaN(alt) || math.IsInf(alt, 0) {
				return false, nil, ErrInvalidAltitude
			}
			trimmedSource := strings.TrimSpace(p.EditorialAltitude.Source)
			if trimmedSource == "" {
				return false, nil, ErrInvalidAltitude
			}
			sp.EditorialAltitudeMeters = &alt
			sp.EditorialAltitudeSource = &trimmedSource
		}

		storedPoints[i] = sp
	}

	return true, storedPoints, nil
}

func equalStringPtr(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
