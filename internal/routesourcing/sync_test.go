package routesourcing

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

var errUnavailable = errors.New("fixture unavailable")

func TestRunPrioritizesXuntaAndKeepsProcessingAfterFailures(t *testing.T) {
	stage := xunta("e01")
	failedStage := xunta("e00")
	relation := osm("relation/1")
	catalog := newCatalog()
	conflict := &syncedroute.OmissionError{Reason: syncedroute.ReasonDuplicate, Conflict: &duplicates.Candidate{}}
	catalog.reject = func(id syncedroute.Identity) error {
		if id == relation && catalog.known[stage] != nil {
			return conflict
		}
		return nil
	}
	captures := []Capture{
		{Scope: osmScope(), Records: []CapturedRecord{record(relation)}},
		{Scope: Scope{Provider: syncedroute.ProviderXunta, Dataset: "0048"}, Err: errUnavailable},
		{Scope: xuntaScope(), Records: []CapturedRecord{record(stage), {Record: record(failedStage).Record, Err: errUnavailable}}},
	}
	reports := catalog.syncer().Run(context.Background(), captures)
	if len(reports) != 3 || !errors.Is(reports[0].Err, errUnavailable) {
		t.Fatalf("scope failure missing from reports: %+v", reports)
	}
	assertOutcomes(t, reports[1], Failed, Added)
	assertOutcomes(t, reports[2], Omitted)
	if reports[2].Records[0].Omission != conflict || catalog.known[relation] != nil {
		t.Fatalf("duplicate lost its conflict or displaced Xunta: %+v", reports[2])
	}
}

func TestRunRetriesPublicationAndKeepsItsPriorRevisionOnFailure(t *testing.T) {
	id := osm("relation/2")
	catalog := newCatalog()
	catalog.seed(id, 1)
	catalog.publishErr = errUnavailable
	input := []Capture{{Scope: osmScope(), Records: []CapturedRecord{record(id)}}}
	reports := catalog.syncer().Run(context.Background(), input)
	assertOutcomes(t, reports[0], Failed)
	if got := catalog.known[id]; got.Public.Number != 1 || got.Latest.Number != 2 {
		t.Fatalf("failed publication displaced public revision: %+v", got)
	}
	catalog.publishErr = nil
	assertOutcomes(t, catalog.syncer().Run(context.Background(), input)[0], Changed)
	assertOutcomes(t, catalog.syncer().Run(context.Background(), input)[0], Unchanged)
	if got := catalog.known[id]; got.Public.Number != 2 || got.Latest.Number != 2 {
		t.Fatalf("retry created a duplicate revision: %+v", got)
	}
}

func TestRunWithdrawsOnlyVerifiedAbsencesOfTheObservedRevision(t *testing.T) {
	present, absent, stale := xunta("e01"), xunta("e02"), xunta("e03")
	foreign := syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: "0048/e01"}
	for _, tt := range []struct {
		name     string
		complete bool
		failure  error
		outcomes []Outcome
	}{
		{"partial", false, nil, []Outcome{Failed, Failed, Omitted, Omitted, Omitted}},
		{"failed", true, errUnavailable, []Outcome{Failed, Failed, Omitted, Omitted, Omitted}},
		{"complete", true, nil, []Outcome{Failed, Failed, Omitted, Withdrawn, Failed}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			catalog := newCatalog()
			catalog.seed(present, 1)
			catalog.seed(absent, 1)
			catalog.seed(stale, 2)
			catalog.seed(foreign, 1)
			captured := record(present)
			captured.Err = errUnavailable
			input := []Capture{{Scope: xuntaScope(), Complete: tt.complete, Err: tt.failure,
				Records: []CapturedRecord{captured}, Withdrawals: []WithdrawalEvidence{
					{Identity: present, PublicRevision: 1, Cause: ConfirmedAbsent},
					{Identity: absent, PublicRevision: 1, Cause: ConfirmedAbsent},
					{Identity: stale, PublicRevision: 1, Cause: ConfirmedAbsent},
					{Identity: foreign, PublicRevision: 1, Cause: ConfirmedAbsent},
				},
			}}
			report := catalog.syncer().Run(context.Background(), input)[0]
			assertOutcomes(t, report, tt.outcomes...)
			if verified := tt.complete && tt.failure == nil; report.Complete != verified {
				t.Fatalf("complete = %t, want %t", report.Complete, verified)
			}
			if catalog.known[present].Withdrawn || catalog.known[stale].Withdrawn || catalog.known[foreign].Withdrawn ||
				catalog.known[absent].Withdrawn != (tt.complete && tt.failure == nil) {
				t.Fatal("catalog withdrawal did not match verified evidence")
			}
		})
	}
}

