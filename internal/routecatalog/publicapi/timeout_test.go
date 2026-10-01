package publicapi_test

import (
	"context"
	"errors"
	"testing"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/google/uuid"
)

type contextReader struct {
	read func(context.Context) (publicroute.Record, error)
}

func (r contextReader) ReadPublicRoute(ctx context.Context, _ uuid.UUID, _ time.Time) (publicroute.Record, error) {
	return r.read(ctx)
}

func TestGetRouteBoundsTheReadAndReleasesItsContext(t *testing.T) {
	var readContext context.Context
	before := time.Now()
	reader := contextReader{read: func(ctx context.Context) (publicroute.Record, error) {
		readContext = ctx
		deadline, ok := ctx.Deadline()
		if !ok || deadline.After(time.Now().Add(5*time.Second)) || deadline.Before(before.Add(5*time.Second)) {
			t.Fatalf("read deadline = %v, present = %v; want a five-second budget", deadline, ok)
		}
		return record(), nil
	}}
	if _, err := handlerFor(reader).GetRoute(context.Background(), api.GetRouteRequestObject{RouteId: routeID}); err != nil {
		t.Fatalf("get route: %v", err)
	}
	if !errors.Is(readContext.Err(), context.Canceled) {
		t.Fatalf("completed read context = %v, want canceled", readContext.Err())
	}
}

func TestGetRoutePreservesAnEarlierDeadlineAndClientCancellation(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Hour))
		if canceled {
			cancel()
			ctx, cancel = context.WithCancel(context.Background())
			cancel()
		}
		want := ctx.Err()
		reader := contextReader{read: func(readCtx context.Context) (publicroute.Record, error) {
			<-readCtx.Done()
			return publicroute.Record{}, readCtx.Err()
		}}
		response, err := handlerFor(reader).GetRoute(ctx, api.GetRouteRequestObject{RouteId: routeID})
		cancel()
		if response != nil || !errors.Is(err, want) {
			t.Fatalf("response = %v, error = %v; want only %v", response, err, want)
		}
	}
}
