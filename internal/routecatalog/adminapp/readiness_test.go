package adminapp

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
)

type fakeReadiness struct {
	calls  int
	input  readiness.Input
	report readiness.Report
	err    error
}

func (f *fakeReadiness) ValidateReadiness(_ context.Context, input readiness.Input) (readiness.Report, error) {
	f.calls++
	f.input = input
	return f.report, f.err
}

var readinessRouteID = uuid.MustParse("c0000000-0000-0000-0000-000000000003")

func readinessArgs() []string {
	return []string{"readiness", "--route-id", readinessRouteID.String(), "--revision", "2"}
}

func TestReadiness_BlockedReportIsASuccessfulRead(t *testing.T) {
	madrid := time.FixedZone("CEST", 2*60*60)
	now := time.Date(2026, 9, 28, 12, 30, 0, 0, madrid)
	fake := &fakeReadiness{report: readiness.Report{
		RouteID:          readinessRouteID,
		RevisionNumber:   2,
		Ready:            false,
		EvaluatedAt:      now.UTC(),
		BoundaryEdition:  "cnig-2026-07-28",
		TrackIdentity:    "sha256:abc",
		GeographicStatus: geography.NeedsReview,
		GeographicReason: geography.ReasonBoundaryUncertain,
		Affected:         "segment:4",
		Blockers: []readiness.Blocker{
			{Field: "name_gl", Code: "missing", Message: "Galician name is required"},
			{Field: "geography", Code: "boundary_uncertain", Message: "needs review\nforged: line"},
		},
	}}
	svc := services{readiness: fake, now: func() time.Time { return now }}

	var stdout, stderr bytes.Buffer
	status := run(context.Background(), readinessArgs(), &stdout, &stderr, connectWith(svc))

	if status != 0 || stderr.Len() != 0 {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
	if fake.input.RouteID != readinessRouteID || fake.input.RevisionNumber != 2 || fake.input.ManualFinding != nil {
		t.Fatalf("unexpected readiness input: %+v", fake.input)
	}
	if !fake.input.EvaluatedAt.Equal(now) || fake.input.EvaluatedAt.Location() != time.UTC {
		t.Fatalf("expected evaluation at the injected instant in UTC, got %v", fake.input.EvaluatedAt)
	}
	want := "route_id: c0000000-0000-0000-0000-000000000003\n" +
		"revision_number: 2\n" +
		"ready: false\n" +
		"evaluated_at: 2026-09-28T10:30:00Z\n" +
		"geographic_status: needs_review\n" +
		"geographic_reason: boundary_uncertain\n" +
		"boundary_edition: cnig-2026-07-28\n" +
		"track_identity: sha256:abc\n" +
		"affected: segment:4\n" +
		"blocker: field=name_gl code=missing message=Galician name is required\n" +
		"blocker: field=geography code=boundary_uncertain message=needs review\\nforged: line\n"
	if stdout.String() != want {
		t.Fatalf("unexpected readiness output:\n got %q\nwant %q", stdout.String(), want)
	}
}

func TestReadiness_ReadyReportWithoutGeographicAssessment(t *testing.T) {
	now := time.Date(2026, 9, 28, 10, 0, 0, 0, time.UTC)
	fake := &fakeReadiness{report: readiness.Report{
		RouteID: readinessRouteID, RevisionNumber: 2, Ready: true, EvaluatedAt: now,
		Blockers: []readiness.Blocker{},
	}}
	svc := services{readiness: fake, now: func() time.Time { return now }}

	var stdout, stderr bytes.Buffer
	status := run(context.Background(), readinessArgs(), &stdout, &stderr, connectWith(svc))

	if status != 0 {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
	assertContainsSubstrings(t, stdout.String(), []string{
		"ready: true\n",
		"geographic_status: absent\n",
		"geographic_reason: absent\n",
		"blockers: none\n",
	})
}

func TestReadiness_FailuresAreClassifiedWithoutLeakingCauses(t *testing.T) {
	secret := "PRIVATE_EVIDENCE postgres://u:pw@db-host/x /Users/me/route.gpx SELECT raw_gpx"
	for _, tc := range []struct {
		name   string
		err    error
		status int
		want   string
	}{
		{"not found", readiness.ErrNotFound, 2, "error: route revision not found\n"},
		{"corrupt", fmt.Errorf("%s: %w", secret, readiness.ErrCorruptData), 1, "error: stored route revision data is corrupt\n"},
		{"storage", fmt.Errorf("%s: %w", secret, readiness.ErrSnapshotUnavailable), 1, "error: could not read route revision\n"},
		{"geography", fmt.Errorf("%s: %w", secret, readiness.ErrGeographyUnavailable), 1, "error: geographic assessment failed\n"},
		{"unknown", fmt.Errorf("unexpected %s", secret), 1, "error: could not assess route readiness\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := services{readiness: &fakeReadiness{err: tc.err}, now: time.Now}
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), readinessArgs(), &stdout, &stderr, connectWith(svc))
			if status != tc.status || stderr.String() != tc.want || stdout.Len() != 0 {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}

func TestReadiness_DatabaseConfigurationErrors(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want string
	}{
		{"", "DATABASE_URL is required and must not be blank"},
		{"not-a-valid-url ::::", "invalid DATABASE_URL"},
	} {
		t.Setenv("DATABASE_URL", tc.url)
		var stdout, stderr bytes.Buffer
		status := Run(context.Background(), readinessArgs(), &stdout, &stderr)
		if status != 2 || !strings.Contains(stderr.String(), tc.want) || stdout.Len() != 0 {
			t.Fatalf("url=%q status=%d stdout=%q stderr=%q", tc.url, status, stdout.String(), stderr.String())
		}
	}
}
