package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const readSnapshotRollbackTimeout = time.Second

// beginReadSnapshot opens a read-only repeatable-read transaction, so every
// query a reader issues in it describes the same moment even while a sync is
// writing. The caller must release it with releaseReadSnapshot.
func beginReadSnapshot(ctx context.Context, pool *pgxpool.Pool) (pgx.Tx, error) {
	return pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
}

// releaseReadSnapshot ends a read snapshot. A read-only transaction has
// nothing to commit; rollback only releases it, so its error is ignored.
func releaseReadSnapshot(ctx context.Context, tx pgx.Tx) {
	_ = rollbackReadSnapshot(ctx, readSnapshotRollbackTimeout, tx.Rollback)
}

// rollbackReadSnapshot runs rollback detached from ctx's cancellation but
// bounded by timeout, so a canceled read still releases its connection
// without blocking indefinitely.
func rollbackReadSnapshot(ctx context.Context, timeout time.Duration, rollback func(context.Context) error) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	return rollback(cleanupCtx)
}
