package publication_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

func promoteInput(c publication.Candidate, actor string) publication.PromoteInput {
	return publication.PromoteInput{RouteID: c.RouteID, RevisionNumber: c.Number, Actor: actor}
}

func TestPromotePublishesFullyStagedRevision(t *testing.T) {
	for _, n := range []int{3, 5} {
		c := stagedCandidate(n)
		// Stored references may arrive in any order; the result is editorial.
		slices.Reverse(c.Staging.References)
		store := newFakeStore(c)

		got, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime)).Promote(context.Background(), promoteInput(c, "editora"))
		if err != nil {
			t.Fatalf("%d points: Promote: %v", n, err)
		}

		assertEditorialTargets(t, c.RouteID, got.Targets, n)
		wantDecision := publication.Decision{ID: 1, Actor: "editora", DecidedAt: promoteTime}
		if got.RouteID != c.RouteID || got.RevisionNumber != 2 || got.Decision != wantDecision {
			t.Errorf("%d points: result = %+v", n, got)
		}
		if !store.public() || len(store.decisions) != 1 {
			t.Errorf("%d points: public = %v, decisions = %+v", n, store.public(), store.decisions)
		}
	}
}

// assertEditorialTargets checks that targets carry revision 2's keys and the
// target revisions 100+ordinal in editorial order.
func assertEditorialTargets(t *testing.T, routeID uuid.UUID, targets []staging.Target, n int) {
	t.Helper()
	want := make([]staging.Target, n)
	for i := range want {
		want[i] = staging.Target{Ordinal: i, SourceReference: staging.SourceReference(routeID, 2, i), TargetRevision: forecast.TargetRevisionID(100 + i)}
	}
	if !slices.Equal(targets, want) {
		t.Errorf("targets = %+v, want %+v", targets, want)
	}
}

