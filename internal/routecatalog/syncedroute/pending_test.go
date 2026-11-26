package syncedroute_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

// recordingCloser returns a fixed closure outcome and records each request.
type recordingCloser struct {
	fakePublisher
	result staging.ClosureResult
	err    error
	closed []staging.CancelInput
}

func (c *recordingCloser) CloseSynced(ctx context.Context, in staging.CancelInput) (staging.ClosureResult, error) {
	if in.VerifySynced != nil {
		if err := in.VerifySynced(ctx); err != nil {
			return staging.ClosureResult{}, err
		}
	}
	c.closed = append(c.closed, in)
	return c.result, c.err
}

func savedClosure() staging.ClosureResult {
	return staging.ClosureResult{Closure: staging.Closure{Kind: staging.ClosureCancelled}}
}

func closingUseCase(store *fakeStore, closer *recordingCloser) *syncedroute.UseCase {
	return syncedroute.NewUseCase(store, closer, &fakePublisher{}, func() time.Time { return admitTime })
}

func assertClosed(t *testing.T, closer *recordingCloser, routeID uuid.UUID, numbers ...int) {
	t.Helper()
	got := make([]int, 0, len(closer.closed))
	for _, in := range closer.closed {
		if in.RouteID != routeID || in.Actor != "sync:osm" || strings.TrimSpace(in.Reason) == "" {
			t.Fatalf("closure request = %+v, want route %s by sync:osm with a reason", in, routeID)
		}
		got = append(got, in.RevisionNumber)
	}
	if !slices.Equal(got, numbers) {
		t.Fatalf("closed revisions = %v, want %v", got, numbers)
	}
}

func TestDiscardClosesThePendingRevisionOfARouteThatWasNeverPublic(t *testing.T) {
	for name, latest := range map[string]syncedroute.StoredRevision{
		"first revision": storedAs(1, digestA),
		"later revision": storedAs(3, digestB),
	} {
		t.Run(name, func(t *testing.T) {
			routeID := uuid.New()
			store := &fakeStore{known: &syncedroute.KnownRoute{RouteID: routeID, Latest: latest}}
			closer := &recordingCloser{result: savedClosure()}

			got, err := closingUseCase(store, closer).Discard(context.Background(), validRecord().Identity, latest.Number)

			want := syncedroute.Admission{Provider: syncedroute.ProviderOSM, RouteID: routeID, RevisionNumber: latest.Number}
			if err != nil || got != want {
				t.Fatalf("Discard = %+v, %v, want %+v", got, err, want)
			}
			assertClosed(t, closer, routeID, latest.Number)
		})
	}
}

func TestDiscardRefusesWithoutThePendingRevisionOfAnUnpublishedRoute(t *testing.T) {
	unavailable := errors.New("catalog unavailable")
	for name, tc := range map[string]struct {
		known   *syncedroute.KnownRoute
		findErr error
		pending int
		want    error
	}{
		"unknown route":       {pending: 1, want: publication.ErrConflict},
		"public revision":     {known: &syncedroute.KnownRoute{Public: storedAs(1, digestA), Latest: storedAs(2, digestB)}, pending: 2, want: publication.ErrConflict},
		"withdrawn route":     {known: &syncedroute.KnownRoute{Public: storedAs(1, digestA), Latest: storedAs(2, digestB), Withdrawn: true, RestoreAfter: 2}, pending: 2, want: publication.ErrConflict},
		"superseded revision": {known: &syncedroute.KnownRoute{Latest: storedAs(2, digestB)}, pending: 1, want: publication.ErrConflict},
		"unreadable catalog":  {findErr: unavailable, pending: 1, want: syncedroute.ErrStorageFailure},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.known != nil {
				tc.known.RouteID = uuid.New()
			}
			closer := &recordingCloser{result: savedClosure()}
			store := &fakeStore{known: tc.known, findErr: tc.findErr}

			got, err := closingUseCase(store, closer).Discard(context.Background(), validRecord().Identity, tc.pending)

			if got != (syncedroute.Admission{}) || !errors.Is(err, tc.want) {
				t.Fatalf("Discard = %+v, %v, want an empty admission and %v", got, err, tc.want)
			}
			assertClosed(t, closer, uuid.Nil)
		})
	}
}

