package adminapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

// fakeEditor serves Edit and fails the test on any other draft operation.
type fakeEditor struct {
	t      *testing.T
	calls  int
	input  drafts.EditInput
	result drafts.Draft
	err    error
}

func (f *fakeEditor) Import(context.Context, drafts.ImportInput) (drafts.ImportResult, error) {
	f.t.Fatal("edit must not import")
	return drafts.ImportResult{}, nil
}

func (f *fakeEditor) Get(context.Context, uuid.UUID, int) (drafts.Draft, error) {
	f.t.Fatal("edit must not read through Get")
	return drafts.Draft{}, nil
}

func (f *fakeEditor) Edit(_ context.Context, input drafts.EditInput) (drafts.Draft, error) {
	f.calls++
	f.input = input
	return f.result, f.err
}

var editRouteID = uuid.MustParse("d0000000-0000-0000-0000-000000000004")

func editArgs(path string) []string {
	return []string{"edit", "--route-id", editRouteID.String(), "--revision", "2", "--file", path}
}

func privateDraft(number int) drafts.Draft {
	private := func(s string) *string { return &s }
	return drafts.Draft{
		RouteID:           editRouteID,
		RevisionID:        77,
		RevisionNumber:    number,
		Source:            "PRIVATE-SOURCE",
		Track:             []routecatalog.Coordinate{{Latitude: 42.8805, Longitude: -8.5456}},
		NameGL:            private("PRIVATE-NAME"),
		Author:            private("PRIVATE-AUTHOR"),
		RightsDescription: private("PRIVATE-RIGHTS"),
	}
}

func TestEdit_AppliesPatchAndPrintsOnlyTheDraftIdentity(t *testing.T) {
	path := writeJSONFile(t, `{"name_gl":"PRIVATE-NAME","permission_evidence_reference":"PRIVATE-EVIDENCE"}`)
	fake := &fakeEditor{t: t, result: privateDraft(2)}
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), editArgs(path), &stdout, &stderr, connectWith(services{drafts: fake}))

	if status != 0 || stderr.Len() != 0 {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
	if fake.input.RouteID != editRouteID || fake.input.RevisionNumber != 2 {
		t.Fatalf("edit addressed %s/%d", fake.input.RouteID, fake.input.RevisionNumber)
	}
	if !reflect.DeepEqual(fake.input.NameGL, drafts.Set("PRIVATE-NAME")) ||
		!reflect.DeepEqual(fake.input.PermissionEvidenceReference, drafts.Set("PRIVATE-EVIDENCE")) {
		t.Fatalf("patch was not passed to the use case: %+v", fake.input)
	}
	want := "route_id: d0000000-0000-0000-0000-000000000004\nrevision_id: 77\nrevision_number: 2\nstate: draft\n"
	if stdout.String() != want {
		t.Fatalf("got %q, want %q", stdout.String(), want)
	}
}

func TestEdit_FrozenRevisionReportsTheDerivedDraft(t *testing.T) {
	path := writeJSONFile(t, `{"intended_duration_minutes": 180}`)
	fake := &fakeEditor{t: t, result: privateDraft(3)}
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), editArgs(path), &stdout, &stderr, connectWith(services{drafts: fake}))

	if status != 0 || !strings.Contains(stdout.String(), "revision_number: 3\nstate: draft\n") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestEdit_FileErrorsAreUsageErrorsWithoutPathOrContents(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"malformed", `{"name_gl": PRIVATE-VALUE`, "error: --file: malformed JSON\n"},
		{"empty patch", `{}`, "error: --file: edit file contains no editorial field\n"},
		{"wrong type", `{"author": ["PRIVATE-VALUE"]}`, "error: --file: field \"author\" must be a string or null\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeJSONFile(t, tc.body)
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), editArgs(path), &stdout, &stderr, refuseConnect(t))
			if status != 2 || stderr.String() != tc.want || stdout.Len() != 0 {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}

func TestEdit_MissingFileFlagPrintsUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), []string{"edit", "--route-id", editRouteID.String(), "--revision", "1"}, &stdout, &stderr, refuseConnect(t))
	if status != 2 || stdout.Len() != 0 {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
	assertContainsSubstrings(t, stderr.String(), []string{"error: --file is required\n", "Usage: admin route edit "})
}

func TestEdit_UseCaseErrorsAreClassifiedWithoutLeakingCauses(t *testing.T) {
	secret := "PRIVATE-EVIDENCE postgres://u:secretpw@db-host/x /Users/me/PRIVATE-DIR SELECT raw_gpx \\x5052495641544"
	for _, tc := range []struct {
		name   string
		err    error
		status int
		want   string
	}{
		{"not found", fmt.Errorf("update route editorial: %w", drafts.ErrNotFound), 2, "route revision not found"},
		{"not editable", fmt.Errorf("update route editorial: %w", drafts.ErrNotEditable), 2, "route revision is not editable in its current state"},
		{"blank source", drafts.ErrBlankSource, 2, drafts.ErrBlankSource.Error()},
		{"blank field", drafts.ErrBlankField, 2, drafts.ErrBlankField.Error()},
		{"status", drafts.ErrInvalidStatus, 2, drafts.ErrInvalidStatus.Error()},
		{"point count", drafts.ErrInvalidPointCount, 2, drafts.ErrInvalidPointCount.Error()},
		{"point order", drafts.ErrInvalidPointOrder, 2, drafts.ErrInvalidPointOrder.Error()},
		{"point range", drafts.ErrPointIndexOutOfRange, 2, drafts.ErrPointIndexOutOfRange.Error()},
		{"altitude", drafts.ErrInvalidAltitude, 2, drafts.ErrInvalidAltitude.Error()},
		{"ascent", drafts.ErrInvalidAscent, 2, drafts.ErrInvalidAscent.Error()},
		{"duration", drafts.ErrInvalidDuration, 2, drafts.ErrInvalidDuration.Error()},
		{"storage", fmt.Errorf("update route editorial: %s", secret), 1, "could not save route edit"},
		{"wrapped category text", errors.New(secret + " " + drafts.ErrBlankSource.Error()), 1, "could not save route edit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeJSONFile(t, `{"name_gl":"x"}`)
			fake := &fakeEditor{t: t, err: tc.err}
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), editArgs(path), &stdout, &stderr, connectWith(services{drafts: fake}))
			if status != tc.status || stderr.String() != "error: "+tc.want+"\n" || stdout.Len() != 0 {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}
