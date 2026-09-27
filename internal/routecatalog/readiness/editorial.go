package readiness

import (
	"math"
	"strings"
	"time"
)

// ValidateEditorial checks all editorial and permission criteria on a revision snapshot.
// It returns a deterministic slice of all independent blockers detected.
func ValidateEditorial(snap RevisionSnapshot, evalTime time.Time) []Blocker {
	var blockers []Blocker

	blockers = append(blockers, validateText(snap)...)
	blockers = append(blockers, validateRights(snap)...)
	blockers = append(blockers, validateReviews(snap)...)
	blockers = append(blockers, validateExpiry(snap.PermissionExpiresAt, evalTime)...)
	blockers = append(blockers, validateAscent(snap)...)
	blockers = append(blockers, validateDuration(snap)...)
	blockers = append(blockers, validatePoints(snap)...)

	return blockers
}

func validateText(snap RevisionSnapshot) []Blocker {
	var blockers []Blocker

	if isBlank(snap.NameGL) {
		blockers = append(blockers, Blocker{
			Field:   "name_gl",
			Code:    "missing",
			Message: "canonical Galician route name is required",
		})
	}
	if isBlank(snap.ShortDescriptionGL) {
		blockers = append(blockers, Blocker{
			Field:   "short_description_gl",
			Code:    "missing",
			Message: "canonical Galician short description is required",
		})
	}
	if strings.TrimSpace(snap.Source) == "" {
		blockers = append(blockers, Blocker{
			Field:   "source",
			Code:    "missing",
			Message: "route source description is required",
		})
	}
	if isBlank(snap.Author) {
		blockers = append(blockers, Blocker{
			Field:   "author",
			Code:    "missing",
			Message: "route author is required",
		})
	}

	return blockers
}

func validateRights(snap RevisionSnapshot) []Blocker {
	var blockers []Blocker

	if isBlank(snap.RightsBasis) {
		blockers = append(blockers, Blocker{
			Field:   "rights_basis",
			Code:    "missing",
			Message: "rights basis is required",
		})
	}
	if isBlank(snap.RightsDescription) {
		blockers = append(blockers, Blocker{
			Field:   "rights_description",
			Code:    "missing",
			Message: "rights description is required",
		})
	}
	if isBlank(snap.PublicAttribution) {
		blockers = append(blockers, Blocker{
			Field:   "public_attribution",
			Code:    "missing",
			Message: "public attribution text is required",
		})
	}
	if isBlank(snap.PermissionEvidenceReference) {
		blockers = append(blockers, Blocker{
			Field:   "permission_evidence_reference",
			Code:    "missing",
			Message: "permission evidence reference is required",
		})
	}

	return blockers
}

func validateReviews(snap RevisionSnapshot) []Blocker {
	var blockers []Blocker

	if snap.RightsReviewedAt == nil || snap.RightsReviewedAt.IsZero() {
		blockers = append(blockers, Blocker{
			Field:   "rights_reviewed_at",
			Code:    "missing",
			Message: "rights review date is required",
		})
	}
	if snap.RightsReviewStatus == nil || *snap.RightsReviewStatus != "permitted" {
		blockers = append(blockers, Blocker{
			Field:   "rights_review_status",
			Code:    "not_permitted",
			Message: "rights review status must be permitted",
		})
	}

	if snap.AccessReviewedAt == nil || snap.AccessReviewedAt.IsZero() {
		blockers = append(blockers, Blocker{
			Field:   "access_reviewed_at",
			Code:    "missing",
			Message: "access review date is required",
		})
	}
	if snap.AccessReviewStatus == nil || *snap.AccessReviewStatus != "permitted" {
		blockers = append(blockers, Blocker{
			Field:   "access_review_status",
			Code:    "not_permitted",
			Message: "access review status must be permitted",
		})
	}

	return blockers
}

func validateExpiry(expiresAt *time.Time, evalTime time.Time) []Blocker {
	if expiresAt == nil || expiresAt.IsZero() {
		return nil
	}
	if !evalTime.Before(*expiresAt) {
		return []Blocker{{
			Field:   "permission_expires_at",
			Code:    "expired",
			Message: "route permission has expired at evaluation time",
		}}
	}
	return nil
}

func validateAscent(snap RevisionSnapshot) []Blocker {
	if snap.CalculatedAscentMeters != nil && isFinite(*snap.CalculatedAscentMeters) {
		return nil
	}

	if snap.EditorialAscentMeters == nil {
		return []Blocker{{
			Field:   "ascent",
			Code:    "missing",
			Message: "verifiable ascent is required from GPX elevation or documented editorial ascent",
		}}
	}

	var blockers []Blocker
	val := *snap.EditorialAscentMeters
	if !isFinite(val) || val < 0 {
		blockers = append(blockers, Blocker{
			Field:   "editorial_ascent_m",
			Code:    "invalid",
			Message: "documented editorial ascent must be finite and non-negative",
		})
	}
	if isBlank(snap.EditorialAscentSource) {
		blockers = append(blockers, Blocker{
			Field:   "editorial_ascent_source",
			Code:    "missing",
			Message: "source and rationale for documented editorial ascent is required",
		})
	}

	return blockers
}

func validateDuration(snap RevisionSnapshot) []Blocker {
	if snap.IntendedDurationMinutes == nil || *snap.IntendedDurationMinutes <= 0 {
		return []Blocker{{
			Field:   "intended_duration_minutes",
			Code:    "missing",
			Message: "positive intended duration in minutes is required",
		}}
	}

	mins := *snap.IntendedDurationMinutes
	ceilingHours := int(math.Ceil(float64(mins) / 60.0))
	if ceilingHours < 1 || ceilingHours > 12 {
		return []Blocker{{
			Field:   "intended_duration_minutes",
			Code:    "out_of_range",
			Message: "intended duration ceiling must be between 1 and 12 hours",
		}}
	}

	return nil
}

func validatePoints(snap RevisionSnapshot) []Blocker {
	count := len(snap.Points)
	if count < 3 || count > 5 {
		return []Blocker{{
			Field:   "points_count",
			Code:    "invalid_count",
			Message: "route requires between 3 and 5 evaluation points",
		}}
	}

	trackLen := len(snap.Track)
	lastIdx := -1
	for i, pt := range snap.Points {
		expectedOrdinal := i + 1
		if pt.Ordinal != expectedOrdinal || pt.GPXIndex <= lastIdx || pt.GPXIndex >= trackLen {
			return []Blocker{{
				Field:   "points_order",
				Code:    "invalid_order",
				Message: "evaluation points must reference track indices in strictly increasing travel order",
			}}
		}
		lastIdx = pt.GPXIndex
	}

	return nil
}

func isBlank(s *string) bool {
	return s == nil || strings.TrimSpace(*s) == ""
}

func isFinite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