func TestRunWithdrawsPresentRecordWithConfirmedLoss(t *testing.T) {
	id := osm("relation/1")
	catalog := newCatalog()
	catalog.seed(id, 1)
	input := []Capture{{Scope: osmScope(), Records: []CapturedRecord{record(id)},
		Withdrawals: []WithdrawalEvidence{{Identity: id, PublicRevision: 1, Cause: ConfirmedIneligible}},
	}}
	assertOutcomes(t, catalog.syncer().Run(context.Background(), input)[0], Withdrawn)
	if got := catalog.known[id]; !got.Withdrawn || got.Latest.Number != 1 {
		t.Fatalf("accredited loss left a revision eligible or wrote a replacement: %+v", got)
	}
}

func TestRunTreatsOmittedIdentityAsPresentButCannotVerifyAnUnknownIdentity(t *testing.T) {
	present, missing := osm("relation/1"), osm("relation/2")
	catalog := newCatalog()
	catalog.seed(present, 1)
	catalog.seed(missing, 1)
	entry := record(present)
	entry.Omission = &syncedroute.OmissionError{Reason: syncedroute.ReasonDuration}
	input := []Capture{{Scope: osmScope(), Complete: true, Records: []CapturedRecord{entry, record(osm("unknown"))},
		Withdrawals: []WithdrawalEvidence{
			{Identity: present, PublicRevision: 1, Cause: ConfirmedAbsent},
			{Identity: missing, PublicRevision: 1, Cause: ConfirmedAbsent},
		},
	}}
	result := catalog.syncer().Run(context.Background(), input)[0]
	assertOutcomes(t, result, Omitted, Failed, Omitted, Omitted)
	if result.Complete || catalog.known[present].Withdrawn || catalog.known[missing].Withdrawn {
		t.Fatalf("unidentified record allowed an absence withdrawal: %+v", result)
	}
}

func TestRunTreatsARepeatedIdentityAsAnUnverifiedInventory(t *testing.T) {
	repeated, missing := xunta("e01"), xunta("e02")
	catalog := newCatalog()
	catalog.seed(repeated, 1)
	catalog.seed(missing, 1)
	input := []Capture{{Scope: xuntaScope(), Complete: true, Records: []CapturedRecord{record(repeated), record(repeated)},
		Withdrawals: []WithdrawalEvidence{{Identity: missing, PublicRevision: 1, Cause: ConfirmedAbsent}},
	}}
	report := catalog.syncer().Run(context.Background(), input)[0]
	assertOutcomes(t, report, Failed, Failed, Omitted)
	if report.Complete || catalog.known[missing].Withdrawn || catalog.known[repeated].Latest.Number != 1 {
		t.Fatalf("ambiguous inventory verified an absence or applied a record: %+v", report)
	}
}

func TestRunReportsCommittedWithdrawalWithPendingRetirement(t *testing.T) {
	id := osm("relation/1")
	catalog := newCatalog()
	catalog.seed(id, 1)
	catalog.withdrawErr = publication.ErrRetirementPending
	input := []Capture{{Scope: osmScope(), Complete: true,
		Withdrawals: []WithdrawalEvidence{{Identity: id, PublicRevision: 1, Cause: ConfirmedAbsent}},
	}}
	report := catalog.syncer().Run(context.Background(), input)[0]
	assertOutcomes(t, report, Withdrawn)
	if !errors.Is(report.Records[0].Err, publication.ErrRetirementPending) {
		t.Fatalf("lost pending cleanup of committed decision: %+v", report)
	}
	catalog.withdrawErr = nil
	report = catalog.syncer().Run(context.Background(), input)[0]
	assertOutcomes(t, report, Withdrawn)
	if report.Records[0].Err != nil {
		t.Fatalf("retry did not clear the error: %+v", report)
	}
}

