package routesourcing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	osmapi "github.com/DeJordev/saefora/internal/routesourcing/osm"
)

type overpassFake struct {
	body    []byte
	err     error
	onFetch func()
}

func (f *overpassFake) Inventory(context.Context) ([]byte, error) {
	if f.onFetch != nil {
		f.onFetch()
	}
	return f.body, f.err
}

type archiveFake struct {
	last      *InventorySnapshot
	readErr   error
	recordErr error
	recorded  []InventorySnapshot
}

func (f *archiveFake) LastComplete(context.Context) (InventorySnapshot, bool, error) {
	if f.last == nil {
		return InventorySnapshot{}, false, f.readErr
	}
	return *f.last, true, f.readErr
}

func (f *archiveFake) RecordComplete(_ context.Context, snapshot InventorySnapshot) error {
	f.recorded = append(f.recorded, snapshot)
	return f.recordErr
}

func (c *fixtureCatalog) ListIdentities(_ context.Context, provider syncedroute.Provider) ([]syncedroute.Identity, error) {
	var ids []syncedroute.Identity
	for id := range c.known {
		if id.Provider == provider {
			ids = append(ids, id)
		}
	}
	return ids, c.listErr
}

// overpassInventory is a complete inventory read one hour before at, with the
// given relation refs.
func overpassInventory(at time.Time, refs map[int64]string) []byte {
	elements := []string{`{"type":"area","id":3600349036}`}
	for _, id := range slices.Sorted(mapKeys(refs)) {
		elements = append(elements, fmt.Sprintf(`{"type":"relation","id":%d,"tags":{"type":"route","route":"hiking","ref":%q}}`, id, refs[id]))
	}
	elements = append(elements, fmt.Sprintf(`{"type":"count","id":0,"tags":{"nodes":"0","ways":"0","areas":"0","relations":"%d","total":"%d"}}`, len(refs), len(refs)))
	return []byte(`{"osm3s":{"timestamp_osm_base":"` + at.Add(-time.Hour).Format(time.RFC3339) + `"},"elements":[` +
		strings.Join(elements, ",") + `]}`)
}

func mapKeys(refs map[int64]string) func(func(int64) bool) {
	return func(yield func(int64) bool) {
		for id := range refs {
			if !yield(id) {
				return
			}
		}
	}
}

func TestOSMCaptureFetchesAdmittedRelationsAndArchivesTheInventory(t *testing.T) {
	relations := &relationFake{err: errUnavailable}
	capturer := osmCapturer(relations, &coverageFake{}, newCatalog(), extractedAt)
	capturer.Overpass = &overpassFake{body: overpassInventory(extractedAt, map[int64]string{9: "Ruta local", 30: "GR 58", 4: "SL-G 1"})}
	archive := &archiveFake{last: &InventorySnapshot{Admitted: 2}}
	capturer.Archive = archive

	capture := capturer.Capture(context.Background(), ConfirmAbsences)
	if !capture.Complete || capture.Incomplete != nil || capture.Err != nil || !slices.Equal(relations.requested, []int64{4, 30}) {
		t.Fatalf("capture = %+v after requesting %v", capture, relations.requested)
	}
	want := []InventorySnapshot{{SourceTimestamp: extractedAt.Add(-time.Hour), Admitted: 2, CapturedAt: extractedAt}}
	if !slices.Equal(archive.recorded, want) {
		t.Fatalf("archived %+v, want %+v", archive.recorded, want)
	}
}

func TestOSMCaptureWithoutAnInventory(t *testing.T) {
	for name, edit := range map[string]func(*OSMCapture, *archiveFake){
		"unavailable inventory": func(c *OSMCapture, _ *archiveFake) { c.Overpass = &overpassFake{err: osmapi.ErrInventoryUnavailable} },
		"malformed inventory":   func(c *OSMCapture, _ *archiveFake) { c.Overpass = &overpassFake{body: []byte("<html/>")} },
		"unreadable archive":    func(_ *OSMCapture, a *archiveFake) { a.readErr = errUnavailable },
		"unwritable archive":    func(_ *OSMCapture, a *archiveFake) { a.recordErr = errUnavailable },
	} {
		t.Run(name, func(t *testing.T) {
			relations := &relationFake{body: sampleRelation(t)}
			catalog := newCatalog()
			catalog.seed(osm("relation/7"), 1)
			capturer := osmCapturer(relations, &coverageFake{}, catalog, extractedAt)
			archive := &archiveFake{}
			capturer.Archive = archive
			edit(&capturer, archive)
			capture := capturer.Capture(context.Background(), ConfirmAbsences)
			if capture.Err == nil || capture.Complete || len(capture.Records)+len(capture.Withdrawals) != 0 ||
				len(relations.requested)+len(relations.confirmed) != 0 {
				t.Fatalf("capture = %+v after %v %v", capture, relations.requested, relations.confirmed)
			}
		})
	}
}

