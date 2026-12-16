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
	xuntaapi "github.com/DeJordev/saefora/internal/routesourcing/xunta"
)

type captureFake struct {
	capture routesourcing.Capture
	checks  []routesourcing.AbsenceCheck
	events  *[]string
}

func (f *captureFake) Capture(_ context.Context, check routesourcing.AbsenceCheck) routesourcing.Capture {
	*f.events = append(*f.events, "capture osm")
	f.checks = append(f.checks, check)
	return f.capture
}

// xuntaFake returns the capture set for a dataset, or a complete empty one.
type xuntaFake struct {
	captures map[string]routesourcing.Capture
	events   *[]string
	cancel   context.CancelFunc
}

func (f *xuntaFake) Capture(_ context.Context, dataset string) routesourcing.Capture {
	*f.events = append(*f.events, "capture xunta "+dataset)
	if f.cancel != nil {
		f.cancel()
	}
	if capture, ok := f.captures[dataset]; ok {
		return capture
	}
	return routesourcing.Capture{Scope: xuntaScope(dataset), Complete: true}
}

type syncFake struct {
	reports map[routesourcing.Scope]routesourcing.ScopeReport
	got     []routesourcing.Capture
	events  *[]string
}

func (f *syncFake) Run(_ context.Context, captures []routesourcing.Capture) []routesourcing.ScopeReport {
	var reports []routesourcing.ScopeReport
	for _, capture := range captures {
		*f.events = append(*f.events, "sync "+lockKey(capture.Scope))
		report, ok := f.reports[capture.Scope]
		if !ok {
			report = routesourcing.ScopeReport{Scope: capture.Scope, Complete: capture.Complete}
		}
		reports = append(reports, report)
	}
	f.got = append(f.got, captures...)
	return reports
}

type harness struct {
	capture  *captureFake
	xunta    *xuntaFake
	sync     *syncFake
	err      error
	limit    *routesourcing.AdmissionLimit
	lockErrs map[string]error
	onUnlock func(routesourcing.Scope)
	events   []string
	connects int
	released int
}

func (h *harness) connect(_ context.Context, limit *routesourcing.AdmissionLimit) (session, func(), error) {
	h.connects++
	h.limit = limit
	if h.err != nil {
		return session{}, nil, h.err
	}
	lock := func(_ context.Context, scope routesourcing.Scope) (func(), error) {
		key := lockKey(scope)
		if err := h.lockErrs[key]; err != nil {
			h.events = append(h.events, "busy "+key)
			return nil, err
		}
		h.events = append(h.events, "lock "+key)
		return func() {
			h.events = append(h.events, "unlock "+key)
			if h.onUnlock != nil {
				h.onUnlock(scope)
			}
		}, nil
	}
	return session{osm: h.capture, xunta: h.xunta, sync: h.sync, lock: lock}, func() { h.released++ }, nil
}

func (h *harness) run(args ...string) (status int, stdout, stderr string) {
	return h.runContext(context.Background(), args...)
}

func (h *harness) runContext(ctx context.Context, args ...string) (status int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	status = run(ctx, args, &out, &errOut, h.connect)
	return status, out.String(), errOut.String()
}

var (
	osmScope    = routesourcing.Scope{Provider: syncedroute.ProviderOSM}
	inglesScope = xuntaScope("0049")
)

// xuntaRun lists the lock, capture, sync and unlock events of each dataset.
func xuntaRun(datasets ...string) []string {
	var events []string
	for _, dataset := range datasets {
		key := "sync:xunta:" + dataset
		events = append(events, "lock "+key, "capture xunta "+dataset, "sync "+key, "unlock "+key)
	}
	return events
}

var allDatasets = []string{"0004", "0049", "0076", "0255", "0256", "0258", "0259", "0390", "0391"}

func newHarness(reports ...routesourcing.ScopeReport) *harness {
	h := &harness{}
	byScope := make(map[routesourcing.Scope]routesourcing.ScopeReport, len(reports))
	for _, report := range reports {
		byScope[report.Scope] = report
	}
	h.capture = &captureFake{capture: routesourcing.Capture{Scope: osmScope}, events: &h.events}
	h.xunta = &xuntaFake{captures: map[string]routesourcing.Capture{}, events: &h.events}
	h.sync = &syncFake{reports: byScope, events: &h.events}
	return h
}