func TestRunReportsCommittedPublicationsWithPendingRetirement(t *testing.T) {
	replaced, restored := osm("relation/1"), osm("relation/2")
	catalog := newCatalog()
	catalog.seed(replaced, 1)
	catalog.seed(restored, 1).Withdrawn = true
	catalog.publishErr = publication.ErrRetirementPending
	input := []Capture{{Scope: osmScope(), Records: []CapturedRecord{record(replaced), record(restored)}}}
	report := catalog.syncer().Run(context.Background(), input)[0]
	assertOutcomes(t, report, Changed, Changed)
	for _, result := range report.Records {
		if result.Revision != 2 || !errors.Is(result.Err, publication.ErrRetirementPending) {
			t.Fatalf("lost the committed revision or its pending cleanup: %+v", result)
		}
	}
	catalog.publishErr = nil
	report = catalog.syncer().Run(context.Background(), input)[0]
	assertOutcomes(t, report, Unchanged, Unchanged)
	if report.Records[0].Err != nil || report.Records[1].Err != nil {
		t.Fatalf("retry did not clear the error: %+v", report)
	}
}

func TestRunOmitsManuallyWithdrawnRoutes(t *testing.T) {
	atAdmission, atPublication, atWithdrawal := osm("relation/1"), osm("relation/2"), osm("relation/3")
	for id, blocked := range map[syncedroute.Identity]func(*fixtureCatalog){
		atAdmission: func(c *fixtureCatalog) {
			c.reject = func(syncedroute.Identity) error { return syncedroute.ErrWithdrawn }
		},
		atPublication: func(c *fixtureCatalog) { c.publishErr = publication.ErrSyncBlocked },
		atWithdrawal:  func(c *fixtureCatalog) { c.withdrawErr = publication.ErrSyncBlocked },
	} {
		catalog := newCatalog()
		catalog.seed(id, 1)
		blocked(catalog)
		capture := Capture{Scope: osmScope(), Complete: true, Records: []CapturedRecord{record(id)}}
		if id == atWithdrawal {
			capture.Records = nil
			capture.Withdrawals = []WithdrawalEvidence{{Identity: id, PublicRevision: 1, Cause: ConfirmedAbsent}}
		}
		report := catalog.syncer().Run(context.Background(), []Capture{capture})[0]
		assertOutcomes(t, report, Omitted)
		if result := report.Records[0]; result.Omission == nil || result.Err != nil {
			t.Fatalf("a manual withdrawal of %s is not an omission: %+v", id, result)
		}
	}
}

func TestRunRejectsInvalidAndRepeatedScopes(t *testing.T) {
	repeated := Capture{Scope: osmScope(), Records: []CapturedRecord{record(osm("relation/1"))}}
	stage := []CapturedRecord{record(xunta("e01"))}
	catalog := newCatalog()
	reports := catalog.syncer().Run(context.Background(), []Capture{
		repeated, repeated,
		{Scope: Scope{Provider: syncedroute.ProviderOSM, Dataset: "0049"}, Records: repeated.Records},
		{Scope: Scope{Provider: syncedroute.ProviderXunta}, Records: stage},
		{Scope: Scope{Provider: "unknown"}, Err: errUnavailable},
	})
	if len(reports) != 5 || len(catalog.known) != 0 {
		t.Fatalf("an invalid scope was applied: %+v", reports)
	}
	for _, report := range reports {
		if !errors.Is(report.Err, errInvalidScope) || report.Complete || report.Records != nil {
			t.Fatalf("invalid scope accepted: %+v", report)
		}
	}
}

