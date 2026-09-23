package reads

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"
)

var (
	rangeFrom = time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	rangeTo   = time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)
)

func validRunRange() RunRange {
	return RunRange{Model: "WRF", Grid: "1km", Revision: 7, From: rangeFrom, To: rangeTo, Limit: MaxRunPageSize}
}

func TestRunRangeValidation(t *testing.T) {
	inside := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		edit    func(*RunRange)
		wantErr bool
	}{
		{name: "first page at the hard limit", edit: func(*RunRange) {}},
		{name: "one run per page", edit: func(q *RunRange) { q.Limit = 1 }},
		{name: "single-run range", edit: func(q *RunRange) { q.To = q.From }},
		{name: "cursor inside the range", edit: func(q *RunRange) { q.After = EncodeRunCursor(inside) }},
		{name: "cursor on the lower bound", edit: func(q *RunRange) { q.After = EncodeRunCursor(rangeFrom) }},
		{name: "cursor on the upper bound", edit: func(q *RunRange) { q.After = EncodeRunCursor(rangeTo) }},
		{name: "bounds in another zone", edit: func(q *RunRange) { q.To = rangeFrom.In(time.FixedZone("CEST", 2*60*60)) }},
		{name: "blank model", edit: func(q *RunRange) { q.Model = "" }, wantErr: true},
		{name: "blank grid", edit: func(q *RunRange) { q.Grid = "" }, wantErr: true},
		{name: "zero revision", edit: func(q *RunRange) { q.Revision = 0 }, wantErr: true},
		{name: "negative revision", edit: func(q *RunRange) { q.Revision = -1 }, wantErr: true},
		{name: "missing lower bound", edit: func(q *RunRange) { q.From = time.Time{} }, wantErr: true},
		{name: "missing upper bound", edit: func(q *RunRange) { q.To = time.Time{} }, wantErr: true},
		{name: "reversed bounds", edit: func(q *RunRange) { q.From, q.To = q.To, q.From }, wantErr: true},
		{name: "zero limit", edit: func(q *RunRange) { q.Limit = 0 }, wantErr: true},
		{name: "negative limit", edit: func(q *RunRange) { q.Limit = -1 }, wantErr: true},
		{name: "limit above the hard maximum", edit: func(q *RunRange) { q.Limit = MaxRunPageSize + 1 }, wantErr: true},
		{name: "cursor before the range", edit: func(q *RunRange) { q.After = EncodeRunCursor(rangeFrom.Add(-time.Hour)) }, wantErr: true},
		{name: "cursor after the range", edit: func(q *RunRange) { q.After = EncodeRunCursor(rangeTo.Add(time.Hour)) }, wantErr: true},
		{name: "malformed cursor", edit: func(q *RunRange) { q.After = "not a cursor!" }, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			query := validRunRange()
			test.edit(&query)
			assertValidationOutcome(t, ValidateRangeRequest(query), test.wantErr)
		})
	}
}

func TestRunRangeCursorRoundTrip(t *testing.T) {
	madrid := time.FixedZone("CEST", 2*60*60)
	run := time.Date(2026, 9, 22, 14, 0, 0, 0, madrid)

	cursor := EncodeRunCursor(run)
	got, err := DecodeRunCursor(cursor)

	if err != nil {
		t.Fatalf("decode cursor: %v", err)
	}
	if !got.Equal(run) || got.Location() != time.UTC {
		t.Fatalf("decoded = %s, want %s in UTC", got, run)
	}
}

func TestRunRangeEmptyCursorStartsTheRange(t *testing.T) {
	got, err := DecodeRunCursor("")
	if err != nil || !got.IsZero() {
		t.Fatalf("decode empty cursor = %s, %v; want zero time and no error", got, err)
	}
}

func TestRunRangeRejectsInvalidCursors(t *testing.T) {
	encode := func(raw string) RunCursor { return RunCursor(base64.RawURLEncoding.EncodeToString([]byte(raw))) }
	tests := []struct {
		name   string
		cursor RunCursor
	}{
		{name: "not base64", cursor: "%%%"},
		{name: "no version", cursor: encode("1790000000000000000")},
		{name: "unknown version", cursor: encode("v2:1790000000000000000")},
		{name: "non-numeric position", cursor: encode("v1:yesterday")},
		{name: "empty position", cursor: encode("v1:")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := DecodeRunCursor(test.cursor)
			var validation ReadValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("error = %v, want ReadValidationError", err)
			}
		})
	}
}
