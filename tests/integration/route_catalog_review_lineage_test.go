//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

func TestRouteCatalogReview_EditingFrozenRevisionPreparesLinkedDraft(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	imported := f.importReady(t, reviewInteriorGPX(8))
	id := imported.RouteID
	validate := func(number int) review.Result {
		t.Helper()
		result, err := f.review.Validate(ctx, review.ValidateInput{RouteID: id, RevisionNumber: number, Actor: "a", DecidedAt: reviewTime})
		if err != nil {
			t.Fatalf("validate revision %d: %v", number, err)
		}
		return result
	}
	validate(1)

	edited, err := f.drafts.Edit(ctx, drafts.EditInput{RouteID: id, RevisionNumber: 1, NameGL: drafts.Set("Ruta corrixida")})
	if err != nil {
		t.Fatalf("edit validated revision: %v", err)
	}
	if edited.RevisionNumber != 2 || *edited.NameGL != "Ruta corrixida" || len(edited.Points) != 3 {
		t.Fatalf("expected the edit on a new draft with copied points, got %+v", edited)
	}
	assertRevisionIntact(t, f, id, 1, "validated", "Ruta do Tambre")
	assertDerivedDraft(t, f, id, 2, imported.RevisionID)

	validate(2)
	if _, err := f.review.Approve(ctx, review.ApproveInput{RouteID: id, RevisionNumber: 2, Actor: "a", DecidedAt: reviewTime.Add(time.Minute)}); err != nil {
		t.Fatalf("approve revision 2: %v", err)
	}
	fromApproved, err := f.drafts.Edit(ctx, drafts.EditInput{RouteID: id, RevisionNumber: 2, ShortDescriptionGL: drafts.Set("Nova descrición")})
	if err != nil || fromApproved.RevisionNumber != 3 {
		t.Fatalf("edit approved revision: %+v %v", fromApproved, err)
	}
	assertRevisionIntact(t, f, id, 2, "approved", "Ruta corrixida")
	assertNoPublicRevision(t, f.pool, id)
}

func TestRouteCatalogReview_CorrectionOfRejectedRevision(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	imported := f.importReady(t, reviewInteriorGPX(9))
	id := imported.RouteID
	if _, err := f.review.Reject(ctx, review.RejectInput{RouteID: id, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime, Reasons: []string{"Nome impreciso"}}); err != nil {
		t.Fatalf("reject: %v", err)
	}
	if _, err := f.drafts.Edit(ctx, drafts.EditInput{RouteID: id, RevisionNumber: 1, NameGL: drafts.Set("Nova")}); !errors.Is(err, drafts.ErrNotEditable) {
		t.Fatalf("editing rejected content in place: expected ErrNotEditable, got %v", err)
	}

	correction, err := f.review.Correct(ctx, review.CorrectInput{RouteID: id, RevisionNumber: 1})
	if err != nil || correction.RevisionNumber != 2 || correction.SourceRevisionNumber != 1 {
		t.Fatalf("correct: %+v %v", correction, err)
	}
	assertRevisionIntact(t, f, id, 1, "rejected", "Ruta do Tambre")
	assertDerivedDraft(t, f, id, 2, imported.RevisionID)
	if _, err := f.drafts.Edit(ctx, drafts.EditInput{RouteID: id, RevisionNumber: 2, NameGL: drafts.Set("Nome preciso")}); err != nil {
		t.Fatalf("edit correction in place: %v", err)
	}
	if _, err := f.review.Validate(ctx, review.ValidateInput{RouteID: id, RevisionNumber: 2, Actor: "a", DecidedAt: reviewTime}); err != nil {
		t.Fatalf("correction must validate on its own: %v", err)
	}
}

