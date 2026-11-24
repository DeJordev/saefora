package syncedroute_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

// digests of the contents that a known route's revisions may hold.
var digestA, digestB, digestC = strings.Repeat("aa", 32), strings.Repeat("bb", 32), strings.Repeat("cc", 32)

func storedAs(number int, digest string) syncedroute.StoredRevision {
	return syncedroute.StoredRevision{Number: number, ContentSHA256: digest}
}

func TestAdmitReadmitsAKnownIdentity(t *testing.T) {
	published, pending := storedAs(1, digestA), storedAs(2, digestB)
	cases := map[string]struct {
		public, latest syncedroute.StoredRevision
		digest         string
		want           int
		stores         bool
	}{
		"public content":                      {published, published, digestA, 1, false},
		"public content over a pending one":   {published, pending, digestA, 1, false},
		"pending replacement content":         {published, pending, digestB, 2, false},
		"pending first content":               {syncedroute.StoredRevision{}, published, digestA, 1, false},
		"changed public content":              {published, published, digestB, 2, true},
		"changed pending replacement content": {published, pending, digestC, 3, true},
		"changed pending first content":       {syncedroute.StoredRevision{}, published, digestB, 2, true},
		"content replaced earlier":            {pending, pending, digestA, 3, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			known := &syncedroute.KnownRoute{RouteID: uuid.New(), Public: tc.public, Latest: tc.latest}
			store := &fakeStore{assessment: eligible(), known: known}
			rec := validRecord()
			rec.Source.ContentSHA256 = tc.digest

			got, err := newUseCase(store, &fakePublisher{}).Admit(context.Background(), rec)

			want := syncedroute.Admission{Provider: syncedroute.ProviderOSM, RouteID: known.RouteID, RevisionNumber: tc.want}
			if err != nil || got != want {
				t.Fatalf("Admit = %+v, %v, want %+v", got, err, want)
			}
			if (len(store.stored) == 1) != tc.stores {
				t.Fatalf("stored %+v, want a stored revision: %t", store.stored, tc.stores)
			}
			if tc.stores && (store.stored[0].RouteID != known.RouteID || store.stored[0].Number != tc.want || store.stored[0].Actor != "sync:osm") {
				t.Fatalf("stored %+v, want revision %d of the known route", store.stored[0], tc.want)
			}
		})
	}
}

func TestAdmitOmitsAnUnsuitableReplacement(t *testing.T) {
	published := storedAs(1, digestA)
	known := &syncedroute.KnownRoute{RouteID: uuid.New(), Public: published, Latest: published}
	assessment := eligible()
	assessment.Duplicates = []duplicates.Candidate{{MatchKind: duplicates.MatchKindExact}}
	store := &fakeStore{assessment: assessment, known: known}

	_, err := newUseCase(store, &fakePublisher{}).Admit(context.Background(), validRecord())

	assertOmitted(t, store, err, syncedroute.ReasonDuplicate)
}

func TestAdmitRefusesAWithdrawnRoute(t *testing.T) {
	published := storedAs(1, digestA)
	for name, digest := range map[string]string{"same content": digestA, "changed content": digestB} {
		t.Run(name, func(t *testing.T) {
			known := &syncedroute.KnownRoute{RouteID: uuid.New(), Public: published, Latest: published, Withdrawn: true}
			store := &fakeStore{assessment: eligible(), known: known}
			rec := validRecord()
			rec.Source.ContentSHA256 = digest

			_, err := newUseCase(store, &fakePublisher{}).Admit(context.Background(), rec)

			if !errors.Is(err, syncedroute.ErrWithdrawn) || len(store.stored) != 0 {
				t.Fatalf("Admit: %v with %+v stored, want ErrWithdrawn and nothing", err, store.stored)
			}
		})
	}
}

func TestAdmitStoresNothingWhenTheIdentityCannotBeRead(t *testing.T) {
	store := &fakeStore{assessment: eligible(), findErr: errors.New("connection reset by 10.0.0.1")}
	_, err := newUseCase(store, &fakePublisher{}).Admit(context.Background(), validRecord())
	if !errors.Is(err, syncedroute.ErrStorageFailure) || strings.Contains(err.Error(), "10.0.0.1") || len(store.stored) != 0 {
		t.Fatalf("Admit: %v with %+v stored, want a safe ErrStorageFailure and nothing", err, store.stored)
	}
}
