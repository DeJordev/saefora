package consultationbudget

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBudgetReusesTheSameContextWithoutExtendingItsDeadline(t *testing.T) {
	ctx, cancel := WithTimeout(context.Background(), time.Hour)
	defer cancel()
	reused, release := WithTimeout(ctx, 2*time.Hour)
	release()
	if reused != ctx || ctx.Err() != nil {
		t.Fatal("a nested budget replaced or cancelled the owned context")
	}
}

func TestBudgetDistinguishesInternalExpiryFromCallerInterruption(t *testing.T) {
	expired, cancelBudget := WithTimeout(context.Background(), 0)
	defer cancelBudget()
	if !errors.Is(expired.Err(), context.DeadlineExceeded) || CallerErr(expired) != nil {
		t.Fatal("internal expiry must not become a caller deadline")
	}
	for _, cancelled := range []bool{false, true} {
		caller, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
		if cancelled {
			cancel()
			caller, cancel = context.WithCancel(context.Background())
			cancel()
		}
		ctx, release := WithTimeout(caller, time.Hour)
		if !errors.Is(CallerErr(ctx), caller.Err()) {
			t.Fatalf("caller interruption = %v, want %v", CallerErr(ctx), caller.Err())
		}
		release()
		cancel()
	}
}
