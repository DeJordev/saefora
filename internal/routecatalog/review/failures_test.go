package review_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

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