func TestRouteCatalogReview_CorrectionKeepsCurrentDuplicateResolution(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	track := reviewInteriorGPX(10)
	subject := f.importReady(t, track)
	f.importReady(t, track)
	resolveDistinct(t, duplicates.NewUseCase(f.store, f.store), subject.RouteID, "Mesma traza, ruta distinta")
	if _, err := f.review.Reject(ctx, review.RejectInput{RouteID: subject.RouteID, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime, Reasons: []string{"x"}}); err != nil {
		t.Fatalf("reject: %v", err)
	}
	correction, err := f.review.Correct(ctx, review.CorrectInput{RouteID: subject.RouteID, RevisionNumber: 1})
	if err != nil {
		t.Fatalf("correct: %v", err)
	}
	if _, err := f.review.Validate(ctx, review.ValidateInput{RouteID: subject.RouteID, RevisionNumber: correction.RevisionNumber, Actor: "a", DecidedAt: reviewTime}); err != nil {
		t.Fatalf("correction with an unchanged candidate set must validate: %v", err)
	}
}

func TestRouteCatalogReview_FailedDerivationLeavesNoPartialRevision(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	imported := f.importReady(t, reviewInteriorGPX(11))
	id := imported.RouteID
	if _, err := f.review.Validate(ctx, review.ValidateInput{RouteID: id, RevisionNumber: 1, Actor: "a", DecidedAt: reviewTime}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	// The edit's duration violates a column constraint after the copy.
	_, err := f.store.EditDraft(ctx, id, 1, func(stored drafts.StoredRevisionForUpdate) (drafts.UpdateEditorialParams, error) {
		invalid := -5
		return drafts.UpdateEditorialParams{RevisionID: stored.RevisionID, DeriveRevision: true, Source: stored.Source, IntendedDurationMinutes: &invalid}, nil
	})
	if err == nil {
		t.Fatal("expected the derived edit to fail")
	}
	// A correction that fails after copying rolls back the same way.
	_, err = f.store.Decide(ctx, id, 1, func(ctx context.Context, rev review.Revision, tx review.Transaction) (review.Result, error) {
		if _, err := tx.DeriveDraft(ctx, rev.ID); err != nil {
			return review.Result{}, err
		}
		return review.Result{}, errors.New("injected failure after copy")
	})
	if err == nil {
		t.Fatal("expected the injected failure")
	}
	if n := f.revisionCount(t, id); n != 1 {
		t.Fatalf("failed derivations left %d revisions", n)
	}
	assertRevisionIntact(t, f, id, 1, "validated", "Ruta do Tambre")
}

func (f reviewFixture) revisionCount(t *testing.T, routeID uuid.UUID) int {
	t.Helper()
	var count int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM route_revisions WHERE route_id = $1`, routeID).Scan(&count); err != nil {
		t.Fatalf("count revisions: %v", err)
	}
	return count
}

func assertRevisionIntact(t *testing.T, f reviewFixture, routeID uuid.UUID, number int, state, name string) {
	t.Helper()
	draft, err := f.drafts.Get(context.Background(), routeID, number)
	if err != nil {
		t.Fatalf("get revision %d: %v", number, err)
	}
	if got := f.state(t, routeID, number); got != state || draft.NameGL == nil || *draft.NameGL != name {
		t.Fatalf("revision %d changed: state=%s name=%v", number, got, draft.NameGL)
	}
}

func assertDerivedDraft(t *testing.T, f reviewFixture, routeID uuid.UUID, number int, sourceRevisionID int64) {
	t.Helper()
	var derivedFrom *int64
	var state string
	var decisions int
	err := f.pool.QueryRow(context.Background(), `
		SELECT r.derived_from_revision_id, r.editorial_state,
		       (SELECT count(*) FROM route_revision_decisions d WHERE d.route_revision_id = r.id)
		FROM route_revisions r WHERE r.route_id = $1 AND r.revision_number = $2`, routeID, number,
	).Scan(&derivedFrom, &state, &decisions)
	if err != nil {
		t.Fatalf("read derived revision: %v", err)
	}
	if derivedFrom == nil || *derivedFrom != sourceRevisionID || state != "draft" || decisions != 0 {
		t.Fatalf("revision %d must be an undecided draft linked to %d, got from=%v state=%s decisions=%d",
			number, sourceRevisionID, derivedFrom, state, decisions)
	}
}
