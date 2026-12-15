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

// RelationSource fetches raw OSM API relation documents, one at a time.
type RelationSource interface {
	// Relation returns relation/{id}/full for osmapi.Normalize.
	Relation(ctx context.Context, id int64) ([]byte, error)
	// Current returns relation/{id} for osmapi.Eligible.
	Current(ctx context.Context, id int64) ([]byte, error)
}

// InventorySource returns the raw Overpass inventory of Galicia.
type InventorySource interface {
	Inventory(ctx context.Context) ([]byte, error)
}

// SyncedIdentities lists the identities of a provider's synced routes,
// whatever their state.
type SyncedIdentities interface {
	ListIdentities(ctx context.Context, provider syncedroute.Provider) ([]syncedroute.Identity, error)
}

// ElevationSource fetches the elevation window around a track.
type ElevationSource interface {
	Coverage(ctx context.Context, track []routecatalog.Coordinate) (mdt25.Coverage, error)
}

// AbsenceCheck says whether a capture confirms the absences its inventory
// shows. A run with an admission limit never withdraws by absence, so it
// skips the confirmations instead of spending requests on them.
type AbsenceCheck int

const (
	// ConfirmAbsences queries each known route missing from a complete inventory.
	ConfirmAbsences AbsenceCheck = iota
	// SkipAbsences confirms no absence.
	SkipAbsences
)

// OSMCapture captures the Overpass inventory of Galicia. Inventory names the
// catalog revision to withdraw when a relation has lost its admitted
// reference or its absence is confirmed; Identities lists the routes whose
// absence a complete inventory can prove; Archive keeps the reference that
// bounds the inventory's drop. Now stamps the extraction and checks the
// inventory's freshness.
type OSMCapture struct {
	Overpass   InventorySource
	Relations  RelationSource
	Elevation  ElevationSource
	Inventory  Inventory
	Identities SyncedIdentities
	Archive    InventoryArchive
	Now        func() time.Time
}

// Capture reads the inventory, then fetches, normalizes and derives each
// admitted relation in ascending id order. A relation that cannot be fetched
// is a record error that keeps its current revision. Only a complete
// inventory, verified and within the drop bound, is archived and can prove an
// absence, which check then confirms against the OSM API one route at a time.
// The caller's cancellation stops the capture.
func (c OSMCapture) Capture(ctx context.Context, check AbsenceCheck) Capture {
	capture := Capture{Scope: Scope{Provider: syncedroute.ProviderOSM}}
	inventory, err := c.inventory(ctx)
	if err != nil {
		capture.Err = err
		return capture
	}
	capture.Complete, capture.Incomplete = inventory.Incomplete == nil, inventory.Incomplete
	for _, id := range inventory.Relations {
		if capture.Err = ctx.Err(); capture.Err != nil {
			return capture
		}
		entry, evidence := c.relation(ctx, id)
		capture.Records = append(capture.Records, entry)
		if evidence != nil {
			capture.Withdrawals = append(capture.Withdrawals, *evidence)
		}
	}
	if capture.Complete && check == ConfirmAbsences && ctx.Err() == nil {
		c.confirmAbsences(ctx, &capture, inventory.Relations)
	}
	capture.Err = errors.Join(capture.Err, ctx.Err())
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