func TestRunOrdersXuntaDatasetsAndRejectsForeignRecords(t *testing.T) {
	first := syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: "0004/e01"}
	reports := newCatalog().syncer().Run(context.Background(), []Capture{
		{Scope: osmScope(), Complete: true, Records: []CapturedRecord{record(xunta("e02"))}},
		{Scope: xuntaScope(), Complete: true, Records: []CapturedRecord{record(xunta("e01"))}},
		{Scope: Scope{Provider: syncedroute.ProviderXunta, Dataset: "0004"}, Complete: true, Records: []CapturedRecord{record(first)}},
	})
	assertOutcomes(t, reports[0], Added)
	assertOutcomes(t, reports[1], Added)
	assertOutcomes(t, reports[2], Failed)
	if reports[0].Scope.Dataset != "0004" || !reports[1].Complete || reports[2].Complete {
		t.Fatalf("datasets out of order or foreign record verified: %+v", reports)
	}
}

func TestRunRejectsUnusableWithdrawalEvidence(t *testing.T) {
	id, unpublished, unknown := osm("relation/1"), osm("relation/2"), osm("relation/3")
	usable := WithdrawalEvidence{Identity: id, PublicRevision: 1, Cause: ConfirmedIneligible}
	for _, tt := range []struct {
		name     string
		evidence []WithdrawalEvidence
		failure  error
		findErr  error
		want     Outcome
		err      error
	}{
		{"repeated", []WithdrawalEvidence{usable, usable}, nil, nil, Failed, errInvalidEvidence},
		{"no public revision", []WithdrawalEvidence{{Identity: unpublished, Cause: ConfirmedIneligible}}, nil, nil, Failed, errInvalidEvidence},
		{"unknown cause", []WithdrawalEvidence{{Identity: id, PublicRevision: 1}}, nil, nil, Failed, errInvalidEvidence},
		{"both revisions", []WithdrawalEvidence{{Identity: id, PublicRevision: 1, PendingRevision: 2, Cause: ConfirmedIneligible}}, nil, nil, Failed, errInvalidEvidence},
		{"negative pending revision", []WithdrawalEvidence{{Identity: id, PublicRevision: 1, PendingRevision: -1, Cause: ConfirmedIneligible}}, nil, nil, Failed, errInvalidEvidence},
		{"pending revision of a public route", []WithdrawalEvidence{{Identity: id, PendingRevision: 1, Cause: ConfirmedIneligible}}, nil, nil, Failed, publication.ErrConflict},
		{"unknown route", []WithdrawalEvidence{{Identity: unknown, PublicRevision: 1, Cause: ConfirmedIneligible}}, nil, nil, Failed, publication.ErrConflict},
		{"superseded revision", []WithdrawalEvidence{{Identity: id, PublicRevision: 2, Cause: ConfirmedIneligible}}, nil, nil, Failed, publication.ErrConflict},
		{"unreadable catalog", []WithdrawalEvidence{usable}, nil, errUnavailable, Failed, errUnavailable},
		{"failed capture", []WithdrawalEvidence{usable}, errUnavailable, nil, Omitted, errFailedCapture},
	} {
		t.Run(tt.name, func(t *testing.T) {
			catalog := newCatalog()
			catalog.seed(id, 1)
			catalog.seed(unpublished, 0)
			catalog.findErr = tt.findErr
			input := []Capture{{Scope: osmScope(), Complete: true, Err: tt.failure, Withdrawals: tt.evidence}}
			report := catalog.syncer().Run(context.Background(), input)[0]
			for _, result := range report.Records {
				if result.Outcome != tt.want || !errors.Is(errors.Join(result.Err, result.Omission), tt.err) {
					t.Fatalf("unusable evidence = %+v, want %s: %v", result, tt.want, tt.err)
				}
			}
			if len(report.Records) != len(tt.evidence) || catalog.known[id].Withdrawn || catalog.known[unpublished].Withdrawn ||
				catalog.known[id].LatestClosed || catalog.known[unpublished].LatestClosed {
				t.Fatalf("unusable evidence lost or applied: %+v", report)
			}
		})
	}
}