func TestSyncRoutesValidatesArgumentsBeforeConnecting(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		status int
		want   string
	}{
		{[]string{"--help"}, 0, "Usage: admin route sync-routes [--source osm|xunta] [--dataset NNNN] [--max-new N]"},
		{[]string{"--source", "xunta", "--dataset", "0048"}, 2, "error: --dataset must be one of 0004, 0049"},
		{[]string{"--source", "xunta", "--dataset", "0249"}, 2, "error: --dataset must be one of"},
		{[]string{"--source", "xunta", "--dataset", "49"}, 2, "error: --dataset must be one of"},
		{[]string{"--source", "xunta", "--dataset", ""}, 2, "error: --dataset must be one of"},
		{[]string{"--max-new", "0"}, 2, "error: --max-new must be an integer from 1 to 10000"},
		{[]string{"--max-new", "-3"}, 2, "error: --max-new must be an integer from 1 to 10000"},
		{[]string{"--max-new", "10001"}, 2, "error: --max-new must be an integer from 1 to 10000"},
		{[]string{"--max-new", "ten"}, 2, "error: --max-new must be an integer from 1 to 10000"},
		{[]string{"--max-new", "1.5", "--source", "osm"}, 2, "error: --max-new must be an integer from 1 to 10000"},
		{[]string{"--max-new"}, 2, "error: flag needs an argument: -max-new"},
		{[]string{"--source", ""}, 2, "error: --source must be osm or xunta"},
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
	if !slices.Equal(h.capture.checks, []routesourcing.AbsenceCheck{routesourcing.ConfirmAbsences}) || len(h.sync.got) != 1 || h.released != 1 {
		t.Fatalf("checks %v, synchronized %d captures, released %d", h.capture.checks, len(h.sync.got), h.released)
	}
}

func TestSyncRoutesReportsAnIncompleteInventory(t *testing.T) {
	for reason, want := range map[error]string{
		fmt.Errorf("%w: stale", osmapi.ErrIncompleteInventory): "inventory_incomplete",
		routesourcing.ErrInventoryDrop:                         "inventory_drop",
	} {
		h := newHarness(routesourcing.ScopeReport{Scope: osmScope, Incomplete: reason})
		status, stdout, stderr := h.run("--source", "osm")
		if status != 0 || stderr != "" || !strings.HasPrefix(stdout, "source: osm\ncomplete: false\nincomplete: "+want+"\nadded: 0\n") {
			t.Fatalf("status %d, stdout %q, stderr %q", status, stdout, stderr)
		}
	}
}

func TestSyncRoutesSkipsAbsenceConfirmationsWithMaxNew(t *testing.T) {
	h := newHarness()
	if status, _, stderr := h.run("--source", "osm", "--max-new", "5"); status != 0 || stderr != "" ||
		!slices.Equal(h.capture.checks, []routesourcing.AbsenceCheck{routesourcing.SkipAbsences}) {
		t.Fatalf("status %d, checks %v, stderr %q", status, h.capture.checks, stderr)
	}
}

