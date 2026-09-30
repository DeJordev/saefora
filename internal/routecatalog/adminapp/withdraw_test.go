package adminapp

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
)

func withdrawArgs(more ...string) []string {
	return decisionArgs("withdraw", append([]string{"--reason", "permiso retirado por la autoria"}, more...)...)
}

func withdrawnResult(retired bool) publication.WithdrawResult {
	return publication.WithdrawResult{RouteID: reviewRouteID, RevisionNumber: 3, Decision: publication.Decision{ID: 81}, Retired: retired}
}

func TestWithdraw_ReportsTheCommittedWithdrawalWithoutTheReason(t *testing.T) {
	publish := &fakePublisher{withdrawResult: withdrawnResult(true)}
	var out, errOut bytes.Buffer
	status := run(context.Background(), withdrawArgs(), &out, &errOut, connectWith(services{publication: publish}))

	want := "route_id: " + reviewRouteID.String() + "\nrevision_number: 3\nstate: withdrawn\ndecision_id: 81\ntarget_retirement: retired\n"
	if status != 0 || errOut.Len() != 0 || out.String() != want {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, out.String(), errOut.String())
	}
	in := publish.withdrawInput
	if publish.withdrawCalls != 1 || in.RouteID != reviewRouteID || in.RevisionNumber != 3 || in.Actor != "editora" || in.Reason != "permiso retirado por la autoria" {
		t.Fatalf("withdrawal call = %+v, count %d", in, publish.withdrawCalls)
	}
}

func TestWithdraw_PendingRetirementIsACommittedSuccess(t *testing.T) {
	secret := "PRIVATE-EVIDENCE postgres://secret"
	publish := &fakePublisher{withdrawResult: withdrawnResult(false), withdrawErr: publication.Failure(publication.ErrRetirementPending, errors.New(secret))}
	var out, errOut bytes.Buffer
	status := run(context.Background(), withdrawArgs(), &out, &errOut, connectWith(services{publication: publish}))

	if status != 0 || !strings.Contains(out.String(), "state: withdrawn\n") || !strings.HasSuffix(out.String(), "target_retirement: pending\n") {
		t.Fatalf("status=%d stdout=%q", status, out.String())
	}
	want := "warning: forecast target retirement of the withdrawn revision is pending; repeat the command to retry\n"
	if errOut.String() != want {
		t.Fatalf("stderr=%q, want %q", errOut.String(), want)
	}
}

func TestWithdraw_FailuresHaveSafeMessagesAndExitCodes(t *testing.T) {
	secret := "PRIVATE-EVIDENCE postgres://secret"
	for _, tc := range []struct {
		name        string
		err         error
		wantStatus  int
		wantMessage string
	}{
		{"missing revision", publication.ErrNotFound, 2, "route revision not found"},
		{"never public", publication.ErrWrongState, 2, "route revision is not public and cannot be withdrawn"},
		{"public revision changed", publication.ErrConflict, 2, "public revision changed; inspect the route before retrying"},
		{"invalid input", publication.ErrInvalidInput, 2, "invalid route withdrawal input"},
		{"corrupt data", publication.Failure(publication.ErrCorruptData, errors.New(secret)), 1, "stored route publication data is corrupt"},
		{"storage failure", publication.Failure(publication.ErrStorageFailure, errors.New(secret)), 1, "repeat the command to confirm or retry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			publish := &fakePublisher{withdrawErr: tc.err}
			var out, errOut bytes.Buffer
			status := run(context.Background(), withdrawArgs(), &out, &errOut, connectWith(services{publication: publish}))
			if status != tc.wantStatus || out.Len() != 0 || strings.Contains(errOut.String(), secret) || strings.Contains(errOut.String(), "permiso") ||
				!strings.HasPrefix(errOut.String(), "error: ") || !strings.Contains(errOut.String(), tc.wantMessage) {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, out.String(), errOut.String())
			}
		})
	}
}

func TestWithdraw_InvalidArgumentsAndHelpDoNotConnect(t *testing.T) {
	route := reviewRouteID.String()
	for _, tc := range []struct {
		name   string
		args   []string
		status int
	}{
		{"help", []string{"withdraw", "--help"}, 0},
		{"missing reason", decisionArgs("withdraw"), 2},
		{"blank reason", decisionArgs("withdraw", "--reason", "  "), 2},
		{"missing actor", []string{"withdraw", "--route-id", route, "--revision", "3", "--reason", "x"}, 2},
		{"missing revision", []string{"withdraw", "--route-id", route, "--actor", "editora", "--reason", "x"}, 2},
		{"invalid revision", []string{"withdraw", "--route-id", route, "--revision", "0", "--actor", "editora", "--reason", "x"}, 2},
		{"invalid route", []string{"withdraw", "--route-id", "nope", "--revision", "3", "--actor", "editora", "--reason", "x"}, 2},
		{"extra flag", withdrawArgs("--finding", "x"), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			status := run(context.Background(), tc.args, &out, &errOut, refuseConnect(t))
			if status != tc.status || !strings.Contains(out.String()+errOut.String(), "Usage: admin route withdraw") {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, out.String(), errOut.String())
			}
		})
	}
}
