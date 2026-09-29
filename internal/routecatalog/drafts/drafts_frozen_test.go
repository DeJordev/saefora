package drafts_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

func frozenStore(state routecatalog.EditorialState) *fakeStore {
	return &fakeStore{storedRevision: drafts.StoredRevisionForUpdate{
		RevisionID: 10, RouteID: uuid.New(), RevisionNumber: 2, Source: "Fonte",
		EditorialState: state,
	}}
}

func TestEdit_FrozenRevisionPreparesNewDraft(t *testing.T) {
	for _, state := range []routecatalog.EditorialState{routecatalog.StateValidated, routecatalog.StateApproved} {
		t.Run(string(state), func(t *testing.T) {
			store := frozenStore(state)
			store.derivedNumber = 3
			store.getDraft = drafts.Draft{RevisionNumber: 3}

			edited, err := drafts.NewUseCase(store).Edit(context.Background(), drafts.EditInput{
				RouteID: store.storedRevision.RouteID, RevisionNumber: 2, NameGL: drafts.Set("Novo nome"),
			})
			if err != nil {
				t.Fatalf("edit frozen revision: %v", err)
			}
			if !store.updateParams.DeriveRevision {
				t.Fatal("editing frozen content must prepare a new draft revision")
			}
			if store.updateParams.NameGL == nil || *store.updateParams.NameGL != "Novo nome" {
				t.Fatalf("edit not applied to the derived draft: %+v", store.updateParams)
			}
			if store.getNumber != 3 || edited.RevisionNumber != 3 {
				t.Fatalf("edit must return the new draft, read %d and got %d", store.getNumber, edited.RevisionNumber)
			}
		})
	}
}

// The public revision, or the last public revision of a withdrawn route,
// is approved content: editing it prepares a new linked draft and never
// changes the public revision.
func TestEdit_PublicRevisionPreparesNewDraft(t *testing.T) {
	store := frozenStore(routecatalog.StateApproved)
	public := store.storedRevision.RevisionID
	store.storedRevision.CurrentPublicRevisionID = &public
	store.derivedNumber = 3
	store.getDraft = drafts.Draft{RevisionNumber: 3}

	edited, err := drafts.NewUseCase(store).Edit(context.Background(), drafts.EditInput{
		RouteID: store.storedRevision.RouteID, RevisionNumber: 2, ShortDescriptionGL: drafts.Set("Texto corrixido."),
	})
	if err != nil || edited.RevisionNumber != 3 || !store.updateParams.DeriveRevision {
		t.Fatalf("edit public revision = %+v, %v; derive=%v", edited, err, store.updateParams.DeriveRevision)
	}
}

func TestEdit_DraftIsEditedInPlace(t *testing.T) {
	store := frozenStore(routecatalog.StateDraft)
	if _, err := drafts.NewUseCase(store).Edit(context.Background(), drafts.EditInput{
		RouteID: store.storedRevision.RouteID, RevisionNumber: 2, NameGL: drafts.Set("Nome"),
	}); err != nil {
		t.Fatalf("edit draft: %v", err)
	}
	if store.updateParams.DeriveRevision || store.getNumber != 2 {
		t.Fatalf("a draft must be edited in place, derive=%v read=%d", store.updateParams.DeriveRevision, store.getNumber)
	}
}

func TestEdit_RefusesRejectedOrUnknownStateInPlace(t *testing.T) {
	for _, state := range []routecatalog.EditorialState{routecatalog.StateRejected, "", "published"} {
		store := frozenStore(state)
		_, err := drafts.NewUseCase(store).Edit(context.Background(), drafts.EditInput{
			RouteID: store.storedRevision.RouteID, RevisionNumber: 2, NameGL: drafts.Set("Nome"),
		})
		if !errors.Is(err, drafts.ErrNotEditable) {
			t.Errorf("state %q: expected ErrNotEditable, got %v", state, err)
		}
	}
}