func TestOSMCaptureOfAnIncompleteInventoryProvesNoAbsence(t *testing.T) {
	gone := func(int64) ([]byte, error) { return nil, osmapi.ErrRelationGone }
	for _, tc := range []struct {
		name      string
		inventory []byte
		last      int
		want      error
	}{
		{"stale inventory", overpassInventory(extractedAt.Add(-48*time.Hour), map[int64]string{5434597: "PR-G 170"}), 0, osmapi.ErrIncompleteInventory},
		{"drop over 20 %", overpassInventory(extractedAt, map[int64]string{5434597: "PR-G 170", 2: "GR 2", 3: "GR 3"}), 4, ErrInventoryDrop},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := newCatalog()
			catalog.seed(osm("relation/7"), 1)
			relations := &relationFake{body: sampleRelation(t), current: gone}
			capturer := osmCapturer(relations, &coverageFake{}, catalog, extractedAt)
			capturer.Overpass = &overpassFake{body: tc.inventory}
			archive := &archiveFake{last: &InventorySnapshot{Admitted: tc.last}}
			capturer.Archive = archive

			capture := capturer.Capture(context.Background(), ConfirmAbsences)
			if capture.Complete || !errors.Is(capture.Incomplete, tc.want) || capture.Err != nil || len(capture.Records) == 0 {
				t.Fatalf("capture = %+v, want records of an inventory incomplete by %v", capture, tc.want)
			}
			if len(relations.confirmed)+len(capture.Withdrawals)+len(archive.recorded) != 0 {
				t.Fatalf("confirmed %v, withdrawals %+v, archived %+v", relations.confirmed, capture.Withdrawals, archive.recorded)
			}
		})
	}
}

func TestOSMCaptureAcceptsADropOfExactly20Percent(t *testing.T) {
	capturer := osmCapturer(&relationFake{err: errUnavailable}, &coverageFake{}, newCatalog(), extractedAt)
	capturer.Overpass = &overpassFake{body: overpassInventory(extractedAt, map[int64]string{1: "GR 1", 2: "GR 2", 3: "GR 3", 4: "GR 4"})}
	capturer.Archive = &archiveFake{last: &InventorySnapshot{Admitted: 5}}
	if capture := capturer.Capture(context.Background(), ConfirmAbsences); !capture.Complete {
		t.Fatalf("capture = %+v, want complete at a 20 %% drop", capture)
	}
}

func TestOSMCaptureConfirmsEachAbsence(t *testing.T) {
	stillAdmitted := []byte(`<osm><relation id="7" version="4" timestamp="2026-12-01T10:00:00Z">` +
		`<tag k="type" v="route"/><tag k="route" v="hiking"/><tag k="ref" v="PR-G 7"/></relation></osm>`)
	lostRef := []byte(strings.Replace(string(stillAdmitted), `v="PR-G 7"`, `v="Ruta local"`, 1))
	id := osm("relation/7")
	public := &WithdrawalEvidence{Identity: id, PublicRevision: 2, Cause: ConfirmedAbsent}
	for _, tc := range []struct {
		name     string
		current  func(int64) ([]byte, error)
		known    func(*fixtureCatalog)
		calls    int
		evidence *WithdrawalEvidence
		kept     error
	}{
		{name: "deleted", current: func(int64) ([]byte, error) { return nil, osmapi.ErrRelationGone }, calls: 1, evidence: public},
		{name: "never known", current: func(int64) ([]byte, error) { return nil, osmapi.ErrRelationNotFound }, calls: 1, evidence: public},
		{name: "lost reference", current: func(int64) ([]byte, error) { return lostRef, nil }, calls: 1,
			evidence: &WithdrawalEvidence{Identity: id, PublicRevision: 2, Cause: ConfirmedIneligible}},
		{name: "pending route deleted", current: func(int64) ([]byte, error) { return nil, osmapi.ErrRelationGone },
			known: func(c *fixtureCatalog) { route := c.known[id]; route.Public.Number, route.Latest.Number = 0, 3 },
			calls: 1, evidence: &WithdrawalEvidence{Identity: id, PendingRevision: 3, Cause: ConfirmedAbsent}},
		{name: "still admitted", current: func(int64) ([]byte, error) { return stillAdmitted, nil }, calls: 1, kept: ErrInventoryDiscrepancy},
		{name: "unavailable", current: func(int64) ([]byte, error) { return nil, osmapi.ErrUnavailable }, calls: 1, kept: osmapi.ErrUnavailable},
		{name: "malformed", current: func(int64) ([]byte, error) { return []byte("<osm>"), nil }, calls: 1, kept: errAny},
		{name: "unknown catalog state", known: func(c *fixtureCatalog) { c.findErr = errUnavailable }, kept: errUnavailable},
		{name: "manual withdrawal", known: func(c *fixtureCatalog) { c.known[id].Withdrawn = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := newCatalog()
			catalog.seed(id, 2)
			if tc.known != nil {
				tc.known(catalog)
			}
			relations := &relationFake{body: sampleRelation(t), current: tc.current}
			capture := osmCapturer(relations, &coverageFake{}, catalog, extractedAt).Capture(context.Background(), ConfirmAbsences)
			if !capture.Complete || capture.Err != nil || len(relations.confirmed) != tc.calls {
				t.Fatalf("capture = %+v after confirming %v", capture, relations.confirmed)
			}
			assertAbsence(t, capture, id, tc.evidence, tc.kept)
		})
	}
}