func TestRunKeepsReportingARepeatedRecordWithConfirmedLoss(t *testing.T) {
	id := osm("relation/1")
	catalog := newCatalog()
	catalog.seed(id, 1)
	input := []Capture{{Scope: osmScope(), Records: []CapturedRecord{record(id), record(id)},
		Withdrawals: []WithdrawalEvidence{{Identity: id, PublicRevision: 1, Cause: ConfirmedIneligible}},
	}}
	assertOutcomes(t, catalog.syncer().Run(context.Background(), input)[0], Failed, Failed, Withdrawn)
}

func TestRunDiscardsAPendingRevisionOnlyWithVerifiedEvidence(t *testing.T) {
	for _, tt := range []struct {
		name     string
		complete bool
		failure  error
		cause    WithdrawalCause
		outcome  Outcome
	}{
		{"partial absence", false, nil, ConfirmedAbsent, Omitted},
		{"failed capture", true, errUnavailable, ConfirmedAbsent, Omitted},
		{"complete absence", true, nil, ConfirmedAbsent, Discarded},
		{"accredited loss in a partial capture", false, nil, ConfirmedIneligible, Discarded},
	} {
		t.Run(tt.name, func(t *testing.T) {
			id := osm("relation/1")
			catalog := newCatalog()
			route := catalog.seed(id, 0)
			route.Latest.Number = 1
			input := []Capture{{Scope: osmScope(), Complete: tt.complete, Err: tt.failure,
				Withdrawals: []WithdrawalEvidence{{Identity: id, PendingRevision: 1, Cause: tt.cause}},
			}}
			report := catalog.syncer().Run(context.Background(), input)[0]
			assertOutcomes(t, report, tt.outcome)
			discarded := tt.outcome == Discarded
			if route.LatestClosed != discarded || route.Withdrawn {
				t.Fatalf("catalog route = %+v, want closed %t and never withdrawn", route, discarded)
			}
			if result := report.Records[0]; discarded && (result.RouteID != route.RouteID || result.Revision != 1 || result.Err != nil) {
				t.Fatalf("discard result = %+v, want revision 1 of %s", result, route.RouteID)
			}
		})
	}
}

func TestRunRepeatsADiscardAndReportsItsPendingRetirement(t *testing.T) {
	id := osm("relation/1")
	catalog := newCatalog()
	route := catalog.seed(id, 0)
	route.Latest.Number = 1
	catalog.closeErr = staging.ErrRetirementPending
	input := []Capture{{Scope: osmScope(), Records: []CapturedRecord{record(id)},
		Withdrawals: []WithdrawalEvidence{{Identity: id, PendingRevision: 1, Cause: ConfirmedIneligible}},
	}}
	report := catalog.syncer().Run(context.Background(), input)[0]
	assertOutcomes(t, report, Discarded)
	if !errors.Is(report.Records[0].Err, staging.ErrRetirementPending) || route.Latest.Number != 1 {
		t.Fatalf("committed discard lost its pending cleanup or admitted the record: %+v", report)
	}
	catalog.closeErr = nil
	report = catalog.syncer().Run(context.Background(), input)[0]
	assertOutcomes(t, report, Discarded)
	if report.Records[0].Err != nil || len(catalog.closed) != 2 {
		t.Fatalf("repeated discard = %+v after %d closures, want a clean retry", report, len(catalog.closed))
	}
}

func TestRunClosesTheReplacementThatASourceWithdrawalBlocks(t *testing.T) {
	for _, tt := range []struct {
		name     string
		latest   int
		closeErr error
		closes   int
	}{
		{"without replacement", 1, nil, 0},
		{"with replacement", 2, nil, 1},
		{"failed closure", 2, staging.ErrStorageFailure, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			id := osm("relation/1")
			catalog := newCatalog()
			route := catalog.seed(id, 1)
			route.Latest.Number = tt.latest
			catalog.closeErr = tt.closeErr
			input := []Capture{{Scope: osmScope(), Complete: true,
				Withdrawals: []WithdrawalEvidence{{Identity: id, PublicRevision: 1, Cause: ConfirmedAbsent}},
			}}
			report := catalog.syncer().Run(context.Background(), input)[0]
			assertOutcomes(t, report, Withdrawn)
			if !route.Withdrawn || len(catalog.closed) != tt.closes || !errors.Is(report.Records[0].Err, tt.closeErr) {
				t.Fatalf("withdrawal = %+v after %d closures, want %d and error %v", report, len(catalog.closed), tt.closes, tt.closeErr)
			}
		})
	}
}

