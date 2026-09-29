package adminapp

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

type fakeStager struct {
	input staging.StageInput
	calls int
	err   error
}

func (f *fakeStager) Stage(_ context.Context, in staging.StageInput) (staging.Result, error) {
	f.calls++
	f.input = in
	return staging.Result{}, f.err
}

type fakePublisher struct {
	input  publication.PromoteInput
	calls  int
	result publication.Result
	err    error
}

func (f *fakePublisher) Promote(_ context.Context, in publication.PromoteInput) (publication.Result, error) {
	f.calls++
	f.input = in
	return f.result, f.err
}

func TestPublish_StagesThenReportsOrderedCommittedTargets(t *testing.T) {
	stage := &fakeStager{}
	publish := &fakePublisher{result: publication.Result{
		RouteID: reviewRouteID, RevisionNumber: 3, Decision: publication.Decision{ID: 71},
		Targets: []staging.Target{{Ordinal: 0, TargetRevision: 17}, {Ordinal: 1, TargetRevision: 29}, {Ordinal: 2, TargetRevision: 31}},
	}}
	var out, errOut bytes.Buffer
	status := run(context.Background(), decisionArgs("publish"), &out, &errOut, connectWith(services{staging: stage, publication: publish}))
	if status != 0 || errOut.Len() != 0 {
		t.Fatalf("status=%d stderr=%q", status, errOut.String())
	}
	assertPublishSuccess(t, stage, publish, out.String())
}

func assertPublishSuccess(t *testing.T, stage *fakeStager, publish *fakePublisher, output string) {
	t.Helper()
	if stage.calls != 1 || stage.input.RouteID != reviewRouteID || stage.input.RevisionNumber != 3 {
		t.Fatalf("staging call = %+v, count %d", stage.input, stage.calls)
	}
	if publish.calls != 1 || publish.input.RouteID != reviewRouteID || publish.input.RevisionNumber != 3 || publish.input.Actor != "editora" {
		t.Fatalf("publication call = %+v, count %d", publish.input, publish.calls)
	}
	want := "route_id: " + reviewRouteID.String() + "\nrevision_number: 3\nstate: published\ndecision_id: 71\ntarget_revision_id: 17\ntarget_revision_id: 29\ntarget_revision_id: 31\n"
	if output != want {
		t.Fatalf("output=%q, want %q", output, want)
	}
}

func TestPublish_StageFailureNeverPromotesOrPrintsPrivateCause(t *testing.T) {
	stage := &fakeStager{err: staging.Failure(staging.ErrRegistryFailure, errors.New("PRIVATE-EVIDENCE postgres://secret"))}
	publish := &fakePublisher{}
	var out, errOut bytes.Buffer
	status := run(context.Background(), decisionArgs("publish"), &out, &errOut, connectWith(services{staging: stage, publication: publish}))
	if status != 1 || out.Len() != 0 || publish.calls != 0 || strings.Contains(errOut.String(), "PRIVATE-EVIDENCE") || strings.Contains(errOut.String(), "secret") {
		t.Fatalf("status=%d stdout=%q stderr=%q promote calls=%d", status, out.String(), errOut.String(), publish.calls)
	}
}

func TestPublish_RepeatConfirmsOriginalDecision(t *testing.T) {
	stage := &fakeStager{err: staging.ErrPublished}
	publish := &fakePublisher{result: publication.Result{RouteID: reviewRouteID, RevisionNumber: 3, Decision: publication.Decision{ID: 71}, Targets: []staging.Target{{TargetRevision: 17}, {TargetRevision: 29}, {TargetRevision: 31}}}}
	var out, errOut bytes.Buffer
	status := run(context.Background(), decisionArgs("publish"), &out, &errOut, connectWith(services{staging: stage, publication: publish}))
	if status != 0 || publish.calls != 1 || !strings.Contains(out.String(), "decision_id: 71\n") || errOut.Len() != 0 {
		t.Fatalf("status=%d stdout=%q stderr=%q promote calls=%d", status, out.String(), errOut.String(), publish.calls)
	}
}

func TestPublish_WrongStateAndOperationalFailuresHaveSafeExitCodes(t *testing.T) {
	secret := "PRIVATE-EVIDENCE postgres://secret"
	for _, tc := range []struct {
		name        string
		stageErr    error
		publishErr  error
		wantStatus  int
		wantMessage string
	}{
		{"validated", staging.ErrWrongState, nil, 2, "cannot be published in its current state"},
		{"publication rollback", nil, publication.Failure(publication.ErrStorageFailure, errors.New(secret)), 1, "repeat the command"},
		{"staging closed", staging.ErrClosed, nil, 2, "staging is closed"},
		{"expired before staging", staging.ErrPermissionExpired, nil, 2, "permission has expired"},
		{"expired before promotion", nil, publication.ErrPermissionExpired, 2, "permission has expired"},
		{"closed before promotion", nil, publication.ErrStagingClosed, 2, "staging is closed"},
		{"publication conflict", nil, publication.ErrConflict, 2, "already public; this revision's forecast targets remain staged privately"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stage := &fakeStager{err: tc.stageErr}
			publish := &fakePublisher{err: tc.publishErr}
			var out, errOut bytes.Buffer
			status := run(context.Background(), decisionArgs("publish"), &out, &errOut, connectWith(services{staging: stage, publication: publish}))
			wantPromotes := 1
			if tc.stageErr != nil {
				wantPromotes = 0
			}
			if status != tc.wantStatus || out.Len() != 0 || publish.calls != wantPromotes || strings.Contains(errOut.String(), secret) || !strings.HasPrefix(errOut.String(), "error: ") || !strings.Contains(errOut.String(), tc.wantMessage) {
				t.Fatalf("status=%d stdout=%q stderr=%q promote calls=%d", status, out.String(), errOut.String(), publish.calls)
			}
		})
	}
}

func TestPublish_InvalidArgumentsAndHelpDoNotConnect(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		status int
	}{
		{"help", []string{"publish", "--help"}, 0},
		{"missing actor", []string{"publish", "--route-id", reviewRouteID.String(), "--revision", "3"}, 2},
		{"invalid revision", []string{"publish", "--route-id", reviewRouteID.String(), "--revision", "0", "--actor", "editora"}, 2},
		{"extra flag", decisionArgs("publish", "--finding", "x"), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			status := run(context.Background(), tc.args, &out, &errOut, refuseConnect(t))
			if status != tc.status || !strings.Contains(out.String()+errOut.String(), "Usage: admin route publish") {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, out.String(), errOut.String())
			}
		})
	}
}