func TestPromoteKeepsIneligibleRevisionsPrivate(t *testing.T) {
	expiry := promoteTime
	cases := []struct {
		name   string
		mutate func(*publication.Candidate)
		want   error
	}{
		{"draft", func(c *publication.Candidate) { c.State = routecatalog.StateDraft }, publication.ErrWrongState},
		{"validated", func(c *publication.Candidate) { c.State = routecatalog.StateValidated }, publication.ErrWrongState},
		{"rejected", func(c *publication.Candidate) { c.State = routecatalog.StateRejected }, publication.ErrWrongState},
		{"consumed by a duplicate resolution", func(c *publication.Candidate) { c.Consumed = true }, publication.ErrWrongState},
		{"never staged", func(c *publication.Candidate) { c.Staging = nil }, publication.ErrNotStaged},
		{"incomplete staging", func(c *publication.Candidate) {
			c.Staging.Status = staging.StatusStaging
			c.Staging.References[1].TargetRevision = 0
		}, publication.ErrNotStaged},
		{"cancelled staging retiring", func(c *publication.Candidate) {
			c.Staging.Status, c.Staging.Retirement = staging.StatusClosed, staging.RetirementPending
			c.Staging.Closure = &staging.Closure{Kind: staging.ClosureCancelled, ClosedAt: promoteTime.Add(-time.Hour)}
		}, publication.ErrStagingClosed},
		{"expired staging retired", func(c *publication.Candidate) {
			c.Staging.Status, c.Staging.Retirement = staging.StatusClosed, staging.RetirementRetired
			c.Staging.Closure = &staging.Closure{Kind: staging.ClosurePermissionExpired, ClosedAt: promoteTime.Add(-time.Hour)}
		}, publication.ErrStagingClosed},
		{"permission expires exactly at the instant", func(c *publication.Candidate) { c.PermissionExpiresAt = &expiry }, publication.ErrPermissionExpired},
		{"permission expired earlier", func(c *publication.Candidate) {
			earlier := expiry.Add(-time.Hour)
			c.PermissionExpiresAt = &earlier
		}, publication.ErrPermissionExpired},
		{"another revision became public unobserved", func(c *publication.Candidate) {
			c.Current = &publication.PublicRevision{ID: 40, Number: 1}
		}, publication.ErrConflict},
		{"public without a publication decision", func(c *publication.Candidate) {
			c.Published, c.Current = true, &publication.PublicRevision{ID: c.ID, Number: c.Number}
		}, publication.ErrCorruptData},
		{"published earlier but no longer public", func(c *publication.Candidate) {
			c.Decision = &publication.Decision{ID: 9, Actor: "editora", DecidedAt: promoteTime.Add(-time.Hour)}
		}, publication.ErrWrongState},
		{"two points", func(c *publication.Candidate) {
			c.Points, c.Staging.References = c.Points[:2], c.Staging.References[:2]
		}, publication.ErrCorruptData},
		{"six points", func(c *publication.Candidate) {
			c.Points = append(c.Points, staging.StoredPoint{Ordinal: 5, GPXIndex: 5})
		}, publication.ErrCorruptData},
		{"noncontiguous ordinals", func(c *publication.Candidate) { c.Points[2].Ordinal = 4 }, publication.ErrCorruptData},
		{"duplicate ordinals", func(c *publication.Candidate) { c.Points[2].Ordinal = 1 }, publication.ErrCorruptData},
		{"missing reference", func(c *publication.Candidate) { c.Staging.References = c.Staging.References[:4] }, publication.ErrCorruptData},
		{"ready reference without target id", func(c *publication.Candidate) { c.Staging.References[3].TargetRevision = 0 }, publication.ErrCorruptData},
		{"negative target id", func(c *publication.Candidate) { c.Staging.References[3].TargetRevision = -1 }, publication.ErrCorruptData},
		{"reference of another revision", func(c *publication.Candidate) {
			c.Staging.References[0].SourceReference = staging.SourceReference(c.RouteID, 1, 0)
		}, publication.ErrCorruptData},
		{"reference at another coordinate", func(c *publication.Candidate) {
			c.Staging.References[4].Point = forecast.Point{Latitude: track[5].Latitude, Longitude: track[5].Longitude}
		}, publication.ErrCorruptData},
		{"ready reference already retired", func(c *publication.Candidate) {
			c.Staging.References[2].Retired = staging.RetiredDeactivated
		}, publication.ErrCorruptData},
		{"ready staging with retirement state", func(c *publication.Candidate) {
			c.Staging.Retirement = staging.RetirementPending
		}, publication.ErrCorruptData},
		{"unknown staging status", func(c *publication.Candidate) { c.Staging.Status = "published" }, publication.ErrCorruptData},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := stagedCandidate(5)
			tc.mutate(&c)
			store := newFakeStore(c)
			wasPublic := c.Published

			_, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime)).Promote(context.Background(), promoteInput(c, "editora"))
			if !errors.Is(err, tc.want) {
				t.Fatalf("Promote: %v, want %v", err, tc.want)
			}
			if store.public() != wasPublic || len(store.decisions) != 0 {
				t.Fatalf("ineligible revision changed publication: public = %v, decisions = %+v", store.public(), store.decisions)
			}
		})
	}
}

// TestPromoteKeepsOriginsApart proves that each origin publishes only through
// its own path and state: a validated synced revision through the synced path,
// and an approved manual revision through the manual one.
func TestPromoteKeepsOriginsApart(t *testing.T) {
	manual, synced := routecatalog.OriginManual, routecatalog.OriginSynced
	cases := []struct {
		name           string
		stored, caller routecatalog.Origin
		state          routecatalog.EditorialState
		published      bool
	}{
		{"validated synced revision by sync", synced, synced, routecatalog.StateValidated, true},
		{"validated synced revision by an editor", synced, manual, routecatalog.StateValidated, false},
		{"approved manual revision by sync", manual, synced, routecatalog.StateApproved, false},
		{"validated manual revision by sync", manual, synced, routecatalog.StateValidated, false},
		{"approved synced revision by sync", synced, synced, routecatalog.StateApproved, false},
		{"draft synced revision by sync", synced, synced, routecatalog.StateDraft, false},
		{"rejected synced revision by sync", synced, synced, routecatalog.StateRejected, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := stagedCandidate(3)
			c.Origin, c.State = tc.stored, tc.state
			if c.Origin == synced {
				c.SyncActor = "sync:osm"
			}
			store := newFakeStore(c)
			in := promoteInput(c, "sync:osm")
			in.Origin = tc.caller

			_, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime)).Promote(context.Background(), in)

			if tc.published && err != nil {
				t.Fatalf("Promote: %v", err)
			}
			if !tc.published && !errors.Is(err, publication.ErrWrongState) {
				t.Fatalf("Promote: %v, want ErrWrongState", err)
			}
			if store.public() != tc.published {
				t.Fatalf("public = %v, want %v", store.public(), tc.published)
			}
		})
	}
}

