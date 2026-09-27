package adminapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

var errEmptyEditPatch = errors.New("edit file contains no editorial field")

// patchField decodes one JSON value into its drafts.EditInput field.
type patchField func(key string, raw json.RawMessage, in *drafts.EditInput) error

// editPatchFields maps every accepted editorial key to its decoder. A key
// that is absent from the file leaves the corresponding field unchanged.
var editPatchFields = map[string]patchField{
	"source":                        sourceField,
	"name_gl":                       textField(func(in *drafts.EditInput) *drafts.Patch[string] { return &in.NameGL }),
	"short_description_gl":          textField(func(in *drafts.EditInput) *drafts.Patch[string] { return &in.ShortDescriptionGL }),
	"name_es":                       textField(func(in *drafts.EditInput) *drafts.Patch[string] { return &in.NameES }),
	"short_description_es":          textField(func(in *drafts.EditInput) *drafts.Patch[string] { return &in.ShortDescriptionES }),
	"author":                        textField(func(in *drafts.EditInput) *drafts.Patch[string] { return &in.Author }),
	"rights_basis":                  textField(func(in *drafts.EditInput) *drafts.Patch[string] { return &in.RightsBasis }),
	"rights_description":            textField(func(in *drafts.EditInput) *drafts.Patch[string] { return &in.RightsDescription }),
	"public_attribution":            textField(func(in *drafts.EditInput) *drafts.Patch[string] { return &in.PublicAttribution }),
	"permission_evidence_reference": textField(func(in *drafts.EditInput) *drafts.Patch[string] { return &in.PermissionEvidenceReference }),
	"rights_review_status":          textField(func(in *drafts.EditInput) *drafts.Patch[string] { return &in.RightsReviewStatus }),
	"access_review_status":          textField(func(in *drafts.EditInput) *drafts.Patch[string] { return &in.AccessReviewStatus }),
	"editorial_ascent_source":       textField(func(in *drafts.EditInput) *drafts.Patch[string] { return &in.EditorialAscentSource }),
	"rights_reviewed_at":            timeField(func(in *drafts.EditInput) *drafts.Patch[time.Time] { return &in.RightsReviewedAt }),
	"access_reviewed_at":            timeField(func(in *drafts.EditInput) *drafts.Patch[time.Time] { return &in.AccessReviewedAt }),
	"permission_expires_at":         timeField(func(in *drafts.EditInput) *drafts.Patch[time.Time] { return &in.PermissionExpiresAt }),
	"intended_duration_minutes": valueField("an integer", func(in *drafts.EditInput) *drafts.Patch[int] {
		return &in.IntendedDurationMinutes
	}),
	"editorial_ascent_meters": valueField("a number", func(in *drafts.EditInput) *drafts.Patch[float64] {
		return &in.EditorialAscentMeters
	}),
	"spanish_reviewed": spanishReviewedField,
	"points":           pointsField,
}

// readEditPatch reads the partial editorial update in the local JSON file at
// path. It checks only JSON shape and types; editorial rules stay with the
// drafts use case.
func readEditPatch(path string) (drafts.EditInput, error) {
	var fields map[string]json.RawMessage
	if err := readJSONFile(path, &fields); err != nil {
		return drafts.EditInput{}, err
	}
	if len(fields) == 0 {
		return drafts.EditInput{}, errEmptyEditPatch
	}

	var in drafts.EditInput
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		decode, ok := editPatchFields[key]
		if !ok {
			return drafts.EditInput{}, fmt.Errorf("unknown field %s", strconv.Quote(key))
		}
		if err := decode(key, fields[key], &in); err != nil {
			return drafts.EditInput{}, err
		}
	}
	return in, nil
}

func sourceField(key string, raw json.RawMessage, in *drafts.EditInput) error {
	var source string
	if isJSONNull(raw) || json.Unmarshal(raw, &source) != nil {
		return fieldError(key, "must be a string")
	}
	in.Source = &source
	return nil
}

func textField(field func(*drafts.EditInput) *drafts.Patch[string]) patchField {
	return valueField("a string", field)
}

// valueField decodes a JSON value of the described kind, or null to clear.
func valueField[T any](kind string, field func(*drafts.EditInput) *drafts.Patch[T]) patchField {
	return func(key string, raw json.RawMessage, in *drafts.EditInput) error {
		if isJSONNull(raw) {
			*field(in) = drafts.Clear[T]()
			return nil
		}
		var value T
		if json.Unmarshal(raw, &value) != nil {
			return fieldError(key, "must be "+kind+" or null")
		}
		*field(in) = drafts.Set(value)
		return nil
	}
}

func timeField(field func(*drafts.EditInput) *drafts.Patch[time.Time]) patchField {
	return func(key string, raw json.RawMessage, in *drafts.EditInput) error {
		if isJSONNull(raw) {
			*field(in) = drafts.Clear[time.Time]()
			return nil
		}
		instant, err := parseJSONTimestamp(raw)
		if err != nil {
			return fieldError(key, "must be an RFC 3339 timestamp with an offset, or null")
		}
		*field(in) = drafts.Set(instant)
		return nil
	}
}

func spanishReviewedField(key string, raw json.RawMessage, in *drafts.EditInput) error {
	var reviewed bool
	if isJSONNull(raw) || json.Unmarshal(raw, &reviewed) != nil {
		return fieldError(key, "must be a boolean")
	}
	in.SpanishReviewed = &reviewed
	return nil
}

// jsonPoint is one ordered evaluation point in an edit file.
type jsonPoint struct {
	GPXIndex          *int `json:"gpx_index"`
	EditorialAltitude *struct {
		AltitudeMeters *float64 `json:"altitude_meters"`
		Source         *string  `json:"source"`
	} `json:"editorial_altitude"`
}

func pointsField(key string, raw json.RawMessage, in *drafts.EditInput) error {
	var items []json.RawMessage
	if isJSONNull(raw) || json.Unmarshal(raw, &items) != nil {
		return fieldError(key, "must be an array")
	}
	points := make([]drafts.PointSelection, 0, len(items))
	for i, item := range items {
		point, err := decodePoint(item)
		if err != nil {
			return fmt.Errorf("points[%d]: %w", i, err)
		}
		points = append(points, point)
	}
	in.Points = &points
	return nil
}

func decodePoint(raw json.RawMessage) (drafts.PointSelection, error) {
	var p jsonPoint
	if err := decodeStrictJSON(raw, &p); err != nil {
		return drafts.PointSelection{}, err
	}
	if p.GPXIndex == nil {
		return drafts.PointSelection{}, fieldError("gpx_index", "is required")
	}
	selection := drafts.PointSelection{GPXIndex: *p.GPXIndex}
	if alt := p.EditorialAltitude; alt != nil {
		if alt.AltitudeMeters == nil {
			return drafts.PointSelection{}, fieldError("editorial_altitude.altitude_meters", "is required")
		}
		if alt.Source == nil {
			return drafts.PointSelection{}, fieldError("editorial_altitude.source", "is required")
		}
		selection.EditorialAltitude = &drafts.EditorialAltitude{AltitudeMeters: *alt.AltitudeMeters, Source: *alt.Source}
	}
	return selection, nil
}

// parseJSONTimestamp accepts an RFC 3339 JSON string with an explicit offset
// and returns the instant in UTC.
func parseJSONTimestamp(raw json.RawMessage) (time.Time, error) {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return time.Time{}, err
	}
	instant, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}, err
	}
	return instant.UTC(), nil
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func fieldError(key, problem string) error {
	return fmt.Errorf("field %s %s", strconv.Quote(key), problem)
}