func TestSyncRoutesClassifiesProblems(t *testing.T) {
	for err, want := range map[error]string{
		osmapi.ErrRelationGone:            "relation_gone",
		osmapi.ErrRelationNotFound:        "relation_not_found",
		osmapi.ErrInventoryUnavailable:    "osm_inventory_unavailable",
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
		routesourcing.ErrDeferredNewRoute:      "deferred_max_new",
		routesourcing.ErrAbsenceDisabled:       "absence_disabled_by_max_new",
		xuntaapi.ErrInvalidTrack:               "invalid_track",
		xuntaapi.ErrDiscontinuousTrack:         "discontinuous_track",
		xuntaapi.ErrUnverifiedLength:           "unverified_length",
		xuntaapi.ErrLengthOutOfRange:           "length_out_of_range",
		routesourcing.ErrInventoryDiscrepancy:  "inventory_discrepancy",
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

	mixed := newHarness(routesourcing.ScopeReport{Scope: scope, Err: context.Canceled, Records: []routesourcing.RecordResult{
		{Identity: identity, Outcome: routesourcing.Failed},
	}})
	if status, _, stderr := mixed.run("--source", "osm"); status != 1 ||
		stderr != "error: 1 records failed or have pending forecast target retirement and 1 scopes failed; repeat the command to retry\n" {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}

	stopped := newHarness(routesourcing.ScopeReport{Scope: scope, Err: context.Canceled})
	status, stdout, stderr := stopped.run("--source", "osm")
	if status != 1 || !strings.HasSuffix(stdout, "failed: 0\nscope_error: canceled\n") ||
		stderr != "error: 1 scopes failed; repeat the command to retry\n" {
		t.Fatalf("status %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

func TestSyncRoutesLocksEachSelectedScopeInOrder(t *testing.T) {
	osm := []string{"lock sync:osm", "capture osm", "sync sync:osm", "unlock sync:osm"}
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{nil, append(xuntaRun(allDatasets...), osm...)},
		{[]string{"--source", "xunta"}, xuntaRun(allDatasets...)},
		{[]string{"--source", "xunta", "--dataset", "0049"}, xuntaRun("0049")},
		{[]string{"--source", "xunta", "--dataset", "0391"}, xuntaRun("0391")},
		{[]string{"--source", "osm"}, osm},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			h := newHarness()
			status, _, stderr := h.run(tc.args...)
			if status != 0 || stderr != "" || !slices.Equal(h.events, tc.want) || h.connects != 1 || h.released != 1 || h.limit != nil {
				t.Fatalf("status %d, stderr %q, events %v, connects %d, released %d", status, stderr, h.events, h.connects, h.released)
			}
		})
	}
}

func TestSyncRoutesBoundsNewRoutesAndReportsDisabledAbsence(t *testing.T) {
	deferred := syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: "0049/e04"}
	h := newHarness(routesourcing.ScopeReport{Scope: inglesScope, Complete: true, AbsenceDisabled: true, Records: []routesourcing.RecordResult{
		{Identity: deferred, Outcome: routesourcing.Omitted, Omission: routesourcing.ErrDeferredNewRoute},
	}})

	status, stdout, stderr := h.run("--source", "xunta", "--dataset", "0049", "--max-new", "10")

	want := `source: xunta
dataset: 0049
complete: true
absence_withdrawals: disabled_by_max_new
record: identity=xunta:0049/e04 outcome=omitted omission=deferred_max_new
`
	if status != 0 || stderr != "" || !strings.HasPrefix(stdout, want) || h.limit == nil {
		t.Fatalf("status %d, limit %v, stderr %q, stdout:\n%s", status, h.limit, stderr, stdout)
	}
}

func TestSyncRoutesReportsEachSourceAndDataset(t *testing.T) {
	seed := syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: "0049/e05"}
	other := syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: "0049/e01"}
	truncated := syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: "0049/e04"}
	h := newHarness(routesourcing.ScopeReport{Scope: inglesScope, Complete: true, Records: []routesourcing.RecordResult{
		{Identity: other, Outcome: routesourcing.Omitted, Omission: fmt.Errorf("stage: %w", xuntaapi.ErrUnverifiedLength)},
		{Identity: truncated, Outcome: routesourcing.Omitted, Omission: fmt.Errorf("stage: %w", xuntaapi.ErrLengthOutOfRange)},
		{Identity: seed, RouteID: uuid.MustParse("44444444-4444-4444-8444-444444444444"), Revision: 1, Outcome: routesourcing.Added},
	}})
	h.xunta.captures["0049"] = routesourcing.Capture{Scope: inglesScope, Complete: true,
		Records: []routesourcing.CapturedRecord{{Record: syncedroute.Record{Identity: seed}, Notes: []string{"joined consecutive segments (1.19 m)"}}}}

	status, stdout, stderr := h.run()

	want := `source: xunta
dataset: 0049
complete: true
record: identity=xunta:0049/e01 outcome=omitted omission=unverified_length
record: identity=xunta:0049/e04 outcome=omitted omission=length_out_of_range
record: identity=xunta:0049/e05 outcome=added route_id=44444444-4444-4444-8444-444444444444 revision_number=1
note: identity=xunta:0049/e05 text="joined consecutive segments (1.19 m)"
added: 1
changed: 0
unchanged: 0
withdrawn: 0
discarded: 0
omitted: 2
failed: 0
source: xunta
dataset: 0076
`
	if status != 0 || stderr != "" || !strings.Contains(stdout, want) || !strings.HasPrefix(stdout, "source: xunta\ndataset: 0004\n") ||
		!strings.HasSuffix(stdout, "source: osm\ncomplete: false\nadded: 0\nchanged: 0\nunchanged: 0\nwithdrawn: 0\ndiscarded: 0\nomitted: 0\nfailed: 0\n") {
		t.Fatalf("status %d, stderr %q, stdout:\n%s", status, stderr, stdout)
	}
}

