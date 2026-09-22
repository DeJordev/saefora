package postgres

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStatusRollbackIsBoundedAfterReadCancellation(t *testing.T) {
	readCtx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan error, 1)
	go func() {
		done <- rollbackStatusTransaction(readCtx, 5*time.Millisecond, func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		})
	}()

	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("unexpected rollback result: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("status rollback remained blocked after read cancellation")
	}
}
