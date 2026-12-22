package territory

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	pending  []int64
	assigned []int64
}

func (f *fakeStore) ListUnassignedRevisions(context.Context, string, int) ([]int64, error) {
	return f.pending, nil
}

func (f *fakeStore) AssignMunicipalities(_ context.Context, _ string, ids []int64, _ []Municipality) (int, error) {
	f.assigned = ids
	return len(ids), nil
}

func TestAssignLoadsNoBoundaryWithoutPendingRevisions(t *testing.T) {
	uc := NewUseCase(&fakeStore{}, "edition", func() ([]Municipality, error) {
		t.Fatal("loaded the boundary with nothing to assign")
		return nil, nil
	})
	report, err := uc.Assign(context.Background(), 10)
	if err != nil || report != (Report{}) {
		t.Fatalf("Assign() = %+v, %v", report, err)
	}
}

func TestAssignWritesNothingWhenTheBoundaryIsUnavailable(t *testing.T) {
	store := &fakeStore{pending: []int64{7}}
	cause := errors.New("corrupt")
	uc := NewUseCase(store, "edition", func() ([]Municipality, error) { return nil, cause })
	report, err := uc.Assign(context.Background(), 10)
	if !errors.Is(err, cause) || report != (Report{Pending: 1}) || store.assigned != nil {
		t.Fatalf("Assign() = %+v, %v; assigned %v", report, err, store.assigned)
	}
}
