package adminapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing"
	"github.com/DeJordev/saefora/internal/routesourcing/derive"
	"github.com/DeJordev/saefora/internal/routesourcing/mdt25"
	osmapi "github.com/DeJordev/saefora/internal/routesourcing/osm"
)

type captureFake struct {
	capture   routesourcing.Capture
	requested []int64
}

func (f *captureFake) Capture(_ context.Context, ids []int64) routesourcing.Capture {
	f.requested = append(f.requested, ids...)
	return f.capture
}

type syncFake struct {
	reports []routesourcing.ScopeReport
	got     []routesourcing.Capture
}

func (f *syncFake) Run(_ context.Context, captures []routesourcing.Capture) []routesourcing.ScopeReport {
	f.got = append(f.got, captures...)
	return f.reports
}

type harness struct {
	capture  *captureFake
	sync     *syncFake
	err      error
	connects int
	released int
}

func (h *harness) connect(context.Context) (session, func(), error) {
	h.connects++
	if h.err != nil {
		return session{}, nil, h.err
	}
	return session{osm: h.capture, sync: h.sync}, func() { h.released++ }, nil
}

func (h *harness) run(args ...string) (status int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	status = run(context.Background(), args, &out, &errOut, h.connect)
	return status, out.String(), errOut.String()
}

func newHarness(reports ...routesourcing.ScopeReport) *harness {
	return &harness{capture: &captureFake{}, sync: &syncFake{reports: reports}}
}

func TestSyncRoutesValidatesArgumentsBeforeConnecting(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		status int
		want   string
	}{
		{[]string{"--help"}, 0, "Usage: admin route sync-routes --source osm"},
		{nil, 2, "error: --source is required; use --source osm until synchronization of Xunta stages is available\n"},
		{[]string{"--source", "xunta"}, 2, "error: synchronization of Xunta stages is not available yet; use --source osm"},
		{[]string{"--source", "xunta", "--dataset", "0048"}, 2, "error: synchronization of Xunta stages is not available yet"},
		{[]string{"--source", "osm", "--dataset", "0048"}, 2, "error: --dataset requires --source xunta"},
		{[]string{"--source", "wikiloc"}, 2, "error: --source must be osm or xunta"},
		{[]string{"--source", "osm", "extra"}, 2, "error: unexpected positional arguments"},
		{[]string{"--limit", "1"}, 2, "error: flag provided but not defined: -limit"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			h := newHarness()
			status, stdout, stderr := h.run(tc.args...)
			output := stdout
			if tc.status != 0 {
				output = stderr
			}
			if status != tc.status || !strings.Contains(output, tc.want) || h.connects != 0 {
				t.Fatalf("status %d, connects %d, stdout %q, stderr %q", status, h.connects, stdout, stderr)
			}
			if tc.status != 0 && (stdout != "" || !strings.Contains(stderr, "Usage: admin route sync-routes")) {
				t.Fatalf("argument error must go to stderr with usage: stdout %q, stderr %q", stdout, stderr)
			}
		})
	}
}

func TestSyncRoutesReportsConnectionFailures(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		want   string
	}{
		{errMissingDatabaseURL, 2, "error: DATABASE_URL is required and must not be blank"},
		{errInvalidDatabaseURL, 2, "error: invalid DATABASE_URL"},
		{errSyncInProgress, 1, "error: another sync-routes run for this source is in progress; retry when it finishes"},
		{errors.New("dial tcp: secret detail"), 1, "error: could not connect to database"},
	} {
		h := newHarness()
		h.err = tc.err
		status, stdout, stderr := h.run("--source", "osm")
		if status != tc.status || stdout != "" || strings.TrimSpace(stderr) != tc.want {
			t.Errorf("%v: status %d, stdout %q, stderr %q", tc.err, status, stdout, stderr)
		}
	}
}

