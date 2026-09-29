//go:build integration

package integration_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// failingRegistration fails the first Register of one key, modelling a
// registry outage while a new revision is prepared.
type failingRegistration struct {
	staging.Registry
	failKey string
	once    sync.Once
}

func (r *failingRegistration) Register(ctx context.Context, capability, reference string, point forecast.Point) (forecast.TargetReference, error) {
	failed := false
	if reference == r.failKey {
		r.once.Do(func() { failed = true })
	}
	if failed {
		return forecast.TargetReference{}, errors.New("injected registration failure")
	}
	return r.Registry.Register(ctx, capability, reference, point)
}

// deriveApproved edits approved revision 1 of routeID into revision number
// with its own text and approves it.
func deriveApproved(t *testing.T, f stagingFixture, routeID uuid.UUID, number int) {
	t.Helper()
	edit := drafts.EditInput{RouteID: routeID, RevisionNumber: 1, ShortDescriptionGL: drafts.Set("Texto revisado.")}
	if draft, err := f.drafts.Edit(context.Background(), edit); err != nil || draft.RevisionNumber != number {
		t.Fatalf("derive revision %d: %+v, %v", number, draft, err)
	}
	f.approve(t, routeID, number)
}

// assertOldPublicationUsable proves that revision 1 is still public with its
// only decision and that its references neither retire nor stop being active.
func assertOldPublicationUsable(t *testing.T, f stagingFixture, routeID uuid.UUID, first publication.Result) {
	t.Helper()
	assertPublicRevisionNumber(t, f.pool, routeID, 1)
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 1 || decisions[0].id != first.Decision.ID {
		t.Fatalf("decisions = %+v, want only %+v", decisions, first.Decision)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", outcomes: []string{"", "", ""}})
	assertRegisteredOnce(t, f.pool, first.Targets)
}

func TestRouteCatalogReplacementFaults_RegistrationFailureKeepsTheOldRevision(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 51)
	first := f.publishFirst(t, routeID)
	derivePointCorrection(t, f, routeID)

	for ordinal := range 3 {
		outage := &failingRegistration{Registry: f.registry, failKey: staging.SourceReference(routeID, 2, ordinal)}
		_, err := staging.NewUseCase(f.store, outage, time.Now).Stage(ctx, staging.StageInput{RouteID: routeID, RevisionNumber: 2})
		if !errors.Is(err, staging.ErrRegistryFailure) {
			t.Fatalf("stage with point %d failing: %v", ordinal, err)
		}
		if _, err := f.publisher(time.Now()).Promote(ctx, replacement(routeID, 2, publication.RouteState{PublicRevision: 1})); !errors.Is(err, publication.ErrNotStaged) {
			t.Fatalf("promote partial staging after point %d failed: %v", ordinal, err)
		}
		assertOldPublicationUsable(t, f, routeID, first)
	}
	f.stage(t, routeID, 2)
	if _, err := f.publisher(time.Now()).Promote(ctx, replacement(routeID, 2, publication.RouteState{PublicRevision: 1})); err != nil {
		t.Fatalf("promote after recovery: %v", err)
	}
	assertPublicRevisionNumber(t, f.pool, routeID, 2)
}

func TestRouteCatalogReplacementFaults_IneligibleOrFailedSwitchKeepsTheOldRevision(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 52)
	first := f.publishFirst(t, routeID)
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	edit := drafts.EditInput{RouteID: routeID, RevisionNumber: 1, PermissionExpiresAt: drafts.Set(expires)}
	if _, err := f.drafts.Edit(ctx, edit); err != nil {
		t.Fatalf("derive expiring revision 2: %v", err)
	}
	f.approve(t, routeID, 2)
	f.stage(t, routeID, 2)
	observed := replacement(routeID, 2, publication.RouteState{PublicRevision: 1})

	if _, err := f.publisher(expires).Promote(ctx, observed); !errors.Is(err, publication.ErrPermissionExpired) {
		t.Fatalf("promote at the expiry instant: %v", err)
	}
	assertOldPublicationUsable(t, f, routeID, first)

	for _, step := range []struct{ name, event, table, column string }{
		{"pointer switch", "UPDATE", "routes", "id"},
		{"decision", "INSERT", "route_publication_decisions", "route_id"},
		{"release of the old staging", "UPDATE", "route_target_stagings", "route_id"},
	} {
		remove := failStatementFor(t, f.pool, step.event, step.table, step.column, routeID)
		_, err := f.publisher(time.Now()).Promote(ctx, observed)
		remove()
		if !errors.Is(err, publication.ErrStorageFailure) {
			t.Fatalf("failure in the %s: %v, want ErrStorageFailure", step.name, err)
		}
		assertOldPublicationUsable(t, f, routeID, first)
	}
}

// A lost commit acknowledgement converges through an identical retry without
// retiring anything before the switch is proven.
func TestRouteCatalogReplacementFaults_LostAcknowledgementConverges(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 55)
	f.publishFirst(t, routeID)
	deriveApproved(t, f, routeID, 2)
	f.stage(t, routeID, 2)
	observed := replacement(routeID, 2, publication.RouteState{PublicRevision: 1})
	at := time.Now().UTC().Truncate(time.Microsecond)
	lost := publication.NewUseCase(lostAcknowledgementStore{Store: f.store}, f.useCase(at), func() time.Time { return at })

	if _, err := lost.Promote(ctx, observed); !errors.Is(err, publication.ErrStorageFailure) {
		t.Fatalf("lost acknowledgement: %v", err)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "pending", outcomes: []string{"", "", ""}})
	got, err := f.publisher(time.Now()).Promote(ctx, observed)
	if err != nil || !got.Decision.DecidedAt.Equal(at) || !got.Replaced.Retired {
		t.Fatalf("retry after lost acknowledgement = %+v, %v", got, err)
	}
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 2 {
		t.Fatalf("decisions = %+v, want two", decisions)
	}
	assertKeysInactive(t, f.pool, routeID, 1, 3)
}

