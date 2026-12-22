package adminapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/reconcile"
	"github.com/DeJordev/saefora/internal/routecatalog/territory"
)

type fakeReconciler struct {
	limit  int
	calls  int
	report reconcile.Report
	err    error
}

func (f *fakeReconciler) Run(_ context.Context, limit int) (reconcile.Report, error) {
	f.calls++
	f.limit = limit
	return f.report, f.err
}

type fakeTerritory struct {
	report territory.Report
	err    error
}

func (f fakeTerritory) Assign(context.Context, int) (territory.Report, error) {
	return f.report, f.err
}

var reconcileSecret = "PRIVATE-EVIDENCE postgres://secret 42.880,-8.545"

func reconcileRun(t *testing.T, r *fakeReconciler, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	status := run(context.Background(), append([]string{"reconcile"}, args...), &out, &errOut, connectWith(services{reconcile: r, territory: fakeTerritory{}}))
	return status, out.String(), errOut.String()
}

func TestReconcile_ReportsEachRevisionAndCountsWithoutPrivateData(t *testing.T) {
	other := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	r := &fakeReconciler{report: reconcile.Report{Outcomes: []reconcile.Outcome{
		{RouteID: reviewRouteID, RevisionNumber: 3, Category: reconcile.PublicExpiry, ExpiryRecorded: true, Retired: true},
		{RouteID: other, RevisionNumber: 1, Category: reconcile.Cancelled, Retired: true},
	}}}

	status, out, errOut := reconcileRun(t, r)

	want := "revision: route_id=" + reviewRouteID.String() + " revision_number=3 category=public_expiry expiry_recorded=true target_retirement=retired\n" +
		"revision: route_id=" + other.String() + " revision_number=1 category=cancelled expiry_recorded=false target_retirement=retired\n" +
		"limit: 100\nlimit_reached: false\nprocessed: 2\nexpiries_recorded: 1\nretired: 2\npending: 0\nfailed: 0\n"
	if status != 0 || errOut != "" || out != want {
		t.Fatalf("status=%d\nstdout=%q\nstderr=%q\nwant stdout=%q", status, out, errOut, want)
	}
	if r.calls != 1 || r.limit != 100 {
		t.Fatalf("Run called %d times with limit %d, want once with the default 100", r.calls, r.limit)
	}
}

func TestReconcile_EmptyPassSucceeds(t *testing.T) {
	status, out, errOut := reconcileRun(t, &fakeReconciler{})
	if status != 0 || errOut != "" || out != "limit: 100\nlimit_reached: false\nprocessed: 0\nexpiries_recorded: 0\nretired: 0\npending: 0\nfailed: 0\n" {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, out, errOut)
	}
}

func TestReconcile_ACappedSuccessfulPassIsNotAnError(t *testing.T) {
	r := &fakeReconciler{report: reconcile.Report{Outcomes: []reconcile.Outcome{
		{RouteID: reviewRouteID, RevisionNumber: 1, Category: reconcile.Released, Retired: true},
	}}}

	status, out, errOut := reconcileRun(t, r, "--limit", "1")

	if status != 0 || errOut != "" || r.limit != 1 || !strings.Contains(out, "limit: 1\nlimit_reached: true\n") {
		t.Fatalf("status=%d limit=%d stdout=%q stderr=%q", status, r.limit, out, errOut)
	}
}

func TestReconcile_PendingOrFailedWorkIsAnOperationalFailureWithTheReportKept(t *testing.T) {
	other := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	r := &fakeReconciler{report: reconcile.Report{Outcomes: []reconcile.Outcome{
		{RouteID: reviewRouteID, RevisionNumber: 3, Category: reconcile.PublicExpiry, ExpiryRecorded: true, Problem: reconcile.RetirementPending, Err: errors.New(reconcileSecret)},
		{RouteID: other, RevisionNumber: 2, Category: reconcile.PrivateExpiry, Problem: reconcile.StorageFailure, Err: errors.New(reconcileSecret)},
		{RouteID: other, RevisionNumber: 1, Category: reconcile.Released, Retired: true},
	}}}

	status, out, errOut := reconcileRun(t, r)

	if status != 1 {
		t.Fatalf("status = %d, want 1", status)
	}
	for _, want := range []string{
		"category=public_expiry expiry_recorded=true target_retirement=pending problem=retirement_pending\n",
		"category=private_expiry expiry_recorded=false target_retirement=pending problem=storage_failure\n",
		"category=released expiry_recorded=false target_retirement=retired\n",
		"processed: 3\nexpiries_recorded: 1\nretired: 1\npending: 1\nfailed: 1\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if errOut != "error: 2 revisions failed or have pending forecast target retirement; repeat the command to retry\n" {
		t.Fatalf("stderr = %q", errOut)
	}
	if strings.Contains(out+errOut, reconcileSecret) || strings.Contains(out+errOut, "42.880") {
		t.Fatalf("output leaks private data: %q %q", out, errOut)
	}
}

