package routesourcing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing/derive"
	"github.com/DeJordev/saefora/internal/routesourcing/mdt25"
	osmapi "github.com/DeJordev/saefora/internal/routesourcing/osm"
)

// OSMRelations is the reviewed fixed list of OpenStreetMap relations that the
// synchronization imports. Extending it is a reviewed code change.
var OSMRelations = []int64{5434597}

// RelationSource fetches one raw OSM API relation/{id}/full document.
type RelationSource interface {
	Relation(ctx context.Context, id int64) ([]byte, error)
}

// ElevationSource fetches the elevation window around a track.
type ElevationSource interface {
	Coverage(ctx context.Context, track []routecatalog.Coordinate) (mdt25.Coverage, error)
}

// OSMCapture captures a fixed list of OSM relations. Inventory names the
// catalog revision to withdraw when a downloaded relation has lost its
// admitted reference. Now stamps each record's extraction instant.
type OSMCapture struct {
	Relations RelationSource
	Elevation ElevationSource
	Inventory Inventory
	Now       func() time.Time
}

// Capture fetches, normalizes and derives each relation in order. A fixed list
// is never a complete inventory, so the capture cannot prove an absence. A
// relation that cannot be fetched, including a deleted one, is a record error
// that keeps its current revision; the caller's cancellation stops the capture.
func (c OSMCapture) Capture(ctx context.Context, ids []int64) Capture {
	capture := Capture{Scope: Scope{Provider: syncedroute.ProviderOSM}}
	for _, id := range ids {
		if capture.Err = ctx.Err(); capture.Err != nil {
			return capture
		}
		entry, evidence := c.relation(ctx, id)
		capture.Records = append(capture.Records, entry)
		if evidence != nil {
			capture.Withdrawals = append(capture.Withdrawals, *evidence)
		}
	}
	capture.Err = ctx.Err()
	return capture
}

func (c OSMCapture) relation(ctx context.Context, id int64) (CapturedRecord, *WithdrawalEvidence) {
	identity := syncedroute.Identity{Provider: syncedroute.ProviderOSM, Key: fmt.Sprintf("relation/%d", id)}
	entry := CapturedRecord{Record: syncedroute.Record{Identity: identity}}
	data, err := c.Relations.Relation(ctx, id)
	if err != nil {
		entry.Err = fmt.Errorf("fetch %s: %w", identity, err)
		return entry, nil
	}
	extracted := c.Now()
	relation, err := osmapi.Normalize(data, id)
	var omission *osmapi.Omission
	switch {
	case errors.As(err, &omission) && omission.Reason == osmapi.ReasonRefNotAdmitted:
		entry.Omission = err
		evidence, lookupErr := c.ineligible(ctx, identity)
		entry.Err = lookupErr
		return entry, evidence
	case errors.As(err, &omission):
		entry.Omission = err
		return entry, nil
	case err != nil:
		entry.Err = fmt.Errorf("normalize %s: %w", identity, err)
		return entry, nil
	}
	for _, spur := range relation.Pruned {
		entry.Notes = append(entry.Notes, fmt.Sprintf("pruned dangling way %d (%.1f m)", spur.WayID, spur.LengthMeters))
	}
	record, err := c.derive(ctx, relation, extracted)
	if expectedDerivationOmission(err) {
		entry.Omission = err
	} else if err != nil {
		entry.Err = fmt.Errorf("derive %s: %w", identity, err)
	} else {
		entry.Record = record
	}
	return entry, nil
}

func (c OSMCapture) derive(ctx context.Context, relation osmapi.Relation, extracted time.Time) (syncedroute.Record, error) {
	coverage, err := c.Elevation.Coverage(ctx, relation.Track)
	if err != nil {
		return syncedroute.Record{}, err
	}
	derived, err := derive.Route(relation.Track, relation.DurationMinutes, coverage.Grid)
	if err != nil {
		return syncedroute.Record{}, err
	}
	return osmRecord(relation, derived, coverage.SHA256, extracted), nil
}

func expectedDerivationOmission(err error) bool {
	return errors.Is(err, derive.ErrElevationUnavailable) || errors.Is(err, derive.ErrInsufficientEvaluationPoints) ||
		errors.Is(err, derive.ErrDurationOutOfRange)
}

// ineligible names the one revision that the accredited loss of reference
// withdraws: the public revision, or the pending revision of a route that was
// never public. A route already withdrawn or unknown needs no evidence.
func (c OSMCapture) ineligible(ctx context.Context, id syncedroute.Identity) (*WithdrawalEvidence, error) {
	known, err := c.Inventory.FindRoute(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", id, err)
	}
	switch {
	case known == nil || known.Withdrawn:
		return nil, nil
	case known.Public.Number > 0:
		return &WithdrawalEvidence{Identity: id, PublicRevision: known.Public.Number, Cause: ConfirmedIneligible}, nil
	case known.Latest.Number > 0:
		return &WithdrawalEvidence{Identity: id, PendingRevision: known.Latest.Number, Cause: ConfirmedIneligible}, nil
	}
	return nil, nil
}