func TestRouteCatalogReplacementFaults_ConcurrentReplacementsHaveOneWinner(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 53)
	f.publishFirst(t, routeID)
	deriveApproved(t, f, routeID, 2)
	deriveApproved(t, f, routeID, 3)
	f.stage(t, routeID, 2)
	f.stage(t, routeID, 3)

	errs := make(map[int]error)
	results := make(map[int]publication.Result)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, number := range []int{2, 3} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := f.publisher(time.Now()).Promote(ctx, replacement(routeID, number, publication.RouteState{PublicRevision: 1}))
			mu.Lock()
			defer mu.Unlock()
			errs[number], results[number] = err, got
		}()
	}
	wg.Wait()

	winner, loser := 2, 3
	if errs[2] != nil {
		winner, loser = 3, 2
	}
	if errs[winner] != nil || !errors.Is(errs[loser], publication.ErrConflict) {
		t.Fatalf("outcomes = %v, want one winner and one conflict", errs)
	}
	assertPublicRevisionNumber(t, f.pool, routeID, winner)
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 2 || decisions[1].revision != winner || replacedRevisionOf(t, f.pool, routeID, winner) != 1 {
		t.Fatalf("decisions = %+v", decisions)
	}
	assertStagingClosure(t, f.pool, routeID, 1, stagingClosure{status: "ready", retirement: "retired", attempts: 1, outcomes: []string{"deactivated", "deactivated", "deactivated"}})
	assertStagingClosure(t, f.pool, routeID, loser, stagingClosure{status: "ready", outcomes: []string{"", "", ""}})
	assertRegisteredOnce(t, f.pool, results[winner].Targets)

	// The loser may retry against the new state and replace the winner.
	if _, err := f.publisher(time.Now()).Promote(ctx, replacement(routeID, loser, publication.RouteState{PublicRevision: winner})); err != nil {
		t.Fatalf("loser retry: %v", err)
	}
	assertPublicRevisionNumber(t, f.pool, routeID, loser)
	assertKeysInactive(t, f.pool, routeID, winner, 3)
}

func TestRouteCatalogReplacementFaults_ConcurrentRepeatCancellationAndRetirement(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	routeID := f.importApproved(t, 54)
	f.publishFirst(t, routeID)
	deriveApproved(t, f, routeID, 2)
	f.stage(t, routeID, 2)
	observed := replacement(routeID, 2, publication.RouteState{PublicRevision: 1})

	var wg sync.WaitGroup
	promoteErrs := make([]error, 4)
	var cancelErr, retireErr error
	for i := range promoteErrs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, promoteErrs[i] = f.publisher(time.Now()).Promote(ctx, observed)
		}()
	}
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, cancelErr = f.useCase(time.Now()).Cancel(ctx, cancelRevision(routeID, 2))
	}()
	go func() {
		defer wg.Done()
		_, retireErr = f.useCase(time.Now()).RetireReleased(ctx, staging.RevisionKey{RouteID: routeID, RevisionNumber: 1})
	}()
	wg.Wait()

	race := raceOutcome{promote: promoteErrs, cancel: cancelErr, retire: retireErr, status: stagingStatus(t, f.pool, routeID, 2)}
	if cancelErr == nil {
		race.assertCancellationWon(t, f, routeID)
		return
	}
	race.assertPublicationWon(t)
	got, err := f.publisher(time.Now()).Promote(ctx, observed)
	if err != nil || !got.Replaced.Retired {
		t.Fatalf("final repeat = %+v, %v", got, err)
	}
	if decisions := publicationDecisions(t, f.pool, routeID); len(decisions) != 2 {
		t.Fatalf("decisions = %+v, want two", decisions)
	}
	assertKeysInactive(t, f.pool, routeID, 1, 3)
	assertRegisteredOnce(t, f.pool, got.Targets)
}

// raceOutcome holds what concurrent repeats of one replacement, a
// cancellation of the new revision and a retirement of the old one returned.
type raceOutcome struct {
	promote        []error
	cancel, retire error
	status         string
}

// assertCancellationWon proves that revision 2 never became public and
// revision 1 kept its publication and references.
func (r raceOutcome) assertCancellationWon(t *testing.T, f stagingFixture, routeID uuid.UUID) {
	t.Helper()
	for _, err := range r.promote {
		if !errors.Is(err, publication.ErrStagingClosed) {
			t.Fatalf("promotion after cancellation: %v", err)
		}
	}
	if r.status != "closed" || !errors.Is(r.retire, staging.ErrWrongState) {
		t.Fatalf("status = %s, retirement = %v", r.status, r.retire)
	}
	assertPublicRevisionNumber(t, f.pool, routeID, 1)
}

// assertPublicationWon proves that every repeat converged on the committed
// publication and that the published revision's staging stayed open.
func (r raceOutcome) assertPublicationWon(t *testing.T) {
	t.Helper()
	for _, err := range r.promote {
		if err != nil && !errors.Is(err, publication.ErrRetirementPending) {
			t.Fatalf("promotion = %v (cancel %v)", err, r.cancel)
		}
	}
	if !errors.Is(r.cancel, staging.ErrPublished) || r.status != "ready" {
		t.Fatalf("cancel = %v, status = %s", r.cancel, r.status)
	}
}