func TestPromoteConfirmsAPublicRevisionOnlyThroughItsOrigin(t *testing.T) {
	c := stagedCandidate(3)
	c.Published, c.Current = true, &publication.PublicRevision{ID: c.ID, Number: c.Number}
	c.Decision = &publication.Decision{ID: 9, Actor: "editora", DecidedAt: promoteTime.Add(-time.Hour)}
	in := promoteInput(c, "sync:osm")
	in.Origin = routecatalog.OriginSynced

	_, err := publication.NewUseCase(newFakeStore(c), &fakeRetirer{}, fixedClock(promoteTime)).Promote(context.Background(), in)
	if !errors.Is(err, publication.ErrWrongState) {
		t.Fatalf("Promote: %v, want ErrWrongState", err)
	}
}

func TestPromoteRefusesAnActorFromAnotherProvider(t *testing.T) {
	c := stagedCandidate(3)
	c.Origin, c.State = routecatalog.OriginSynced, routecatalog.StateValidated
	c.SyncActor = "sync:xunta"
	store := newFakeStore(c)
	in := promoteInput(c, "sync:osm")
	in.Origin = routecatalog.OriginSynced

	_, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime)).Promote(context.Background(), in)
	if !errors.Is(err, publication.ErrWrongState) || store.public() {
		t.Fatalf("Promote with an unrelated actor: %v, public = %v", err, store.public())
	}
}

func TestPromoteRefusesAManualRevisionUnderASourceIdentity(t *testing.T) {
	c := stagedCandidate(3)
	c.SyncActor = "sync:xunta"
	store := newFakeStore(c)

	_, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime)).Promote(context.Background(), promoteInput(c, "editor"))
	if !errors.Is(err, publication.ErrWrongState) || store.public() {
		t.Fatalf("Promote a manual revision under a source identity: %v, public = %v", err, store.public())
	}
}

func TestPromoteWrongStateKindsMatchTheCategory(t *testing.T) {
	for _, err := range []error{publication.ErrNotStaged, publication.ErrStagingClosed, publication.ErrPermissionExpired} {
		if !errors.Is(err, publication.ErrWrongState) {
			t.Errorf("%v does not match ErrWrongState", err)
		}
		if errors.Is(err, publication.ErrConflict) || errors.Is(publication.ErrWrongState, err) {
			t.Errorf("%v matches an unrelated category", err)
		}
	}
}

func TestPromoteJustBeforeExpiryPublishes(t *testing.T) {
	c := stagedCandidate(3)
	expiry := promoteTime.Add(time.Microsecond)
	c.PermissionExpiresAt = &expiry
	store := newFakeStore(c)

	if _, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime)).Promote(context.Background(), promoteInput(c, "editora")); err != nil {
		t.Fatalf("Promote just before expiry: %v", err)
	}
	if !store.public() {
		t.Fatal("revision is not public")
	}
}

func TestPromoteRejectsZeroDecisionInstant(t *testing.T) {
	c := stagedCandidate(3)
	store := newFakeStore(c)

	_, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(time.Time{})).Promote(context.Background(), promoteInput(c, "editora"))
	if !errors.Is(err, publication.ErrInvalidInput) {
		t.Fatalf("Promote with zero decision instant: %v, want ErrInvalidInput", err)
	}
	if store.public() || len(store.decisions) != 0 {
		t.Fatalf("zero decision instant changed publication: public = %v, decisions = %+v", store.public(), store.decisions)
	}
}

func TestPromoteRepeatReturnsTheOriginalDecision(t *testing.T) {
	c := stagedCandidate(4)
	expiry := promoteTime.Add(time.Hour)
	c.PermissionExpiresAt = &expiry
	store := newFakeStore(c)
	first, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime)).Promote(context.Background(), promoteInput(c, "editora"))
	if err != nil {
		t.Fatalf("first Promote: %v", err)
	}

	// A later request by another actor, after the permission expired, only
	// confirms the committed publication.
	later := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(expiry.Add(time.Hour)))
	again, err := later.Promote(context.Background(), promoteInput(c, "revisor"))
	if err != nil {
		t.Fatalf("repeated Promote: %v", err)
	}
	if again.Decision != first.Decision || !slices.Equal(again.Targets, first.Targets) {
		t.Fatalf("repeat = %+v, want %+v", again, first)
	}
	if len(store.decisions) != 1 {
		t.Fatalf("repeat recorded decisions %+v", store.decisions)
	}
}

