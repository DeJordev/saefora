package drafts

import (
	"math"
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

type textAndSpanishResult struct {
	nameGL        *string
	shortDescGL   *string
	nameES        *string
	shortDescES   *string
	spanishStatus *string
}

func buildTextAndSpanishParams(input EditInput, stored StoredRevisionForUpdate) (textAndSpanishResult, error) {
	nameGL, err := applyTextPatch(input.NameGL, stored.NameGL)
	if err != nil {
		return textAndSpanishResult{}, err
	}
	shortDescGL, err := applyTextPatch(input.ShortDescriptionGL, stored.ShortDescriptionGL)
	if err != nil {
		return textAndSpanishResult{}, err
	}
	nameES, err := applyTextPatch(input.NameES, stored.NameES)
	if err != nil {
		return textAndSpanishResult{}, err
	}
	shortDescES, err := applyTextPatch(input.ShortDescriptionES, stored.ShortDescriptionES)
	if err != nil {
		return textAndSpanishResult{}, err
	}

	spanishStatus := resolveSpanishStatus(input, stored, nameES, shortDescES)
	if spanishStatus != nil && *spanishStatus != "pending" && *spanishStatus != "reviewed" {
		return textAndSpanishResult{}, ErrInvalidStatus
	}

	return textAndSpanishResult{
		nameGL:        nameGL,
		shortDescGL:   shortDescGL,
		nameES:        nameES,
		shortDescES:   shortDescES,
		spanishStatus: spanishStatus,
	}, nil
}

type rightsResult struct {
	author      *string
	rightsBasis *string
	rightsDesc  *string
	publicAttr  *string
	permRef     *string
}

func buildRightsParams(input EditInput, stored StoredRevisionForUpdate) (rightsResult, error) {
	author, err := applyTextPatch(input.Author, stored.Author)
	if err != nil {
		return rightsResult{}, err
	}
	rightsBasis, err := applyControlledPatch(input.RightsBasis, stored.RightsBasis, []string{"license", "express_permission"})
	if err != nil {
		return rightsResult{}, err
	}
	rightsDesc, err := applyTextPatch(input.RightsDescription, stored.RightsDescription)
	if err != nil {
		return rightsResult{}, err
	}
	publicAttr, err := applyTextPatch(input.PublicAttribution, stored.PublicAttribution)
	if err != nil {
		return rightsResult{}, err
	}
	permRef, err := applyTextPatch(input.PermissionEvidenceReference, stored.PermissionEvidenceReference)
	if err != nil {
		return rightsResult{}, err
	}

	return rightsResult{
		author:      author,
		rightsBasis: rightsBasis,
		rightsDesc:  rightsDesc,
		publicAttr:  publicAttr,
		permRef:     permRef,
	}, nil
}

func buildReviewStatusParams(input EditInput, stored StoredRevisionForUpdate) (*string, *string, error) {
	allowed := []string{"pending", "permitted", "denied"}
	rightsStatus, err := applyControlledPatch(input.RightsReviewStatus, stored.RightsReviewStatus, allowed)
	if err != nil {
		return nil, nil, err
	}
	accessStatus, err := applyControlledPatch(input.AccessReviewStatus, stored.AccessReviewStatus, allowed)
	if err != nil {
		return nil, nil, err
	}
	return rightsStatus, accessStatus, nil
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
	ascent, err := parseAscentValue(input.EditorialAscentMeters, stored.EditorialAscentMeters)
	if err != nil {
		return nil, nil, err
	}

	ascentSource, err := parseAscentSource(input.EditorialAscentSource, stored.EditorialAscentSource, input.EditorialAscentMeters)
	if err != nil {
		return nil, nil, err
	}

	if (ascent != nil && (ascentSource == nil || *ascentSource == "")) || (ascent == nil && ascentSource != nil) {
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
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
