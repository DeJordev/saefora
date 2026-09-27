package adminapp

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

func TestReject_PersistsOrderedReasonsWithoutEchoingThem(t *testing.T) {
	fake := &fakeReview{result: review.Result{RouteID: reviewRouteID, RevisionNumber: 3, State: routecatalog.StateRejected, DecisionID: 44}}
	var stdout, stderr bytes.Buffer
	args := decisionArgs("reject", "--reason", "PRIVATE-REASON-2 add attribution", "--reason", "PRIVATE-REASON-1\nfix access")

	status := run(context.Background(), args, &stdout, &stderr, connectWith(reviewServices(fake)))

	if status != 0 || stderr.Len() != 0 {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
	want := review.RejectInput{
		RouteID: reviewRouteID, RevisionNumber: 3, Actor: "editora", DecidedAt: reviewNow.UTC(),
		Reasons: []string{"PRIVATE-REASON-2 add attribution", "PRIVATE-REASON-1\nfix access"},
	}
	if !reflect.DeepEqual(fake.reject, want) {
		t.Fatalf("got %+v, want %+v", fake.reject, want)
	}
	if stdout.String() != "route_id: f0000000-0000-0000-0000-000000000006\nrevision_number: 3\nstate: rejected\ndecision_id: 44\n" {
		t.Fatalf("unexpected output %q", stdout.String())
	}
}

func TestReject_RequiresNonblankReasons(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing", decisionArgs("reject"), "--reason is required at least once"},
		{"blank", decisionArgs("reject", "--reason", "fix", "--reason", " \t"), "--reason must not be blank"},
		{"empty", decisionArgs("reject", "--reason", ""), "--reason must not be blank"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), tc.args, &stdout, &stderr, refuseConnect(t))
			if status != 2 || stdout.Len() != 0 {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
			assertContainsSubstrings(t, stderr.String(), []string{"error: " + tc.want + "\n", "Usage: admin route reject "})
		})
	}
}

func TestReject_FailuresDoNotEchoReasons(t *testing.T) {
	for _, err := range []error{
		review.ErrWrongState,
		review.Failure(review.ErrStorageFailure, fmt.Errorf("insert reasons PRIVATE-REASON")),
	} {
		fake := &fakeReview{err: err}
		var stdout, stderr bytes.Buffer
		status := run(context.Background(), decisionArgs("reject", "--reason", "PRIVATE-REASON"), &stdout, &stderr, connectWith(reviewServices(fake)))
		if status == 0 || stdout.Len() != 0 {
			t.Fatalf("status=%d stdout=%q", status, stdout.String())
		}
		assertForbiddenSubstrings(t, stderr.String(), []string{"PRIVATE-REASON"})
	}
}

func correctArgs() []string {
	return []string{"correct", "--route-id", reviewRouteID.String(), "--revision", "3"}
}

func TestCorrect_ReportsTheLinkedDraft(t *testing.T) {
	fake := &fakeReview{correction: review.Correction{RouteID: reviewRouteID, RevisionNumber: 5, SourceRevisionNumber: 3}}
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), correctArgs(), &stdout, &stderr, connectWith(reviewServices(fake)))

	if status != 0 || stderr.Len() != 0 {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
	if fake.correct != (review.CorrectInput{RouteID: reviewRouteID, RevisionNumber: 3}) {
		t.Fatalf("unexpected correction input %+v", fake.correct)
	}
	want := "route_id: f0000000-0000-0000-0000-000000000006\nsource_revision_number: 3\nrevision_number: 5\nstate: draft\n"
	if stdout.String() != want {
		t.Fatalf("got %q, want %q", stdout.String(), want)
	}
}

func TestCorrect_FailuresAreClassified(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		want   string
	}{
		{"not rejected", review.ErrWrongState, 2, "route revision state does not allow this decision"},
		{"published", review.ErrPublished, 2, "route revision is published"},
		{"not found", review.ErrNotFound, 2, "route revision not found"},
		{"storage", review.Failure(review.ErrStorageFailure, fmt.Errorf("postgres://u:secretpw@db-host")), 1, "could not prepare the correction draft; inspect the route before retrying"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeReview{err: tc.err}
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), correctArgs(), &stdout, &stderr, connectWith(reviewServices(fake)))
			if status != tc.status || stderr.String() != "error: "+tc.want+"\n" || stdout.Len() != 0 {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}
