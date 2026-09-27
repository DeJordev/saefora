package review_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

func validateInput(store *fakeStore) review.ValidateInput {
	return review.ValidateInput{RouteID: store.rev.RouteID, RevisionNumber: 1, Actor: "editora", DecidedAt: decisionTime}
}

func approveInput(store *fakeStore) review.ApproveInput {
	return review.ApproveInput{RouteID: store.rev.RouteID, RevisionNumber: 1, Actor: "editora", DecidedAt: decisionTime.Add(time.Hour)}
}

func rejectInput(store *fakeStore, reasons ...string) review.RejectInput {
	return review.RejectInput{RouteID: store.rev.RouteID, RevisionNumber: 1, Actor: "editora", DecidedAt: decisionTime, Reasons: reasons}
}

func TestInputValidationPrecedesStorage(t *testing.T) {
	store := newFakeStore()
	store.missing = true
	uc := review.NewUseCase(store)
	incomplete := affirmativeFinding()
	incomplete.Evidence = " "
	valid := validateInput(store)
	cases := map[string]func() error{
		"nil route": func() error {
			in := valid
			in.RouteID = uuid.Nil
			_, err := uc.Validate(context.Background(), in)
			return err
		},
		"zero revision": func() error {
			in := valid
			in.RevisionNumber = 0
			_, err := uc.Validate(context.Background(), in)
			return err
		},
		"overflow revision": func() error {
			in := valid
			in.RevisionNumber = 1 << 31
			_, err := uc.Validate(context.Background(), in)
			return err
		},
		"blank actor": func() error {
			in := approveInput(store)
			in.Actor = " \t"
			_, err := uc.Approve(context.Background(), in)
			return err
		},
		"zero time": func() error {
			in := approveInput(store)
			in.DecidedAt = time.Time{}
			_, err := uc.Approve(context.Background(), in)
			return err
		},
		"incomplete finding": func() error {
			in := valid
			in.ManualFinding = incomplete
			_, err := uc.Validate(context.Background(), in)
			return err
		},
		"no reasons":   func() error { _, err := uc.Reject(context.Background(), rejectInput(store)); return err },
		"blank reason": func() error { _, err := uc.Reject(context.Background(), rejectInput(store, "ok", "  ")); return err },
		"reject actor": func() error {
			in := rejectInput(store, "x")
			in.Actor = ""
			_, err := uc.Reject(context.Background(), in)
			return err
		},
		"approve route": func() error {
			in := approveInput(store)
			in.RouteID = uuid.Nil
			_, err := uc.Approve(context.Background(), in)
			return err
		},
	}
	for name, call := range cases {
		if err := call(); !errors.Is(err, review.ErrInvalidInput) {
			t.Errorf("%s: expected ErrInvalidInput before storage, got %v", name, err)
		}
	}
}

func TestValidateThenApproveRecordsAuditedPrivateDecisions(t *testing.T) {
	store := newFakeStore()
	uc := review.NewUseCase(store)

	validated, err := uc.Validate(context.Background(), validateInput(store))
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	approved, err := uc.Approve(context.Background(), approveInput(store))
	if err != nil {
		t.Fatalf("approve: %v", err)
	}

	assertResults(t, store, validated, approved)
	assertAudit(t, store)
}

func assertResults(t *testing.T, store *fakeStore, validated, approved review.Result) {
	t.Helper()
	if validated.State != routecatalog.StateValidated || approved.State != routecatalog.StateApproved {
		t.Fatalf("states = %s, %s", validated.State, approved.State)
	}
	if validated.DecisionID == approved.DecisionID || validated.RouteID != store.rev.RouteID || approved.RevisionNumber != 1 {
		t.Fatalf("unexpected results %+v %+v", validated, approved)
	}
}

func assertAudit(t *testing.T, store *fakeStore) {
	t.Helper()
	if len(store.committed) != 2 {
		t.Fatalf("expected two audited decisions, got %d", len(store.committed))
	}
	validation, approval := store.committed[0], store.committed[1]
	assertValidationAudit(t, validation)
	if approval.ContentDigest != validation.ContentDigest {
		t.Fatal("approval must record the frozen content digest that passed validation")
	}
	if approval.Previous != routecatalog.StateValidated || approval.Kind != review.DecisionApprove {
		t.Fatalf("approval transition = %+v", approval)
	}
}

