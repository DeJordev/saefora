package geography

import (
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

func TestSelectPointsRequiresValidIncreasingIndices(t *testing.T) {
	track := gpx.Track{Points: []gpx.Point{
		{Latitude: 42.1, Longitude: -8.1},
		{Latitude: 42.2, Longitude: -8.2},
		{Latitude: 42.3, Longitude: -8.3},
	}}
	tests := []struct {
		name    string
		indices []int
		want    []gpx.Point
		wantErr bool
	}{
		{name: "empty selection is valid", indices: []int{}},
		{name: "retains original order", indices: []int{0, 2}, want: []gpx.Point{track.Points[0], track.Points[2]}},
		{name: "negative index", indices: []int{-1}, wantErr: true},
		{name: "index after track", indices: []int{3}, wantErr: true},
		{name: "duplicate index", indices: []int{1, 1}, wantErr: true},
		{name: "decreasing order", indices: []int{2, 1}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectPoints(track, tt.indices)
			if (err != nil) != tt.wantErr {
				t.Fatalf("selectPoints() error = %v, wantErr %t", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("selectPoints() returned %d points, want %d", len(got), len(tt.want))
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("selected point %d = %#v, want original point %#v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestResolveManualFindingRequiresMatchingReasonedEvidence(t *testing.T) {
	finding := Result{
		Status:          NeedsReview,
		BoundaryEdition: BoundaryEdition,
		TrackIdentity:   "track-sha256",
		Affected:        "segment:3,point:4",
	}
	base := ManualFinding{
		BoundaryEdition:     BoundaryEdition,
		TrackIdentity:       finding.TrackIdentity,
		Affected:            finding.Affected,
		Reviewer:            "editor-1",
		ReviewedAt:          time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC),
		Evidence:            "boundary review note 12",
		Rationale:           "Checked the complete route against the municipal record.",
		WholeRouteInGalicia: true,
	}
	tests := []struct {
		name string
		edit func(*ManualFinding)
		want Status
	}{
		{name: "complete affirmative finding", want: Eligible},
		{name: "negative finding", edit: func(f *ManualFinding) { f.WholeRouteInGalicia = false }, want: Ineligible},
		{name: "missing reviewer", edit: func(f *ManualFinding) { f.Reviewer = " " }, want: NeedsReview},
		{name: "missing review time", edit: func(f *ManualFinding) { f.ReviewedAt = time.Time{} }, want: NeedsReview},
		{name: "missing evidence", edit: func(f *ManualFinding) { f.Evidence = "" }, want: NeedsReview},
		{name: "missing rationale", edit: func(f *ManualFinding) { f.Rationale = "" }, want: NeedsReview},
		{name: "different track", edit: func(f *ManualFinding) { f.TrackIdentity = "another-track" }, want: NeedsReview},
		{name: "different boundary edition", edit: func(f *ManualFinding) { f.BoundaryEdition = "other-edition" }, want: NeedsReview},
		{name: "different affected portion", edit: func(f *ManualFinding) { f.Affected = "segment:2" }, want: NeedsReview},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			manual := base
			if tt.edit != nil {
				tt.edit(&manual)
			}
			got, _ := resolveManual(finding, &manual)
			if got != tt.want {
				t.Fatalf("resolveManual() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestVerifyBoundaryRejectsMissingOrCorruptData(t *testing.T) {
	for name, data := range map[string][]byte{
		"missing": nil,
		"corrupt": []byte("not the pinned Galicia boundary"),
	} {
		t.Run(name, func(t *testing.T) {
			if err := verifyBoundary(data); err == nil {
				t.Fatal("verifyBoundary() accepted unavailable or corrupt data")
			}
		})
	}
}
