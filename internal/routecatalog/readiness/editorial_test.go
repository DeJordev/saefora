package readiness_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
)

func ptr[T any](v T) *T { return &v }

func validSnapshot() readiness.RevisionSnapshot {
	now := time.Date(2026, 9, 27, 10, 0, 0, 0, time.UTC)
	return readiness.RevisionSnapshot{
		RouteID:                     uuid.New(),
		RevisionNumber:              1,
		Source:                      "Federación Galega de Montañismo",
		DistanceMeters:              12500,
		CalculatedAscentMeters:      ptr(450.0),
		NameGL:                      ptr("Ruta dos Muíños"),
		ShortDescriptionGL:          ptr("Fermosa ruta polos muíños fluviais."),
		Author:                      ptr("Xan de Vilar"),
		RightsBasis:                 ptr("licence"),
		RightsDescription:           ptr("CC-BY 4.0"),
		PublicAttribution:           ptr("Xan de Vilar / FGM (CC-BY 4.0)"),
		PermissionEvidenceReference: ptr("evidence-ref-12345"),
		RightsReviewedAt:            ptr(now.Add(-24 * time.Hour)),
		RightsReviewStatus:          ptr("permitted"),
		AccessReviewedAt:            ptr(now.Add(-24 * time.Hour)),
		AccessReviewStatus:          ptr("permitted"),
		IntendedDurationMinutes:     ptr(240), // 4 hours
		Track: []routecatalog.Coordinate{
			{Longitude: -8.545, Latitude: 42.880},
			{Longitude: -8.546, Latitude: 42.881},
			{Longitude: -8.547, Latitude: 42.882},
			{Longitude: -8.548, Latitude: 42.883},
			{Longitude: -8.549, Latitude: 42.884},
		},
		Points: []readiness.StoredPoint{
			{Ordinal: 0, GPXIndex: 0},
			{Ordinal: 1, GPXIndex: 2},
			{Ordinal: 2, GPXIndex: 4},
		},
	}
}

func TestValidateEditorialReadiness_Valid(t *testing.T) {
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)
	snap := validSnapshot()

	blockers := readiness.ValidateEditorial(snap, evalTime)
	if len(blockers) != 0 {
		t.Fatalf("expected 0 blockers for valid snapshot, got %d: %+v", len(blockers), blockers)
	}
}

func TestValidateEditorialReadiness_DurationBoundaries(t *testing.T) {
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		minutes     *int
		wantBlocker bool
	}{
		{name: "nil duration", minutes: nil, wantBlocker: true},
		{name: "zero duration", minutes: ptr(0), wantBlocker: true},
		{name: "negative duration", minutes: ptr(-10), wantBlocker: true},
		{name: "1 minute duration (ceil 1 hour)", minutes: ptr(1), wantBlocker: false},
		{name: "60 minutes duration (ceil 1 hour)", minutes: ptr(60), wantBlocker: false},
		{name: "720 minutes duration (ceil 12 hours)", minutes: ptr(720), wantBlocker: false},
		{name: "721 minutes duration (ceil 13 hours)", minutes: ptr(721), wantBlocker: false},
		{name: "maximum integer duration", minutes: ptr(int(^uint(0) >> 1)), wantBlocker: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			snap := validSnapshot()
			snap.IntendedDurationMinutes = tc.minutes

			blockers := readiness.ValidateEditorial(snap, evalTime)
			hasBlocker := hasFieldBlocker(blockers, "intended_duration_minutes")
			if hasBlocker != tc.wantBlocker {
				t.Fatalf("expected wantBlocker=%v, got %v (blockers: %+v)", tc.wantBlocker, hasBlocker, blockers)
			}
		})
	}
}

func TestValidateEditorialReadiness_AscentVerifiability(t *testing.T) {
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		calcAscent  *float64
		editAscent  *float64
		editSource  *string
		wantBlocker bool
		wantField   string
	}{
		{
			name:        "calculated ascent present",
			calcAscent:  ptr(350.0),
			editAscent:  nil,
			editSource:  nil,
			wantBlocker: false,
		},
		{
			name:        "calculated absent, documented editorial ascent present with source",
			calcAscent:  nil,
			editAscent:  ptr(200.0),
			editSource:  ptr("Mapa IGN 1:25000"),
			wantBlocker: false,
		},
		{
			name:        "calculated absent, documented zero ascent present with source",
			calcAscent:  nil,
			editAscent:  ptr(0.0),
			editSource:  ptr("Guía municipal de rutas chás"),
			wantBlocker: false,
		},
		{
			name:        "both absent",
			calcAscent:  nil,
			editAscent:  nil,
			editSource:  nil,
			wantBlocker: true,
			wantField:   "ascent",
		},
		{
			name:        "calculated absent, editorial ascent negative",
			calcAscent:  nil,
			editAscent:  ptr(-10.0),
			editSource:  ptr("Fonte"),
			wantBlocker: true,
			wantField:   "editorial_ascent_m",
		},
		{
			name:        "calculated absent, editorial ascent present but source empty",
			calcAscent:  nil,
			editAscent:  ptr(150.0),
			editSource:  ptr("  "),
			wantBlocker: true,
			wantField:   "editorial_ascent_source",
		},
		{
			name:        "calculated absent, editorial ascent present but source nil",
			calcAscent:  nil,
			editAscent:  ptr(150.0),
			editSource:  nil,
			wantBlocker: true,
			wantField:   "editorial_ascent_source",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			snap := validSnapshot()
			snap.CalculatedAscentMeters = tc.calcAscent
			snap.EditorialAscentMeters = tc.editAscent
			snap.EditorialAscentSource = tc.editSource

			blockers := readiness.ValidateEditorial(snap, evalTime)
			hasBlocker := false
			if tc.wantField != "" {
				hasBlocker = hasFieldBlocker(blockers, tc.wantField)
			} else {
				hasBlocker = len(blockers) > 0
			}
			if hasBlocker != tc.wantBlocker {
				t.Fatalf("expected wantBlocker=%v for %s, got %v (blockers: %+v)", tc.wantBlocker, tc.wantField, hasBlocker, blockers)
			}
		})
	}
}