func TestPromoteRepeatRefusesCorruptPublishedMapping(t *testing.T) {
	c := stagedCandidate(3)
	store := newFakeStore(c)
	uc := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime))
	if _, err := uc.Promote(context.Background(), promoteInput(c, "editora")); err != nil {
		t.Fatalf("Promote: %v", err)
	}
	store.candidate.Staging.References[1].TargetRevision = 0

	if _, err := uc.Promote(context.Background(), promoteInput(c, "editora")); !errors.Is(err, publication.ErrCorruptData) {
		t.Fatalf("repeat over a corrupt mapping: %v, want ErrCorruptData", err)
	}
}

func TestPromoteFailureLeavesTheRoutePrivate(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*fakeStore)
		want  error
	}{
		{"load fails", func(s *fakeStore) { s.failLoad = errInjected }, publication.ErrStorageFailure},
		{"publish fails", func(s *fakeStore) { s.failPublish = errInjected }, publication.ErrStorageFailure},
		{"route published concurrently", func(s *fakeStore) { s.failPublish = publication.ErrConflict }, publication.ErrConflict},
		{"revision missing", func(s *fakeStore) { s.missing = true }, publication.ErrNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := stagedCandidate(3)
			store := newFakeStore(c)
			tc.setup(store)

			_, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime)).Promote(context.Background(), promoteInput(c, "editora"))
			if !errors.Is(err, tc.want) {
				t.Fatalf("Promote: %v, want %v", err, tc.want)
			}
			if strings.Contains(err.Error(), "42.880") {
				t.Fatalf("error leaks its cause: %q", err)
			}
			if store.public() || len(store.decisions) != 0 {
				t.Fatalf("failure left publication: public = %v, decisions = %+v", store.public(), store.decisions)
			}
		})
	}
}

func TestPromoteRecoversALostCommitAcknowledgement(t *testing.T) {
	c := stagedCandidate(3)
	store := newFakeStore(c)
	store.loseCommit = errInjected
	uc := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime))

	if _, err := uc.Promote(context.Background(), promoteInput(c, "editora")); !errors.Is(err, publication.ErrStorageFailure) {
		t.Fatalf("Promote with a lost acknowledgement: %v, want ErrStorageFailure", err)
	}
	got, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime.Add(time.Minute))).Promote(context.Background(), promoteInput(c, "revisor"))
	if err != nil {
		t.Fatalf("repeat after a lost acknowledgement: %v", err)
	}
	want := publication.Decision{ID: 1, Actor: "editora", DecidedAt: promoteTime}
	if got.Decision != want || len(store.decisions) != 1 {
		t.Fatalf("recovered decision = %+v (decisions %+v), want %+v", got.Decision, store.decisions, want)
	}
}

func TestPromoteRejectsInvalidInputWithoutStorage(t *testing.T) {
	valid := publication.PromoteInput{RouteID: uuid.New(), RevisionNumber: 1, Actor: "editora"}
	cases := map[string]func(*publication.PromoteInput){
		"nil route":         func(in *publication.PromoteInput) { in.RouteID = uuid.Nil },
		"zero revision":     func(in *publication.PromoteInput) { in.RevisionNumber = 0 },
		"negative revision": func(in *publication.PromoteInput) { in.RevisionNumber = -1 },
		"revision overflow": func(in *publication.PromoteInput) { in.RevisionNumber = 1 << 31 },
		"blank actor":       func(in *publication.PromoteInput) { in.Actor = " \t" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			in := valid
			mutate(&in)
			store := newFakeStore(stagedCandidate(3))

			_, err := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime)).Promote(context.Background(), in)
			if !errors.Is(err, publication.ErrInvalidInput) || store.sessions != 0 {
				t.Fatalf("Promote: %v after %d sessions, want ErrInvalidInput without storage", err, store.sessions)
			}
		})
	}
}
