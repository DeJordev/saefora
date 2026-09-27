package drafts

import (
	"math"
	"slices"
	"strings"
	"time"
)

func resolveSource(inputSource *string, currentSource string) (string, error) {
	if inputSource == nil {
		return currentSource, nil
	}
	trimmed := strings.TrimSpace(*inputSource)
	if trimmed == "" {
		return "", ErrBlankSource
	}
	return *inputSource, nil
}

func resolveTextParams(input EditInput, stored StoredRevisionForUpdate, p *UpdateEditorialParams) error {
	var err error
	if p.NameGL, err = applyTextPatch(input.NameGL, stored.NameGL); err != nil {
		return err
	}
	if p.ShortDescriptionGL, err = applyTextPatch(input.ShortDescriptionGL, stored.ShortDescriptionGL); err != nil {
		return err
	}
	if p.NameES, err = applyTextPatch(input.NameES, stored.NameES); err != nil {
		return err
	}
	if p.ShortDescriptionES, err = applyTextPatch(input.ShortDescriptionES, stored.ShortDescriptionES); err != nil {
		return err
	}

	p.SpanishReviewStatus = resolveSpanishStatus(input, stored, p.NameES, p.ShortDescriptionES)
	if p.SpanishReviewStatus != nil && *p.SpanishReviewStatus != "pending" && *p.SpanishReviewStatus != "reviewed" {
		return ErrInvalidStatus
	}
	return nil
}

func resolveRightsParams(input EditInput, stored StoredRevisionForUpdate, p *UpdateEditorialParams) error {
	var err error
	if p.Author, err = applyTextPatch(input.Author, stored.Author); err != nil {
		return err
	}
	if p.RightsBasis, err = applyControlledPatch(input.RightsBasis, stored.RightsBasis, []string{"license", "express_permission"}); err != nil {
		return err
	}
	if p.RightsDescription, err = applyTextPatch(input.RightsDescription, stored.RightsDescription); err != nil {
		return err
	}
	if p.PublicAttribution, err = applyTextPatch(input.PublicAttribution, stored.PublicAttribution); err != nil {
		return err
	}
	if p.PermissionEvidenceReference, err = applyTextPatch(input.PermissionEvidenceReference, stored.PermissionEvidenceReference); err != nil {
		return err
	}

	allowedStatuses := []string{"pending", "permitted", "denied"}
	if p.RightsReviewStatus, err = applyControlledPatch(input.RightsReviewStatus, stored.RightsReviewStatus, allowedStatuses); err != nil {
		return err
	}
	if p.AccessReviewStatus, err = applyControlledPatch(input.AccessReviewStatus, stored.AccessReviewStatus, allowedStatuses); err != nil {
		return err
	}

	p.RightsReviewedAt = applyTimePatch(input.RightsReviewedAt, stored.RightsReviewedAt)
	p.AccessReviewedAt = applyTimePatch(input.AccessReviewedAt, stored.AccessReviewedAt)
	p.PermissionExpiresAt = applyTimePatch(input.PermissionExpiresAt, stored.PermissionExpiresAt)
	return nil
}

func resolveMetricsAndPoints(input EditInput, stored StoredRevisionForUpdate, p *UpdateEditorialParams) error {
	var err error
	if p.IntendedDurationMinutes, err = resolveDuration(input.IntendedDurationMinutes, stored.IntendedDurationMinutes); err != nil {
		return err
	}
	if p.EditorialAscentMeters, p.EditorialAscentSource, err = resolveAscent(input, stored); err != nil {
		return err
	}
	p.ReplacePoints, p.Points, err = resolvePoints(input.Points, stored.RawGPX)
	return err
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
	if slices.Contains(allowed, val) {
		return &val, nil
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
		return stringPtr("pending")
	}

	if input.SpanishReviewed != nil {
		if *input.SpanishReviewed {
			return stringPtr("reviewed")
		}
		return stringPtr("pending")
	}

	if stored.SpanishReviewStatus != nil {
		return stored.SpanishReviewStatus
	}
	return stringPtr("pending")
}

func resolveDuration(patch Patch[int], current *int) (*int, error) {
	if !patch.Specified {
		return current, nil
	}
	if patch.Value == nil {
		return nil, nil
	}
	if *patch.Value <= 0 || *patch.Value > math.MaxInt32 {
		return nil, ErrInvalidDuration
	}
	return patch.Value, nil
}

func resolveAscent(input EditInput, stored StoredRevisionForUpdate) (*float64, *string, error) {
	ascent, err := parseAscentValue(input.EditorialAscentMeters, stored.EditorialAscentMeters)
	if err != nil {
		return nil, nil, err
	}

	ascentSource, err := parseAscentSource(input.EditorialAscentSource, stored.EditorialAscentSource, input.EditorialAscentMeters)
	if err != nil {
		return nil, nil, err
	}

	if (ascent == nil) != (ascentSource == nil) {
		return nil, nil, ErrInvalidAscent
	}

	return ascent, ascentSource, nil
}

func parseAscentValue(patch Patch[float64], current *float64) (*float64, error) {
	if !patch.Specified {
		return current, nil
	}
	if patch.Value == nil {
		return nil, nil
	}
	val := *patch.Value
	if val < 0 || math.IsNaN(val) || math.IsInf(val, 0) {
		return nil, ErrInvalidAscent
	}
	return &val, nil
}

func parseAscentSource(patch Patch[string], current *string, ascentPatch Patch[float64]) (*string, error) {
	if ascentPatch.Specified && ascentPatch.Value == nil {
		return nil, nil
	}
	if !patch.Specified {
		return current, nil
	}
	if patch.Value == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*patch.Value)
	if trimmed == "" {
		return nil, ErrInvalidAscent
	}
	return &trimmed, nil
}

func equalStringPtr(a, b *string) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func stringPtr(s string) *string {
	return &s
}
