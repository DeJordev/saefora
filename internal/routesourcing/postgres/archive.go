// Package postgres stores the route sourcing state that the route catalog
// does not own: the archive of complete OpenStreetMap inventories.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routesourcing"
)

// InventoryArchive implements routesourcing.InventoryArchive over
// route_osm_inventories.
type InventoryArchive struct {
	pool *pgxpool.Pool
}

// NewInventoryArchive returns an archive that uses pool without owning it.
func NewInventoryArchive(pool *pgxpool.Pool) InventoryArchive {
	return InventoryArchive{pool: pool}
}

// LastComplete returns the most recently archived inventory.
func (a InventoryArchive) LastComplete(ctx context.Context) (routesourcing.InventorySnapshot, bool, error) {
	var snapshot routesourcing.InventorySnapshot
	err := a.pool.QueryRow(ctx, `
		SELECT source_timestamp, admitted_count, captured_at
		FROM route_osm_inventories ORDER BY id DESC LIMIT 1`).
		Scan(&snapshot.SourceTimestamp, &snapshot.Admitted, &snapshot.CapturedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return routesourcing.InventorySnapshot{}, false, nil
	}
	if err != nil {
		return routesourcing.InventorySnapshot{}, false, fmt.Errorf("read last osm inventory: %w", err)
	}
	return snapshot, true, nil
}

// RecordComplete appends a complete inventory.
func (a InventoryArchive) RecordComplete(ctx context.Context, snapshot routesourcing.InventorySnapshot) error {
	_, err := a.pool.Exec(ctx, `
		INSERT INTO route_osm_inventories (source_timestamp, admitted_count, captured_at)
		VALUES ($1, $2, $3)`, snapshot.SourceTimestamp, snapshot.Admitted, snapshot.CapturedAt)
	if err != nil {
		return fmt.Errorf("archive osm inventory: %w", err)
	}
	return nil
}