func TestClosingAPendingRevisionReturnsItOnlyOnceTheClosureIsSaved(t *testing.T) {
	routeID := uuid.New()
	pending := syncedroute.Admission{Provider: syncedroute.ProviderOSM, RouteID: routeID, RevisionNumber: 1}
	for name, tc := range map[string]struct {
		result staging.ClosureResult
		err    error
		want   syncedroute.Admission
		errs   []error
	}{
		"retirement pending": {savedClosure(), staging.Failure(staging.ErrRetirementPending, errors.New("registry down")), pending, []error{staging.ErrRetirementPending}},
		"published first":    {staging.ClosureResult{}, staging.ErrPublished, syncedroute.Admission{}, []error{publication.ErrConflict, staging.ErrPublished}},
		"storage failure":    {staging.ClosureResult{}, staging.ErrStorageFailure, syncedroute.Admission{}, []error{syncedroute.ErrStorageFailure}},
	} {
		t.Run(name, func(t *testing.T) {
			store := &fakeStore{known: &syncedroute.KnownRoute{RouteID: routeID, Latest: storedAs(1, digestA)}}
			closer := &recordingCloser{result: tc.result, err: tc.err}

			got, err := closingUseCase(store, closer).Discard(context.Background(), validRecord().Identity, 1)

			if got != tc.want || err == nil {
				t.Fatalf("Discard = %+v, %v, want %+v with an error", got, err, tc.want)
			}
			for _, want := range tc.errs {
				if !errors.Is(err, want) {
					t.Fatalf("Discard error = %v, want %v", err, want)
				}
			}
		})
	}
}

func TestReadmittingPublicContentReportsAWinningReplacementAsAConflict(t *testing.T) {
	routeID := uuid.New()
	store := &fakeStore{assessment: eligible(), known: &syncedroute.KnownRoute{
		RouteID: routeID, Public: storedAs(1, digestA), Latest: storedAs(2, digestB),
	}}
	closer := &recordingCloser{err: staging.ErrPublished}
	record := validRecord()
	record.Source.ContentSHA256 = digestA

	got, err := closingUseCase(store, closer).Admit(context.Background(), record)

	if got != (syncedroute.Admission{}) || !errors.Is(err, publication.ErrConflict) || !errors.Is(err, staging.ErrPublished) {
		t.Fatalf("Admit = %+v, %v, want an empty admission and a publication conflict", got, err)
	}
	assertClosed(t, closer, routeID, 2)
}

func TestCloseVetoedClosesOnlyAReplacementTheSourceWithdrawalBlocks(t *testing.T) {
	public := storedAs(1, digestA)
	for name, tc := range map[string]struct {
		known  *syncedroute.KnownRoute
		closes []int
	}{
		"blocked replacement":       {&syncedroute.KnownRoute{Public: public, Latest: storedAs(2, digestB), Withdrawn: true, RestoreAfter: 2, SourceWithdrawnThrough: 2}, []int{2}},
		"no replacement":            {&syncedroute.KnownRoute{Public: public, Latest: public, Withdrawn: true, RestoreAfter: 1, SourceWithdrawnThrough: 1}, nil},
		"admitted after withdrawal": {&syncedroute.KnownRoute{Public: public, Latest: storedAs(3, digestB), Withdrawn: true, RestoreAfter: 2, SourceWithdrawnThrough: 2}, nil},
		"lifted manual block":       {&syncedroute.KnownRoute{Public: public, Latest: storedAs(2, digestB), Withdrawn: true, RestoreAfter: 2}, nil},
		"route still public":        {&syncedroute.KnownRoute{Public: public, Latest: storedAs(2, digestB)}, nil},
		"unknown route":             {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			routeID := uuid.New()
			if tc.known != nil {
				tc.known.RouteID = routeID
			}
			closer := &recordingCloser{result: savedClosure()}

			got, err := closingUseCase(&fakeStore{known: tc.known}, closer).CloseVetoed(context.Background(), validRecord().Identity)

			want := syncedroute.Admission{}
			if len(tc.closes) == 1 {
				want = syncedroute.Admission{Provider: syncedroute.ProviderOSM, RouteID: routeID, RevisionNumber: tc.closes[0]}
			}
			if err != nil || got != want {
				t.Fatalf("CloseVetoed = %+v, %v, want %+v", got, err, want)
			}
			assertClosed(t, closer, routeID, tc.closes...)
		})
	}
}