func assertValidationAudit(t *testing.T, validation review.NewDecision) {
	t.Helper()
	if validation.Actor != "editora" || !validation.DecidedAt.Equal(decisionTime) || validation.Previous != routecatalog.StateDraft {
		t.Fatalf("validation audit incomplete: %+v", validation)
	}
	if validation.ContentDigest == "" {
		t.Fatal("validation must digest the content it froze")
	}
	if validation.Geography == nil || validation.Geography.TrackIdentity == "" || validation.Finding != nil {
		t.Fatalf("validation must keep its geographic outcome and no unneeded finding: %+v", validation)
	}
}

func TestTransitionTable(t *testing.T) {
	cases := []struct {
		name    string
		state   routecatalog.EditorialState
		mutate  func(*review.Revision)
		decide  func(*review.UseCase, *fakeStore) (review.Result, error)
		want    routecatalog.EditorialState
		wantErr error
	}{
		{"validate draft", routecatalog.StateDraft, nil, validate, routecatalog.StateValidated, nil},
		{"reject draft", routecatalog.StateDraft, nil, reject, routecatalog.StateRejected, nil},
		{"approve validated", routecatalog.StateValidated, withValidation, approve, routecatalog.StateApproved, nil},
		{"reject validated", routecatalog.StateValidated, withValidation, reject, routecatalog.StateRejected, nil},
		{"approve draft", routecatalog.StateDraft, nil, approve, "", review.ErrWrongState},
		{"validate validated", routecatalog.StateValidated, nil, validate, "", review.ErrConflict},
		{"approve approved", routecatalog.StateApproved, nil, approve, "", review.ErrConflict},
		{"reject approved", routecatalog.StateApproved, nil, reject, "", review.ErrConflict},
		{"validate rejected", routecatalog.StateRejected, nil, validate, "", review.ErrConflict},
		{"approve rejected", routecatalog.StateRejected, nil, approve, "", review.ErrConflict},
		{"validate published", routecatalog.StateDraft, func(r *review.Revision) { r.Published = true }, validate, "", review.ErrPublished},
		{"reject published", routecatalog.StateValidated, func(r *review.Revision) { r.Published = true }, reject, "", review.ErrPublished},
		{"validate consumed", routecatalog.StateDraft, func(r *review.Revision) { r.Consumed = true }, validate, "", review.ErrConsumed},
		{"reject consumed", routecatalog.StateDraft, func(r *review.Revision) { r.Consumed = true }, reject, "", review.ErrConsumed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeStore()
			store.rev.State = tc.state
			if tc.mutate != nil {
				tc.mutate(&store.rev)
			}
			result, err := tc.decide(review.NewUseCase(store), store)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil && len(store.committed) != 0 {
				t.Fatal("a refused transition must not record a decision")
			}
			if result.State != tc.want {
				t.Fatalf("state = %q, want %q", result.State, tc.want)
			}
		})
	}
}

func validate(uc *review.UseCase, store *fakeStore) (review.Result, error) {
	return uc.Validate(context.Background(), validateInput(store))
}

func approve(uc *review.UseCase, store *fakeStore) (review.Result, error) {
	return uc.Approve(context.Background(), approveInput(store))
}

func reject(uc *review.UseCase, store *fakeStore) (review.Result, error) {
	return uc.Reject(context.Background(), rejectInput(store, "Falta o permiso do propietario"))
}

// withValidation gives a validated revision the decision that froze its
// current fake content.
func withValidation(rev *review.Revision) {
	probe := newFakeStore()
	probe.rev.RouteID = rev.RouteID
	probe.tx.snapshot.RouteID = rev.RouteID
	if _, err := validate(review.NewUseCase(probe), probe); err != nil {
		panic(err)
	}
	rev.Decisions = probe.rev.Decisions
}

func TestRejectionPersistsReasonsActorAndTime(t *testing.T) {
	store := newFakeStore()
	result, err := review.NewUseCase(store).Reject(context.Background(), rejectInput(store, "Falta o permiso", "Revisar o acceso"))
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	decision := store.committed[0]
	if result.State != routecatalog.StateRejected || decision.Previous != routecatalog.StateDraft || decision.Actor != "editora" {
		t.Fatalf("unexpected rejection %+v / %+v", result, decision)
	}
	if len(decision.Reasons) != 2 || decision.Reasons[1] != "Revisar o acceso" || !decision.DecidedAt.Equal(decisionTime) {
		t.Fatalf("rejection audit = %+v", decision)
	}
	if decision.ContentDigest == "" || decision.Geography != nil {
		t.Fatalf("rejection must digest content without a geographic outcome: %+v", decision)
	}
}