func TestRunDoesNotAdmitWhenTheCatalogCannotBeRead(t *testing.T) {
	id := osm("relation/1")
	catalog := newCatalog()
	catalog.seed(id, 1)
	catalog.findErr = errUnavailable
	report := catalog.syncer().Run(context.Background(), []Capture{{Scope: osmScope(), Records: []CapturedRecord{record(id)}}})[0]
	assertOutcomes(t, report, Failed)
	if !errors.Is(report.Records[0].Err, errUnavailable) || catalog.known[id].Latest.Number != 1 {
		t.Fatalf("unreadable catalog was written: %+v", report)
	}
}

func TestRunStopsEveryScopeOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first, second, missing, relation := xunta("e01"), xunta("e02"), xunta("e03"), osm("relation/1")
	catalog := newCatalog()
	catalog.seed(missing, 1)
	catalog.reject = func(syncedroute.Identity) error { cancel(); return nil }
	reports := catalog.syncer().Run(ctx, []Capture{
		{Scope: osmScope(), Records: []CapturedRecord{record(relation)}},
		{Scope: xuntaScope(), Complete: true, Records: []CapturedRecord{record(first), record(second)},
			Withdrawals: []WithdrawalEvidence{{Identity: missing, PublicRevision: 1, Cause: ConfirmedAbsent}}},
	})
	assertOutcomes(t, reports[0], Added)
	assertOutcomes(t, reports[1])
	for _, report := range reports {
		if !errors.Is(report.Err, context.Canceled) {
			t.Fatalf("cancelled scope looks finished: %+v", report)
		}
	}
	if catalog.known[second] != nil || catalog.known[relation] != nil || catalog.known[missing].Withdrawn {
		t.Fatal("cancelled run kept applying")
	}
}

func assertOutcomes(t *testing.T, report ScopeReport, want ...Outcome) {
	t.Helper()
	got := make([]Outcome, 0, len(report.Records))
	for _, result := range report.Records {
		got = append(got, result.Outcome)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("outcomes = %v, want %v; report: %+v", got, want, report)
	}
}

func xuntaScope() Scope { return Scope{Provider: syncedroute.ProviderXunta, Dataset: "0049"} }
func osmScope() Scope   { return Scope{Provider: syncedroute.ProviderOSM} }

func xunta(stage string) syncedroute.Identity {
	return syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: "0049/" + stage}
}

func osm(key string) syncedroute.Identity {
	return syncedroute.Identity{Provider: syncedroute.ProviderOSM, Key: key}
}

func record(id syncedroute.Identity) CapturedRecord {
	return CapturedRecord{Record: syncedroute.Record{Identity: id, Source: syncedroute.Source{ContentSHA256: "capture"}}}
}

type fixtureCatalog struct {
	known       map[syncedroute.Identity]*syncedroute.KnownRoute
	byRoute     map[uuid.UUID]syncedroute.Identity
	reject      func(syncedroute.Identity) error
	findErr     error
	listErr     error
	publishErr  error
	withdrawErr error
	closeErr    error
	closed      []syncedroute.Identity
}

func newCatalog() *fixtureCatalog {
	return &fixtureCatalog{known: make(map[syncedroute.Identity]*syncedroute.KnownRoute), byRoute: make(map[uuid.UUID]syncedroute.Identity)}
}

func (c *fixtureCatalog) syncer() Synchronizer {
	return Synchronizer{Inventory: c, Admissions: c, Withdrawals: c}
}

