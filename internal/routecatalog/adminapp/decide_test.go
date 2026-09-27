package adminapp

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

// fakeReview records the last request and returns the configured outcome.
type fakeReview struct {
	calls      int
	validate   review.ValidateInput
	approve    review.ApproveInput
	reject     review.RejectInput
	correct    review.CorrectInput
	result     review.Result
	correction review.Correction
	err        error
}

func (f *fakeReview) Validate(_ context.Context, in review.ValidateInput) (review.Result, error) {
	f.calls++
	f.validate = in
	return f.result, f.err
}

func (f *fakeReview) Approve(_ context.Context, in review.ApproveInput) (review.Result, error) {
	f.calls++
	f.approve = in
	return f.result, f.err
}

func (f *fakeReview) Reject(_ context.Context, in review.RejectInput) (review.Result, error) {
	f.calls++
	f.reject = in
	return f.result, f.err
}

func (f *fakeReview) Correct(_ context.Context, in review.CorrectInput) (review.Correction, error) {
	f.calls++
	f.correct = in
	return f.correction, f.err
}

var (
	reviewRouteID = uuid.MustParse("f0000000-0000-0000-0000-000000000006")
	reviewNow     = time.Date(2026, 9, 28, 16, 45, 0, 0, time.FixedZone("CEST", 2*60*60))
)

func reviewServices(fake *fakeReview) services {
	return services{review: fake, now: func() time.Time { return reviewNow }}
}

func decisionArgs(command string, more ...string) []string {
	args := []string{command, "--route-id", reviewRouteID.String(), "--revision", "3", "--actor", "editora"}
	return append(args, more...)
}

func TestValidate_RecordsDecisionAtOneUTCInstant(t *testing.T) {
	fake := &fakeReview{result: review.Result{RouteID: reviewRouteID, RevisionNumber: 3, State: routecatalog.StateValidated, DecisionID: 41}}
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), decisionArgs("validate"), &stdout, &stderr, connectWith(reviewServices(fake)))

	if status != 0 || stderr.Len() != 0 {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
	want := review.ValidateInput{RouteID: reviewRouteID, RevisionNumber: 3, Actor: "editora", DecidedAt: reviewNow.UTC()}
	if !reflect.DeepEqual(fake.validate, want) || fake.validate.DecidedAt.Location() != time.UTC {
		t.Fatalf("got %+v, want %+v", fake.validate, want)
	}
	wantOut := "route_id: f0000000-0000-0000-0000-000000000006\nrevision_number: 3\nstate: validated\ndecision_id: 41\n"
	if stdout.String() != wantOut {
		t.Fatalf("got %q, want %q", stdout.String(), wantOut)
	}
}

const completeFindingJSON = `{
	"boundary_edition": "cnig-2026-07-28", "track_identity": "sha256:abc", "affected": "segment:4",
	"reviewer": "PRIVATE-REVIEWER", "reviewed_at": "2026-09-27T09:00:00+02:00",
	"evidence": "PRIVATE-EVIDENCE", "rationale": "PRIVATE-RATIONALE", "whole_route_in_galicia": true
}`

func TestValidate_PassesACompleteBoundaryFinding(t *testing.T) {
	fake := &fakeReview{result: review.Result{RouteID: reviewRouteID, RevisionNumber: 3, State: routecatalog.StateValidated, DecisionID: 42}}
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), decisionArgs("validate", "--finding", writeJSONFile(t, completeFindingJSON)), &stdout, &stderr,
		connectWith(reviewServices(fake)))

	if status != 0 {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
	want := &geography.ManualFinding{
		BoundaryEdition: "cnig-2026-07-28", TrackIdentity: "sha256:abc", Affected: "segment:4",
		Reviewer: "PRIVATE-REVIEWER", ReviewedAt: time.Date(2026, 9, 27, 7, 0, 0, 0, time.UTC),
		Evidence: "PRIVATE-EVIDENCE", Rationale: "PRIVATE-RATIONALE", WholeRouteInGalicia: true,
	}
	if !reflect.DeepEqual(fake.validate.ManualFinding, want) {
		t.Fatalf("got %+v, want %+v", fake.validate.ManualFinding, want)
	}
	assertForbiddenSubstrings(t, stdout.String()+stderr.String(), []string{"PRIVATE-"})
}