func TestSyncRoutesProcessesOSMAfterAXuntaFailure(t *testing.T) {
	costa := xuntaScope("0391")
	h := newHarness(routesourcing.ScopeReport{Scope: costa, Err: errors.New("Xunta portal and KMZ stage inventories disagree")})
	h.xunta.captures["0391"] = routesourcing.Capture{Scope: costa, Err: errors.New("disagree")}

	status, stdout, stderr := h.run()

	if status != 1 || !strings.Contains(stdout, "dataset: 0391\ncomplete: false\n") || !strings.Contains(stdout, "scope_error: error\nsource: osm\n") ||
		stderr != "error: 1 scopes failed; repeat the command to retry\n" {
		t.Fatalf("status %d, stderr %q, stdout:\n%s", status, stderr, stdout)
	}
	if !slices.Contains(h.events, "sync sync:osm") || !slices.Contains(h.events, "unlock sync:xunta:0391") {
		t.Fatalf("OSM not processed after the Xunta failure: %v", h.events)
	}
}

func TestSyncRoutesSkipsABusyScopeAndProcessesTheOther(t *testing.T) {
	h := newHarness()
	h.lockErrs = map[string]error{"sync:xunta:0049": errSyncInProgress}

	status, stdout, stderr := h.run("--source", "xunta")

	want := append(xuntaRun("0004"), "busy sync:xunta:0049")
	want = append(want, xuntaRun(allDatasets[2:]...)...)
	if status != 1 || !slices.Equal(h.events, want) || strings.Contains(stdout, "dataset: 0049\n") ||
		stderr != "error: another sync-routes run for source xunta dataset 0049 is in progress; retry when it finishes\n" {
		t.Fatalf("status %d, events %v, stdout %q, stderr %q", status, h.events, stdout, stderr)
	}
	h = newHarness()
	h.lockErrs = map[string]error{"sync:osm": errSyncInProgress}
	if status, stdout, stderr := h.run("--source", "osm"); status != 1 || stdout != "" ||
		stderr != "error: another sync-routes run for source osm is in progress; retry when it finishes\n" {
		t.Fatalf("status %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

func TestSyncRoutesStopsWhenTheLockCannotBeQueried(t *testing.T) {
	h := newHarness()
	h.lockErrs = map[string]error{"sync:xunta:0004": errDatabaseConnection}

	status, stdout, stderr := h.run()

	if status != 1 || stdout != "" || stderr != "error: could not connect to database\n" ||
		!slices.Equal(h.events, []string{"busy sync:xunta:0004"}) || h.released != 1 {
		t.Fatalf("status %d, events %v, released %d, stdout %q, stderr %q", status, h.events, h.released, stdout, stderr)
	}
}

func TestSyncRoutesStopsAfterTheCurrentScopeWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h := newHarness(routesourcing.ScopeReport{Scope: xuntaScope("0004"), Err: context.Canceled})
	h.xunta.cancel = cancel

	status, stdout, stderr := h.runContext(ctx)

	if status != 1 || !slices.Equal(h.events, xuntaRun("0004")) || !strings.HasSuffix(stdout, "scope_error: canceled\n") ||
		stderr != "error: sync-routes canceled before source xunta dataset 0049\n"+
			"error: 1 scopes failed; repeat the command to retry\n" {
		t.Fatalf("status %d, events %v, stdout %q, stderr %q", status, h.events, stdout, stderr)
	}
}

func TestSyncRoutesReportsCancellationBetweenScopes(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h := newHarness()
	h.onUnlock = func(scope routesourcing.Scope) {
		if scope == inglesScope {
			cancel()
		}
	}

	status, stdout, stderr := h.runContext(ctx)

	if status != 1 || !strings.Contains(stderr, "canceled before source xunta dataset 0076") ||
		!strings.Contains(stdout, "source: xunta\ndataset: 0049\ncomplete: true\n") ||
		strings.Contains(stdout, "dataset: 0076\n") || strings.Contains(stdout, "source: osm\n") {
		t.Fatalf("status %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}