func (c *fixtureCatalog) seed(id syncedroute.Identity, public int) *syncedroute.KnownRoute {
	revision := syncedroute.StoredRevision{Number: public, ContentSHA256: "old"}
	route := &syncedroute.KnownRoute{RouteID: uuid.New(), Latest: revision, Public: revision}
	c.known[id], c.byRoute[route.RouteID] = route, id
	return route
}

func (c *fixtureCatalog) FindRoute(_ context.Context, id syncedroute.Identity) (*syncedroute.KnownRoute, error) {
	if route := c.known[id]; route != nil {
		copy := *route
		return &copy, c.findErr
	}
	return nil, c.findErr
}

func (c *fixtureCatalog) Admit(_ context.Context, r syncedroute.Record) (syncedroute.Admission, error) {
	if c.reject != nil {
		if err := c.reject(r.Identity); err != nil {
			return syncedroute.Admission{}, err
		}
	}
	route := c.known[r.Identity]
	if route == nil {
		route = c.seed(r.Identity, 0)
	}
	if route.Latest.ContentSHA256 != r.Source.ContentSHA256 {
		route.Latest = syncedroute.StoredRevision{Number: route.Latest.Number + 1, ContentSHA256: r.Source.ContentSHA256}
	}
	return syncedroute.Admission{RouteID: route.RouteID, Provider: r.Identity.Provider, RevisionNumber: route.Latest.Number}, nil
}

func (c *fixtureCatalog) Publish(_ context.Context, a syncedroute.Admission) (publication.Result, error) {
	// A pending retirement accompanies a committed publication.
	if c.publishErr != nil && !errors.Is(c.publishErr, publication.ErrRetirementPending) {
		return publication.Result{}, c.publishErr
	}
	route := c.known[c.byRoute[a.RouteID]]
	result := publication.Result{RouteID: a.RouteID, RevisionNumber: a.RevisionNumber}
	if route.Public.Number > 0 && route.Public.Number != a.RevisionNumber {
		result.Replaced = &publication.Replaced{RevisionNumber: route.Public.Number, Retired: true}
	}
	route.Public, route.Withdrawn = route.Latest, false
	return result, c.publishErr
}

func (c *fixtureCatalog) WithdrawSource(_ context.Context, in publication.WithdrawInput) (publication.WithdrawResult, error) {
	id := c.byRoute[in.RouteID]
	route := c.known[id]
	if route == nil || route.Public.Number != in.RevisionNumber || in.Actor != "sync:"+string(id.Provider) || in.Reason == "" {
		return publication.WithdrawResult{}, publication.ErrInvalidInput
	}
	if errors.Is(c.withdrawErr, publication.ErrSyncBlocked) {
		return publication.WithdrawResult{}, c.withdrawErr
	}
	route.Withdrawn = true
	return publication.WithdrawResult{RouteID: in.RouteID, RevisionNumber: in.RevisionNumber, Retired: c.withdrawErr == nil}, c.withdrawErr
}

func (c *fixtureCatalog) Discard(_ context.Context, id syncedroute.Identity, pending int) (syncedroute.Admission, error) {
	route := c.known[id]
	if route == nil || route.Public.Number != 0 || route.Latest.Number != pending {
		return syncedroute.Admission{}, publication.ErrConflict
	}
	return c.close(id, route)
}

func (c *fixtureCatalog) CloseVetoed(_ context.Context, id syncedroute.Identity) (syncedroute.Admission, error) {
	route := c.known[id]
	if route == nil || !route.Withdrawn || route.Latest.Number <= route.Public.Number {
		return syncedroute.Admission{}, nil
	}
	return c.close(id, route)
}

// close saves the closure unless closeErr is a storage failure.
func (c *fixtureCatalog) close(id syncedroute.Identity, route *syncedroute.KnownRoute) (syncedroute.Admission, error) {
	c.closed = append(c.closed, id)
	if errors.Is(c.closeErr, staging.ErrStorageFailure) {
		return syncedroute.Admission{}, c.closeErr
	}
	route.LatestClosed = true
	return syncedroute.Admission{Provider: id.Provider, RouteID: route.RouteID, RevisionNumber: route.Latest.Number}, c.closeErr
}
