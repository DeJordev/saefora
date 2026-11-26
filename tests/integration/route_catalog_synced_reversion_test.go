//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

func TestRouteCatalogSyncedReadmission_PublicContentClosesAnUnstagedReplacement(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	original := syncedRecord(6)
	public := f.admitPublished(t, original)
	changed := syncedChange(original, "ef")
	pending := f.admit(t, changed)

	assertReadmitted(t, f, original, public.RouteID, 1, 2)
	if _, err := f.synced(nil).Publish(ctx, pending); !errors.Is(err, staging.ErrClosed) {
		t.Fatalf("publish stale admission: %v, want ErrClosed", err)
	}
	assertStagingClosure(t, f.pool, pending.RouteID, 2, stagingClosure{
		status: "closed", kind: "cancelled", actor: "sync:xunta", retirement: "retired", attempts: 1,
	})
	assertPublicRevisionNumber(t, f.pool, public.RouteID, 1)
	assertKeysRegistered(t, f.pool, public.RouteID, 1, 3)

	readmitted := assertReadmitted(t, f, changed, public.RouteID, 3, 3)
	if _, err := f.synced(nil).Publish(ctx, readmitted); err != nil {
		t.Fatalf("publish new admission of the same content: %v", err)
	}
	assertPublicRevisionNumber(t, f.pool, public.RouteID, 3)
}

func TestRouteCatalogSyncedReadmission_PublicContentPersistsClosureAndRetriesRetirement(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	original := syncedRecord(6)
	public := f.admitPublished(t, original)
	pending := f.admit(t, syncedChange(original, "ef"))
	stager := staging.NewUseCase(f.store, f.registry, func() time.Time { return reviewTime })
	if _, err := stager.Stage(ctx, staging.StageInput{
		RouteID: pending.RouteID, RevisionNumber: pending.RevisionNumber, Origin: routecatalog.OriginSynced,
	}); err != nil {
		t.Fatalf("prepare replacement: %v", err)
	}
	assertKeysRegistered(t, f.pool, pending.RouteID, 2, 3)

	got, err := f.synced(refusingRetirement{f.registry}).Admit(ctx, original)
	if got != public || !errors.Is(err, staging.ErrRetirementPending) {
		t.Fatalf("readmission = %+v, %v, want %+v and pending retirement", got, err, public)
	}
	if _, err := f.synced(nil).Publish(ctx, pending); !errors.Is(err, staging.ErrClosed) {
		t.Fatalf("publish stale prepared admission: %v, want ErrClosed", err)
	}
	assertPublicRevisionNumber(t, f.pool, public.RouteID, 1)
	assertKeysRegistered(t, f.pool, public.RouteID, 1, 3)

	report, err := stager.Reconcile(ctx, 10)
	if err != nil || len(report.Outcomes) != 1 || report.Outcomes[0].RevisionNumber != 2 ||
		!report.Outcomes[0].Retired || report.Outcomes[0].Err != nil {
		t.Fatalf("reconcile = %+v, %v, want retirement of revision 2", report, err)
	}
	assertReadmitted(t, f, original, public.RouteID, 1, 2)
	assertStagingClosure(t, f.pool, pending.RouteID, 2, stagingClosure{
		status: "closed", kind: "cancelled", actor: "sync:xunta", retirement: "retired", attempts: 2,
		outcomes: []string{"deactivated", "deactivated", "deactivated"},
	})
	assertKeysInactive(t, f.pool, pending.RouteID, 2, 3)
}

// publishingAfterRead lets publication win after admission has observed a
// private replacement, while both operations use the real store.
type publishingAfterRead struct {
	syncedroute.Store
	publish func() error
}

func (s publishingAfterRead) FindRoute(ctx context.Context, id syncedroute.Identity) (*syncedroute.KnownRoute, error) {
	known, err := s.Store.FindRoute(ctx, id)
	if err != nil {
		return nil, err
	}
	return known, s.publish()
}

func TestRouteCatalogSyncedReadmission_PublicContentConflictsWhenReplacementWinsPublication(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	original := syncedRecord(6)
	public := f.admitPublished(t, original)
	pending := f.admit(t, syncedChange(original, "ef"))
	now := func() time.Time { return reviewTime }
	stager := staging.NewUseCase(f.store, f.registry, now)
	store := publishingAfterRead{Store: f.store, publish: func() error {
		_, err := f.synced(nil).Publish(ctx, pending)
		return err
	}}
	uc := syncedroute.NewUseCase(store, stager, nil, now)

	got, err := uc.Admit(ctx, original)
	if got != (syncedroute.Admission{}) || !errors.Is(err, staging.ErrPublished) {
		t.Fatalf("readmission after concurrent publication = %+v, %v, want an empty admission and ErrPublished", got, err)
	}
	assertSyncedRevisions(t, f, public.RouteID, 2)
	assertPublicRevisionNumber(t, f.pool, public.RouteID, 2)
	assertKeysRegistered(t, f.pool, public.RouteID, 2, 3)

	assertReadmitted(t, f, original, public.RouteID, 3, 3)
	assertPublicRevisionNumber(t, f.pool, public.RouteID, 2)
}
