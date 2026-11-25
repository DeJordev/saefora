package publication_test

import (
	"context"
	"errors"
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
)

func TestWithdrawSourceChecksTheRevisionAndSourceActor(t *testing.T) {
	for _, tc := range []struct {
		name      string
		candidate publication.Candidate
		actor     string
		want      error
	}{
		{"same source", syncedCandidate(publicCandidate()), "sync:osm", nil},
		{"another source", syncedCandidate(publicCandidate()), "sync:xunta", publication.ErrWrongState},
		{"manual revision", publicCandidate(), "sync:osm", publication.ErrWrongState},
		{"operator", syncedCandidate(publicCandidate()), "editora", publication.ErrInvalidInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			store := newFakeStore(tc.candidate)
			uc := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime))
			in := withdrawInput(tc.candidate)
			in.Actor = tc.actor
			got, err := uc.WithdrawSource(ctx, in)
			if !errors.Is(err, tc.want) || store.state().Withdrawn != (tc.want == nil) {
				t.Fatalf("withdrawal = %+v, %v, state %+v, want error %v", got, err, store.state(), tc.want)
			}
			if tc.want != nil {
				return
			}
			in.Reason = "another capture"
			replay, err := uc.WithdrawSource(ctx, in)
			if err != nil || !got.Retired || replay != got || got.Decision.Actor != tc.actor {
				t.Fatalf("withdrawal = %+v, replay = %+v (%v), want original retired source decision", got, replay, err)
			}
		})
	}
}

func TestWithdrawalsOfOnePathDoNotConfirmTheOther(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name         string
		sourceFirst  bool
		wantOnSecond error
	}{
		{"manual after source", true, publication.ErrWrongState},
		{"source after manual", false, publication.ErrSyncBlocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := syncedCandidate(publicCandidate())
			store := newFakeStore(c)
			uc := publication.NewUseCase(store, &fakeRetirer{}, fixedClock(promoteTime))
			manual, source := withdrawInput(c), withdrawInput(c)
			source.Actor = c.SyncActor
			first, second := uc.Withdraw, uc.WithdrawSource
			firstIn, secondIn := manual, source
			if tc.sourceFirst {
				first, second, firstIn, secondIn = second, first, source, manual
			}
			if _, err := first(ctx, firstIn); err != nil {
				t.Fatalf("first withdrawal: %v", err)
			}
			if _, err := second(ctx, secondIn); !errors.Is(err, tc.wantOnSecond) {
				t.Fatalf("second withdrawal = %v, want %v", err, tc.wantOnSecond)
			}
			if len(store.withdrawals) != 1 || store.withdrawals[0].Actor != firstIn.Actor {
				t.Fatalf("withdrawals = %+v, want only %s's", store.withdrawals, firstIn.Actor)
			}
		})
	}
}
