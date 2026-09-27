package adminapp

import (
	"encoding/json"
	"strings"

	"github.com/DeJordev/saefora/internal/routecatalog/geography"
)

// findingFile is the complete manual boundary finding accepted by validate.
// Its first three fields come from `readiness` for the exact revision.
type findingFile struct {
	BoundaryEdition     *string          `json:"boundary_edition"`
	TrackIdentity       *string          `json:"track_identity"`
	Affected            *string          `json:"affected"`
	Reviewer            *string          `json:"reviewer"`
	ReviewedAt          *json.RawMessage `json:"reviewed_at"`
	Evidence            *string          `json:"evidence"`
	Rationale           *string          `json:"rationale"`
	WholeRouteInGalicia *bool            `json:"whole_route_in_galicia"`
}

// readManualFinding decodes the finding at path. Every field is required and
// text fields must not be blank; whether the finding applies to the revision
// is decided by the review use case.
func readManualFinding(path string) (*geography.ManualFinding, error) {
	var file findingFile
	if err := readJSONFile(path, &file); err != nil {
		return nil, err
	}
	for _, field := range []struct {
		key   string
		value *string
	}{
		{"boundary_edition", file.BoundaryEdition}, {"track_identity", file.TrackIdentity},
		{"affected", file.Affected}, {"reviewer", file.Reviewer},
		{"evidence", file.Evidence}, {"rationale", file.Rationale},
	} {
		if field.value == nil || strings.TrimSpace(*field.value) == "" {
			return nil, fieldError(field.key, "is required")
		}
	}
	if file.ReviewedAt == nil {
		return nil, fieldError("reviewed_at", "is required")
	}
	reviewedAt, err := parseJSONTimestamp(*file.ReviewedAt)
	if err != nil {
		return nil, fieldError("reviewed_at", "must be an RFC 3339 timestamp with an offset")
	}
	if file.WholeRouteInGalicia == nil {
		return nil, fieldError("whole_route_in_galicia", "is required")
	}
	return &geography.ManualFinding{
		BoundaryEdition:     *file.BoundaryEdition,
		TrackIdentity:       *file.TrackIdentity,
		Affected:            *file.Affected,
		Reviewer:            *file.Reviewer,
		ReviewedAt:          reviewedAt,
		Evidence:            *file.Evidence,
		Rationale:           *file.Rationale,
		WholeRouteInGalicia: *file.WholeRouteInGalicia,
	}, nil
}