func TestValidateEditorialReadiness_PermissionExpiry(t *testing.T) {
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		expiresAt   *time.Time
		wantBlocker bool
	}{
		{
			name:        "no expiry configured",
			expiresAt:   nil,
			wantBlocker: false,
		},
		{
			name:        "expiry after evaluation time",
			expiresAt:   ptr(evalTime.Add(1 * time.Second)),
			wantBlocker: false,
		},
		{
			name:        "expiry exactly at evaluation time",
			expiresAt:   ptr(evalTime),
			wantBlocker: true,
		},
		{
			name:        "expiry before evaluation time",
			expiresAt:   ptr(evalTime.Add(-1 * time.Second)),
			wantBlocker: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			snap := validSnapshot()
			snap.PermissionExpiresAt = tc.expiresAt

			blockers := readiness.ValidateEditorial(snap, evalTime)
			hasBlocker := hasFieldBlocker(blockers, "permission_expires_at")
			if hasBlocker != tc.wantBlocker {
				t.Fatalf("expected wantBlocker=%v, got %v (blockers: %+v)", tc.wantBlocker, hasBlocker, blockers)
			}
		})
	}
}

func TestValidateEditorialReadiness_RequiredFields(t *testing.T) {
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		modify    func(s *readiness.RevisionSnapshot)
		wantField string
	}{
		{
			name:      "missing name_gl",
			modify:    func(s *readiness.RevisionSnapshot) { s.NameGL = nil },
			wantField: "name_gl",
		},
		{
			name:      "blank name_gl",
			modify:    func(s *readiness.RevisionSnapshot) { s.NameGL = ptr("   ") },
			wantField: "name_gl",
		},
		{
			name:      "missing short_description_gl",
			modify:    func(s *readiness.RevisionSnapshot) { s.ShortDescriptionGL = nil },
			wantField: "short_description_gl",
		},
		{
			name:      "blank source",
			modify:    func(s *readiness.RevisionSnapshot) { s.Source = "  " },
			wantField: "source",
		},
		{
			name:      "missing author",
			modify:    func(s *readiness.RevisionSnapshot) { s.Author = nil },
			wantField: "author",
		},
		{
			name:      "missing rights_basis",
			modify:    func(s *readiness.RevisionSnapshot) { s.RightsBasis = nil },
			wantField: "rights_basis",
		},
		{
			name:      "missing rights_description",
			modify:    func(s *readiness.RevisionSnapshot) { s.RightsDescription = nil },
			wantField: "rights_description",
		},
		{
			name:      "missing public_attribution",
			modify:    func(s *readiness.RevisionSnapshot) { s.PublicAttribution = nil },
			wantField: "public_attribution",
		},
		{
			name: "missing permission_evidence_reference for licence",
			modify: func(s *readiness.RevisionSnapshot) {
				s.RightsBasis = ptr("licence")
				s.PermissionEvidenceReference = nil
			},
			wantField: "permission_evidence_reference",
		},
		{
			name: "missing permission_evidence_reference for express permission",
			modify: func(s *readiness.RevisionSnapshot) {
				s.RightsBasis = ptr("express_permission")
				s.PermissionEvidenceReference = ptr("  ")
			},
			wantField: "permission_evidence_reference",
		},
		{
			name:      "missing rights_reviewed_at",
			modify:    func(s *readiness.RevisionSnapshot) { s.RightsReviewedAt = nil },
			wantField: "rights_reviewed_at",
		},
		{
			name:      "rights_review_status pending",
			modify:    func(s *readiness.RevisionSnapshot) { s.RightsReviewStatus = ptr("pending") },
			wantField: "rights_review_status",
		},
		{
			name:      "rights_review_status denied",
			modify:    func(s *readiness.RevisionSnapshot) { s.RightsReviewStatus = ptr("denied") },
			wantField: "rights_review_status",
		},
		{
			name:      "missing access_reviewed_at",
			modify:    func(s *readiness.RevisionSnapshot) { s.AccessReviewedAt = nil },
			wantField: "access_reviewed_at",
		},
		{
			name:      "access_review_status pending",
			modify:    func(s *readiness.RevisionSnapshot) { s.AccessReviewStatus = ptr("pending") },
			wantField: "access_review_status",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			snap := validSnapshot()
			tc.modify(&snap)

			blockers := readiness.ValidateEditorial(snap, evalTime)
			if !hasFieldBlocker(blockers, tc.wantField) {
				t.Fatalf("expected blocker for field %s, got: %+v", tc.wantField, blockers)
			}
		})
	}
}