func TestValidate_RejectsIncompleteOrInvalidFindingFiles(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"missing field", `{"boundary_edition":"b","track_identity":"t","affected":"a","reviewer":"r","reviewed_at":"2026-09-27T09:00:00Z","evidence":"PRIVATE-VALUE","whole_route_in_galicia":true}`, `field "rationale" is required`},
		{"blank field", `{"boundary_edition":"b","track_identity":"t","affected":"a","reviewer":" ","reviewed_at":"2026-09-27T09:00:00Z","evidence":"e","rationale":"r","whole_route_in_galicia":true}`, `field "reviewer" is required`},
		{"missing conclusion", `{"boundary_edition":"b","track_identity":"t","affected":"a","reviewer":"r","reviewed_at":"2026-09-27T09:00:00Z","evidence":"e","rationale":"r"}`, `field "whole_route_in_galicia" is required`},
		{"time without offset", `{"boundary_edition":"b","track_identity":"t","affected":"a","reviewer":"r","reviewed_at":"2026-09-27T09:00:00","evidence":"e","rationale":"r","whole_route_in_galicia":true}`, `field "reviewed_at" must be an RFC 3339 timestamp with an offset`},
		{"unknown key", `{"boundary_edition":"b","track_identity":"t","affected":"a","reviewer":"r","reviewed_at":"2026-09-27T09:00:00Z","evidence":"e","rationale":"r","whole_route_in_galicia":true,"coordinates":"PRIVATE-VALUE"}`, `unknown field "coordinates"`},
		{"wrong type", `{"boundary_edition":"b","track_identity":"t","affected":"a","reviewer":"r","reviewed_at":"2026-09-27T09:00:00Z","evidence":"e","rationale":"r","whole_route_in_galicia":"PRIVATE-VALUE"}`, `field "whole_route_in_galicia" has the wrong type`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), decisionArgs("validate", "--finding", writeJSONFile(t, tc.body)), &stdout, &stderr, refuseConnect(t))
			if status != 2 || stderr.String() != "error: --finding: "+tc.want+"\n" || stdout.Len() != 0 {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}

func TestApprove_RecordsDecisionAndStaysPrivate(t *testing.T) {
	fake := &fakeReview{result: review.Result{RouteID: reviewRouteID, RevisionNumber: 3, State: routecatalog.StateApproved, DecisionID: 43}}
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), decisionArgs("approve"), &stdout, &stderr, connectWith(reviewServices(fake)))

	if status != 0 || stderr.Len() != 0 {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
	want := review.ApproveInput{RouteID: reviewRouteID, RevisionNumber: 3, Actor: "editora", DecidedAt: reviewNow.UTC()}
	if fake.approve != want {
		t.Fatalf("got %+v, want %+v", fake.approve, want)
	}
	if stdout.String() != "route_id: f0000000-0000-0000-0000-000000000006\nrevision_number: 3\nstate: approved\ndecision_id: 43\n" {
		t.Fatalf("unexpected output %q", stdout.String())
	}
}

func TestApprove_DoesNotAcceptAFinding(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), decisionArgs("approve", "--finding", "x.json"), &stdout, &stderr, refuseConnect(t))
	if status != 2 || stdout.Len() != 0 {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestBlockedDecisionsListEveryBlockerWithoutASuccessRecord(t *testing.T) {
	blocked := &review.BlockedError{Blockers: []readiness.Blocker{
		{Field: "public_attribution", Code: "missing", Message: "public attribution is required"},
		{Field: "duplicates", Code: "unresolved", Message: "resolve\r\nstate: approved"},
	}}
	for _, command := range []string{"validate", "approve"} {
		t.Run(command, func(t *testing.T) {
			fake := &fakeReview{err: fmt.Errorf("decide: %w", blocked)}
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), decisionArgs(command), &stdout, &stderr, connectWith(reviewServices(fake)))
			want := "error: route revision has unresolved blockers; no decision was recorded\n" +
				"blocker: field=public_attribution code=missing message=public attribution is required\n" +
				"blocker: field=duplicates code=unresolved message=resolve\\r\\nstate: approved\n"
			if status != 2 || stdout.Len() != 0 || stderr.String() != want {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}

func TestDecisionFailuresAreClassifiedWithoutLeakingCauses(t *testing.T) {
	secret := "PRIVATE-EVIDENCE postgres://u:secretpw@db-host /Users/me/PRIVATE-DIR UPDATE route_revisions \\x50524956"
	for _, tc := range []struct {
		name   string
		err    error
		status int
		want   string
	}{
		{"invalid", review.ErrInvalidInput, 2, "invalid editorial decision input"},
		{"not found", review.ErrNotFound, 2, "route revision not found"},
		{"wrong state", review.ErrWrongState, 2, "route revision state does not allow this decision"},
		{"published", review.ErrPublished, 2, "route revision is published"},
		{"consumed", review.ErrConsumed, 2, "route revision was resolved into another route"},
		{"conflict", review.Failure(review.ErrConflict, fmt.Errorf("%s", secret)), 2, "a conflicting editorial decision is already recorded; inspect the revision before retrying"},
		{"corrupt", review.Failure(review.ErrCorruptData, fmt.Errorf("%s", secret)), 1, "stored route revision data is corrupt"},
		{"storage", review.Failure(review.ErrStorageFailure, fmt.Errorf("%s", secret)), 1, "could not record editorial decision; inspect the revision before retrying"},
		{"unknown", fmt.Errorf("unexpected %s", secret), 1, "could not record editorial decision; inspect the revision before retrying"},
	} {
		for _, command := range []string{"validate", "approve"} {
			t.Run(command+"/"+tc.name, func(t *testing.T) {
				fake := &fakeReview{err: tc.err}
				var stdout, stderr bytes.Buffer
				status := run(context.Background(), decisionArgs(command), &stdout, &stderr, connectWith(reviewServices(fake)))
				if status != tc.status || stderr.String() != "error: "+tc.want+"\n" || stdout.Len() != 0 {
					t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
				}
			})
		}
	}
}