func TestBlockedValidationReportsActionableSafeBlockers(t *testing.T) {
	store := newFakeStore()
	store.tx.snapshot.NameGL = nil
	store.tx.snapshot.PermissionEvidenceReference = nil
	_, err := review.NewUseCase(store).Validate(context.Background(), validateInput(store))

	var blocked *review.BlockedError
	if !errors.As(err, &blocked) || !errors.Is(err, review.ErrBlocked) {
		t.Fatalf("expected BlockedError, got %v", err)
	}
	if !hasBlocker(blocked.Blockers, "name_gl") || !hasBlocker(blocked.Blockers, "permission_evidence_reference") {
		t.Fatalf("expected every blocker, got %+v", blocked.Blockers)
	}
	if len(store.committed) != 0 || store.rev.State != routecatalog.StateDraft {
		t.Fatal("blocked validation must leave the draft and audit history unchanged")
	}
	assertNoSecret(t, err, blocked.Blockers)
}

func TestApprovalRechecksPermissionExpiry(t *testing.T) {
	store := newFakeStore()
	uc := review.NewUseCase(store)
	store.tx.snapshot.PermissionExpiresAt = ptr(decisionTime.Add(30 * time.Minute))
	if _, err := uc.Validate(context.Background(), validateInput(store)); err != nil {
		t.Fatalf("validate before expiry: %v", err)
	}
	_, err := uc.Approve(context.Background(), approveInput(store))
	var blocked *review.BlockedError
	if !errors.As(err, &blocked) || !hasBlocker(blocked.Blockers, "permission_expires_at") {
		t.Fatalf("expected expiry blocker at approval, got %v", err)
	}
	if store.rev.State != routecatalog.StateValidated || len(store.committed) != 1 {
		t.Fatal("blocked approval must leave the validated revision unchanged")
	}
}

func TestApprovalRefusesContentThatDiffersFromValidation(t *testing.T) {
	store := newFakeStore()
	uc := review.NewUseCase(store)
	if _, err := uc.Validate(context.Background(), validateInput(store)); err != nil {
		t.Fatalf("validate: %v", err)
	}
	store.tx.snapshot.ShortDescriptionGL = ptr("Texto cambiado sen nova revisión")
	if _, err := uc.Approve(context.Background(), approveInput(store)); !errors.Is(err, review.ErrCorruptData) {
		t.Fatalf("expected ErrCorruptData for unfrozen content, got %v", err)
	}
}

func TestStorageFailuresAreSafeCategories(t *testing.T) {
	cause := errors.New("pq: connection reset while reading secret-evidence-ref")
	cases := map[string]func(*fakeTx){
		"snapshot":  func(tx *fakeTx) { tx.snapErr = cause },
		"geography": func(tx *fakeTx) { tx.geoErr = cause },
		"record":    func(tx *fakeTx) { tx.recordErr = review.Failure(review.ErrStorageFailure, cause) },
	}
	for name, inject := range cases {
		store := newFakeStore()
		inject(store.tx)
		_, err := review.NewUseCase(store).Validate(context.Background(), validateInput(store))
		if !errors.Is(err, review.ErrStorageFailure) || !errors.Is(err, cause) {
			t.Errorf("%s: expected storage category with retained cause, got %v", name, err)
		}
		if strings.Contains(err.Error(), "secret") || len(store.committed) != 0 {
			t.Errorf("%s: unsafe or partial failure: %q", name, err.Error())
		}
	}
	store := newFakeStore()
	store.missing = true
	if _, err := review.NewUseCase(store).Validate(context.Background(), validateInput(store)); !errors.Is(err, review.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func hasBlocker(blockers []readiness.Blocker, field string) bool {
	for _, blocker := range blockers {
		if blocker.Field == field {
			return true
		}
	}
	return false
}

func assertNoSecret(t *testing.T, err error, blockers []readiness.Blocker) {
	t.Helper()
	for _, secret := range []string{"secret-evidence-ref", "private-cadastral-evidence", "<gpx"} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaks %q", secret)
		}
		for _, blocker := range blockers {
			if strings.Contains(blocker.Message, secret) || strings.Contains(blocker.Code, secret) {
				t.Fatalf("blocker leaks %q", secret)
			}
		}
	}
}