// assertAbsence checks the evidence and the record kept for an identity
// missing from the inventory, besides the seed record.
func assertAbsence(t *testing.T, capture Capture, id syncedroute.Identity, evidence *WithdrawalEvidence, kept error) {
	t.Helper()
	want := []WithdrawalEvidence{}
	if evidence != nil {
		want = append(want, *evidence)
	}
	if !slices.Equal(append([]WithdrawalEvidence{}, capture.Withdrawals...), want) {
		t.Fatalf("withdrawals = %+v, want %+v", capture.Withdrawals, want)
	}
	records := capture.Records[1:]
	if kept == nil && len(records) != 0 || kept != nil && (len(records) != 1 || records[0].Record.Identity != id) {
		t.Fatalf("records = %+v, want a kept record for %s only with %v", records, id, kept)
	}
	if kept != nil {
		assertKept(t, records[0], kept)
	}
}

// assertKept checks that a kept record carries kept: the discrepancy as an
// omission, any other cause as an operational error.
func assertKept(t *testing.T, entry CapturedRecord, kept error) {
	t.Helper()
	if kept == ErrInventoryDiscrepancy {
		if !errors.Is(entry.Omission, kept) || entry.Err != nil {
			t.Fatalf("kept record = %+v, want the discrepancy as an omission", entry)
		}
		return
	}
	if entry.Err == nil || kept != errAny && !errors.Is(entry.Err, kept) {
		t.Fatalf("kept record = %+v, want error %v", entry, kept)
	}
}

func TestOSMCaptureSkipsAbsencesWhenAsked(t *testing.T) {
	catalog := newCatalog()
	catalog.seed(osm("relation/7"), 1)
	relations := &relationFake{body: sampleRelation(t), current: func(int64) ([]byte, error) { return nil, osmapi.ErrRelationGone }}
	capture := osmCapturer(relations, &coverageFake{}, catalog, extractedAt).Capture(context.Background(), SkipAbsences)
	if !capture.Complete || len(relations.confirmed)+len(capture.Withdrawals) != 0 || len(capture.Records) != 1 {
		t.Fatalf("capture = %+v after confirming %v", capture, relations.confirmed)
	}
}

func TestOSMCaptureWithoutTheSyncedRoutesFails(t *testing.T) {
	catalog := newCatalog()
	catalog.listErr = errUnavailable
	capture := osmCapturer(&relationFake{body: sampleRelation(t)}, &coverageFake{}, catalog, extractedAt).
		Capture(context.Background(), ConfirmAbsences)
	if !errors.Is(capture.Err, errUnavailable) || len(capture.Withdrawals) != 0 {
		t.Fatalf("capture = %+v, want a failed listing", capture)
	}
}

func TestOSMCaptureWithdrawsAConfirmedAbsence(t *testing.T) {
	id := osm("relation/7")
	catalog := newCatalog()
	catalog.seed(id, 1)
	relations := &relationFake{err: errUnavailable, current: func(int64) ([]byte, error) { return nil, osmapi.ErrRelationGone }}
	capture := osmCapturer(relations, &coverageFake{}, catalog, extractedAt).Capture(context.Background(), ConfirmAbsences)

	report := catalog.syncer().Run(context.Background(), []Capture{capture})[0]
	if !catalog.known[id].Withdrawn || report.Records[len(report.Records)-1].Outcome != Withdrawn {
		t.Fatalf("report = %+v, want the confirmed absence withdrawn", report)
	}
}

func TestOSMCaptureAppliesLimitInNumericRelationOrder(t *testing.T) {
	four, thirty := osm("relation/4"), osm("relation/30")
	catalog := newCatalog()
	syncer := catalog.syncer()
	syncer.Limit = NewAdmissionLimit(1)
	report := syncer.Run(context.Background(), []Capture{{
		Scope:   osmScope(),
		Records: []CapturedRecord{record(thirty), record(four)},
	}})[0]
	if len(report.Records) != 2 || report.Records[0].Identity != four || report.Records[0].Outcome != Added {
		t.Fatalf("first record = %+v, want %s added", report.Records[0], four)
	}
	if report.Records[1].Identity != thirty || report.Records[1].Outcome != Omitted || !errors.Is(report.Records[1].Omission, ErrDeferredNewRoute) {
		t.Fatalf("second record = %+v, want %s deferred", report.Records[1], thirty)
	}
}