func TestSyncRoutesPrintsTheSourceReport(t *testing.T) {
	added, withdrawn, conflict := uuid.MustParse("11111111-1111-4111-8111-111111111111"),
		uuid.MustParse("22222222-2222-4222-8222-222222222222"), uuid.MustParse("33333333-3333-4333-8333-333333333333")
	id := func(n int) syncedroute.Identity {
		return syncedroute.Identity{Provider: syncedroute.ProviderOSM, Key: fmt.Sprintf("relation/%d", n)}
	}
	capture := routesourcing.Capture{Scope: routesourcing.Scope{Provider: syncedroute.ProviderOSM}, Records: []routesourcing.CapturedRecord{
		{Record: syncedroute.Record{Identity: id(1)}, Notes: []string{`pruned dangling way 9 (6.7 m)`}},
	}}
	h := newHarness(routesourcing.ScopeReport{Scope: capture.Scope, Records: []routesourcing.RecordResult{
		{Identity: id(1), RouteID: added, Revision: 1, Outcome: routesourcing.Added},
		{Identity: id(2), Outcome: routesourcing.Omitted, Omission: &osmapi.Omission{Reason: osmapi.ReasonRefNotAdmitted, Detail: `"Ruta"`}},
		{Identity: id(3), RouteID: withdrawn, Revision: 4, Outcome: routesourcing.Withdrawn, Err: fmt.Errorf("retire: %w", staging.ErrRetirementPending)},
		{Identity: id(4), Outcome: routesourcing.Omitted, Omission: &syncedroute.OmissionError{Reason: syncedroute.ReasonDuplicate, Conflict: &duplicates.Candidate{RouteID: conflict}}},
		{Identity: id(5), Outcome: routesourcing.Failed, Err: fmt.Errorf("fetch: %w: status 503 after 3 attempts", osmapi.ErrUnavailable)},
		{Identity: id(6), Outcome: routesourcing.Omitted, Omission: fmt.Errorf("derive: %w", derive.ErrElevationUnavailable)},
		{Identity: id(7), Outcome: routesourcing.Failed, Err: errors.New("normalize: unexpected EOF")},
	}})
	h.capture.capture = capture

	status, stdout, stderr := h.run("--source", "osm")

	want := `source: osm
complete: false
record: identity=osm:relation/1 outcome=added route_id=11111111-1111-4111-8111-111111111111 revision_number=1
note: identity=osm:relation/1 text="pruned dangling way 9 (6.7 m)"
record: identity=osm:relation/2 outcome=omitted omission=ref_not_admitted
record: identity=osm:relation/3 outcome=withdrawn route_id=22222222-2222-4222-8222-222222222222 revision_number=4 problem=retirement_pending
record: identity=osm:relation/4 outcome=omitted omission=duplicate conflict_route_id=33333333-3333-4333-8333-333333333333
record: identity=osm:relation/5 outcome=failed problem=osm_unavailable
record: identity=osm:relation/6 outcome=omitted omission=elevation_unavailable
record: identity=osm:relation/7 outcome=failed problem=error
added: 1
changed: 0
unchanged: 0
withdrawn: 1
discarded: 0
omitted: 3
failed: 2
`
	if stdout != want {
		t.Fatalf("stdout:\n%s\nwant:\n%s", stdout, want)
	}
	if status != 1 || stderr != "error: 3 records failed or have pending forecast target retirement; repeat the command to retry\n" {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	if !slices.Equal(h.capture.requested, routesourcing.OSMRelations) || len(h.sync.got) != 1 || h.released != 1 {
		t.Fatalf("requested %v, synchronized %d captures, released %d", h.capture.requested, len(h.sync.got), h.released)
	}
}

func TestSyncRoutesClassifiesProblems(t *testing.T) {
	for err, want := range map[error]string{
		osmapi.ErrRelationGone:            "relation_gone",
		osmapi.ErrRelationNotFound:        "relation_not_found",
		mdt25.ErrUnavailable:              "elevation_service_unavailable",
		publication.ErrRetirementPending:  "retirement_pending",
		publication.ErrConflict:           "conflict",
		context.Canceled:                  "canceled",
		context.DeadlineExceeded:          "canceled",
		syncedroute.ErrStorageFailure:     "storage_failure",
		staging.ErrRegistryFailure:        "target_registry_failure",
		publication.ErrSyncBlocked:        "error",
		errors.Join(errors.New("x"), nil): "error",
	} {
		if got := problemCategory(fmt.Errorf("wrapped: %w", err)); got != want {
			t.Errorf("problemCategory(%v) = %q, want %q", err, got, want)
		}
	}
	for err, want := range map[error]string{
		derive.ErrInsufficientEvaluationPoints: "insufficient_evaluation_points",
		derive.ErrDurationOutOfRange:           "duration_out_of_range",
		syncedroute.ErrWithdrawn:               "withdrawn",
		publication.ErrSyncBlocked:             "sync_blocked",
		errors.New("absence is not verified"):  "unclassified",
	} {
		if got := omissionReason(fmt.Errorf("wrapped: %w", err)); got != want {
			t.Errorf("omissionReason(%v) = %q, want %q", err, got, want)
		}
	}
}

func TestSyncRoutesSucceedsWithoutUnresolvedWork(t *testing.T) {
	scope := routesourcing.Scope{Provider: syncedroute.ProviderOSM}
	identity := syncedroute.Identity{Provider: syncedroute.ProviderOSM, Key: "relation/1"}
	clean := newHarness(routesourcing.ScopeReport{Scope: scope, Records: []routesourcing.RecordResult{
		{Identity: identity, RouteID: uuid.New(), Revision: 1, Outcome: routesourcing.Unchanged},
		{Identity: identity, Outcome: routesourcing.Omitted, Omission: syncedroute.ErrWithdrawn},
	}})
	if status, stdout, stderr := clean.run("--source", "osm"); status != 0 || stderr != "" || !strings.Contains(stdout, "unchanged: 1\n") {
		t.Fatalf("status %d, stdout %q, stderr %q", status, stdout, stderr)
	}

	failed := newHarness(routesourcing.ScopeReport{Scope: scope, Records: []routesourcing.RecordResult{
		{Identity: identity, Outcome: routesourcing.Failed},
	}})
	if status, _, _ := failed.run("--source", "osm"); status != 1 {
		t.Fatalf("a failed record without a cause exits %d", status)
	}

	stopped := newHarness(routesourcing.ScopeReport{Scope: scope, Err: context.Canceled})
	status, stdout, stderr := stopped.run("--source", "osm")
	if status != 1 || !strings.HasSuffix(stdout, "failed: 0\nscope_error: canceled\n") ||
		stderr != "error: 1 records failed or have pending forecast target retirement; repeat the command to retry\n" {
		t.Fatalf("status %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}