func TestReconcile_AScanFailureKeepsRecordedOutcomesAndFailsSafely(t *testing.T) {
	r := &fakeReconciler{
		report: reconcile.Report{Outcomes: []reconcile.Outcome{{RouteID: reviewRouteID, RevisionNumber: 3, Category: reconcile.PublicExpiry, ExpiryRecorded: true, Retired: true}}},
		err:    errors.Join(reconcile.ErrStorageFailure, errors.New(reconcileSecret)),
	}

	status, out, errOut := reconcileRun(t, r)

	if status != 1 || !strings.Contains(out, "revision_number=3 category=public_expiry expiry_recorded=true target_retirement=retired\n") || !strings.Contains(out, "processed: 1\n") {
		t.Fatalf("status=%d stdout=%q", status, out)
	}
	if errOut != "error: reconciliation stopped before finishing; repeat the command to resume\n" || strings.Contains(errOut, reconcileSecret) {
		t.Fatalf("stderr = %q", errOut)
	}
}

func TestReconcile_InvalidLimitsAndArgumentsDoNotConnect(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"help", []string{"reconcile", "--help"}, 0},
		{"zero", []string{"reconcile", "--limit", "0"}, 2},
		{"above the bound", []string{"reconcile", "--limit", "101"}, 2},
		{"negative", []string{"reconcile", "--limit", "-1"}, 2},
		{"not an integer", []string{"reconcile", "--limit", "ten"}, 2},
		{"hexadecimal", []string{"reconcile", "--limit", "0x10"}, 2},
		{"blank", []string{"reconcile", "--limit", ""}, 2},
		{"overflow", []string{"reconcile", "--limit", "99999999999999999999"}, 2},
		{"positional", []string{"reconcile", "ten"}, 2},
		{"unknown flag", []string{"reconcile", "--route-id", "x"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			status := run(context.Background(), tc.args, &out, &errOut, refuseConnect(t))
			if status != tc.want || !strings.Contains(out.String()+errOut.String(), "Usage: admin route reconcile") {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, out.String(), errOut.String())
			}
		})
	}
}

func TestReconcile_AcceptsTheBoundsOfTheRange(t *testing.T) {
	for _, limit := range []string{"1", "100"} {
		r := &fakeReconciler{}
		if status, _, errOut := reconcileRun(t, r, "--limit", limit); status != 0 || errOut != "" || r.calls != 1 {
			t.Fatalf("limit %s: status=%d stderr=%q calls=%d", limit, status, errOut, r.calls)
		}
	}
}

func TestReconcile_ReportsConcelloAssignmentAndItsFailureWithoutItsCause(t *testing.T) {
	for name, test := range map[string]struct {
		territory fakeTerritory
		status    int
		stderr    string
	}{
		"assigned": {fakeTerritory{report: territory.Report{Pending: 2, Assigned: 2}}, 0, ""},
		"failed": {
			fakeTerritory{report: territory.Report{Pending: 2}, err: errors.New(reconcileSecret)}, 1,
			"error: concello assignment failed; repeat the command to retry\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			status := run(context.Background(), []string{"reconcile"}, &out, &errOut,
				connectWith(services{reconcile: &fakeReconciler{}, territory: test.territory}))
			want := fmt.Sprintf("territory_pending: 2\nterritory_assigned: %d\n", test.territory.report.Assigned)
			if status != test.status || errOut.String() != test.stderr || !strings.HasSuffix(out.String(), want) {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, out.String(), errOut.String())
			}
		})
	}
}
