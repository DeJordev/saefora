package routesourcing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	osmapi "github.com/DeJordev/saefora/internal/routesourcing/osm"
)

// InventorySnapshot is an archived complete OSM inventory: its Overpass
// database timestamp, the number of admitted relations and when it was read.
type InventorySnapshot struct {
	SourceTimestamp time.Time
	Admitted        int
	CapturedAt      time.Time
}

// InventoryArchive keeps the complete OSM inventories. The latest one bounds
// how far the next inventory can drop and still prove an absence.
type InventoryArchive interface {
	// LastComplete returns the latest archived inventory, or false when none exists.
	LastComplete(ctx context.Context) (InventorySnapshot, bool, error)
	RecordComplete(ctx context.Context, snapshot InventorySnapshot) error
}

var (
	// ErrInventoryDrop marks an inventory that admits more than 20 % fewer
	// relations than the last complete one. It cannot prove an absence.
	ErrInventoryDrop = errors.New("osm inventory dropped more than 20 % since the last complete capture")
	// ErrInventoryDiscrepancy is the omission of a known route missing from a
	// complete inventory that the OSM API still reports as admitted. Its
	// revision stays; a later inventory resolves the discrepancy.
	ErrInventoryDiscrepancy = errors.New("route missing from the inventory is still admitted in the OSM API")
)

// inventory reads, verifies and, when complete, archives the Overpass
// inventory. An error means no inventory is usable; an incomplete inventory
// is returned with its reason.
func (c OSMCapture) inventory(ctx context.Context) (osmapi.Inventory, error) {
	data, err := c.Overpass.Inventory(ctx)
	if err != nil {
		return osmapi.Inventory{}, fmt.Errorf("fetch osm inventory: %w", err)
	}
	now := c.Now()
	inventory, err := osmapi.ParseInventory(data, now)
	if err != nil || inventory.Incomplete != nil {
		return inventory, err
	}
	last, found, err := c.Archive.LastComplete(ctx)
	if err != nil {
		return osmapi.Inventory{}, fmt.Errorf("read archived osm inventory: %w", err)
	}
	// At most a 20 % drop: admitted >= 0.8 * last, in integers.
	if found && 5*len(inventory.Relations) < 4*last.Admitted {
		inventory.Incomplete = fmt.Errorf("%w: %d admitted, %d before", ErrInventoryDrop, len(inventory.Relations), last.Admitted)
		return inventory, nil
	}
	snapshot := InventorySnapshot{SourceTimestamp: inventory.SourceTimestamp, Admitted: len(inventory.Relations), CapturedAt: now}
	if err := c.Archive.RecordComplete(ctx, snapshot); err != nil {
		return osmapi.Inventory{}, fmt.Errorf("archive osm inventory: %w", err)
	}
	return inventory, nil
}

// confirmAbsences checks, one at a time in identity order, every synced
// route missing from the complete inventory that still has a revision to
// withdraw or discard. A confirmation that fails or is refuted becomes a
// record that keeps the route present.
func (c OSMCapture) confirmAbsences(ctx context.Context, capture *Capture, admitted []int64) {
	known, err := c.Identities.ListIdentities(ctx, syncedroute.ProviderOSM)
	if err != nil {
		capture.Err = errors.Join(capture.Err, fmt.Errorf("list synced osm routes: %w", err))
		return
	}
	slices.SortFunc(known, compareIdentity)
	for _, id := range known {
		relation, ok := relationID(id)
		if !ok || slices.Contains(admitted, relation) {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		entry, evidence := c.confirmAbsence(ctx, id, relation)
		if entry != nil {
			capture.Records = append(capture.Records, *entry)
		}
		if evidence != nil {
			capture.Withdrawals = append(capture.Withdrawals, *evidence)
		}
	}
}

func (c OSMCapture) confirmAbsence(ctx context.Context, id syncedroute.Identity, relation int64) (*CapturedRecord, *WithdrawalEvidence) {
	kept := func(err, omission error) *CapturedRecord {
		return &CapturedRecord{Record: syncedroute.Record{Identity: id}, Err: err, Omission: omission}
	}
	route, err := c.Inventory.FindRoute(ctx, id)
	if err != nil {
		return kept(fmt.Errorf("find %s: %w", id, err), nil), nil
	}
	proof := absenceTarget(id, route)
	if proof == nil {
		return nil, nil
	}
	data, err := c.Relations.Current(ctx, relation)
	if errors.Is(err, osmapi.ErrRelationGone) || errors.Is(err, osmapi.ErrRelationNotFound) {
		return nil, proof
	}
	if err != nil {
		return kept(fmt.Errorf("confirm absence of %s: %w", id, err), nil), nil
	}
	eligible, err := osmapi.Eligible(data, relation)
	switch {
	case err != nil:
		return kept(fmt.Errorf("confirm absence of %s: %w", id, err), nil), nil
	case eligible:
		return kept(nil, ErrInventoryDiscrepancy), nil
	}
	proof.Cause = ConfirmedIneligible
	return nil, proof
}

func relationID(id syncedroute.Identity) (int64, bool) {
	digits, ok := strings.CutPrefix(id.Key, "relation/")
	relation, err := strconv.ParseInt(digits, 10, 64)
	return relation, ok && err == nil && relation > 0
}