func TestValidateEditorialReadiness_PrivacyPreserved(t *testing.T) {
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)
	snap := validSnapshot()
	secretEvidence := "private-super-secret-contract-doc-id-9999"
	snap.PermissionEvidenceReference = ptr(secretEvidence)
	snap.NameGL = nil // trigger a blocker

	blockers := readiness.ValidateEditorial(snap, evalTime)
	for _, b := range blockers {
		if strings.Contains(b.Message, secretEvidence) {
			t.Fatalf("private evidence reference leaked in blocker message: %s", b.Message)
		}
	}
}

func TestValidateEditorialReadiness_SpanishContentDoesNotBlock(t *testing.T) {
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)

	variations := []struct {
		name   string
		modify func(s *readiness.RevisionSnapshot)
	}{
		{
			name: "completely absent Spanish",
			modify: func(s *readiness.RevisionSnapshot) {
				s.NameES = nil
				s.ShortDescriptionES = nil
				s.SpanishReviewStatus = nil
			},
		},
		{
			name: "incomplete Spanish (name only)",
			modify: func(s *readiness.RevisionSnapshot) {
				s.NameES = ptr("Ruta de los Molinos")
				s.ShortDescriptionES = nil
				s.SpanishReviewStatus = ptr("pending")
			},
		},
		{
			name: "complete Spanish but pending review",
			modify: func(s *readiness.RevisionSnapshot) {
				s.NameES = ptr("Ruta de los Molinos")
				s.ShortDescriptionES = ptr("Hermosa ruta.")
				s.SpanishReviewStatus = ptr("pending")
			},
		},
	}

	for _, v := range variations {
		t.Run(v.name, func(t *testing.T) {
			snap := validSnapshot()
			v.modify(&snap)

			blockers := readiness.ValidateEditorial(snap, evalTime)
			if len(blockers) != 0 {
				t.Fatalf("expected 0 blockers, got: %+v", blockers)
			}
		})
	}
}

func TestValidateEditorialReadiness_PointInvariants(t *testing.T) {
	evalTime := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		points    []readiness.StoredPoint
		wantField string
	}{
		{
			name: "less than 3 points (2 points)",
			points: []readiness.StoredPoint{
				{Ordinal: 0, GPXIndex: 0},
				{Ordinal: 1, GPXIndex: 4},
			},
			wantField: "points_count",
		},
		{
			name: "more than 5 points (6 points)",
			points: []readiness.StoredPoint{
				{Ordinal: 0, GPXIndex: 0},
				{Ordinal: 1, GPXIndex: 1},
				{Ordinal: 2, GPXIndex: 2},
				{Ordinal: 3, GPXIndex: 3},
				{Ordinal: 4, GPXIndex: 4},
				{Ordinal: 5, GPXIndex: 4},
			},
			wantField: "points_count",
		},
		{
			name: "non-strictly increasing GPX index",
			points: []readiness.StoredPoint{
				{Ordinal: 0, GPXIndex: 2},
				{Ordinal: 1, GPXIndex: 1},
				{Ordinal: 2, GPXIndex: 4},
			},
			wantField: "points_order",
		},
		{
			name: "duplicate GPX index",
			points: []readiness.StoredPoint{
				{Ordinal: 0, GPXIndex: 1},
				{Ordinal: 1, GPXIndex: 1},
				{Ordinal: 2, GPXIndex: 4},
			},
			wantField: "points_order",
		},
		{
			name: "ordinal out of order",
			points: []readiness.StoredPoint{
				{Ordinal: 1, GPXIndex: 0},
				{Ordinal: 0, GPXIndex: 2},
				{Ordinal: 2, GPXIndex: 4},
			},
			wantField: "points_order",
		},
		{
			name: "GPX index out of track range",
			points: []readiness.StoredPoint{
				{Ordinal: 0, GPXIndex: 0},
				{Ordinal: 1, GPXIndex: 2},
				{Ordinal: 2, GPXIndex: 99},
			},
			wantField: "points_order",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			snap := validSnapshot()
			snap.Points = tc.points

			blockers := readiness.ValidateEditorial(snap, evalTime)
			if !hasFieldBlocker(blockers, tc.wantField) {
				t.Fatalf("expected blocker for field %s, got: %+v", tc.wantField, blockers)
			}
		})
	}
}

func hasFieldBlocker(blockers []readiness.Blocker, field string) bool {
	for _, b := range blockers {
		if b.Field == field {
			return true
		}
	}
	return false
}
