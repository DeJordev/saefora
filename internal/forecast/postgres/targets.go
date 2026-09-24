// Package postgres holds pgx/sqlc persistence adapters for forecast-core
// domain contracts. No pgx or sqlc type crosses into internal/forecast.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
	"github.com/DeJordev/saefora/internal/forecast/targets"
)

// activeReferenceUniqueViolationConstraint is the partial unique index
// a concurrent OpenForecastTargetReference collides with when another caller
// already opened an association for the same reference.
const activeReferenceUniqueViolationConstraint = "forecast_target_references_active_idx"

// TargetRegistry implements targets.TargetRegistry against the
// forecast_target_revisions/forecast_target_references schema.
type TargetRegistry struct {
	queries *generated.Queries
}

// NewTargetRegistry builds a TargetRegistry over db, which may be a
// *pgxpool.Pool or any other generated.DBTX.
func NewTargetRegistry(db generated.DBTX) *TargetRegistry {
	return &TargetRegistry{queries: generated.New(db)}
}

var _ targets.TargetRegistry = (*TargetRegistry)(nil)

// Register implements targets.TargetRegistry.
func (r *TargetRegistry) Register(ctx context.Context, sourceCapability, sourceReference string, point forecast.Point) (forecast.TargetReference, error) {
	if err := forecast.ValidateTargetInput(sourceCapability, sourceReference, point); err != nil {
		return forecast.TargetReference{}, err
	}

	revisionID, err := r.queries.UpsertForecastTargetRevision(ctx, generated.UpsertForecastTargetRevisionParams{
		Latitude:  point.Latitude,
		Longitude: point.Longitude,
	})
	if err != nil {
		return forecast.TargetReference{}, fmt.Errorf("upsert forecast target revision: %w", err)
	}

	existing, found, err := r.findOpenReference(ctx, sourceCapability, sourceReference)
	if err != nil {
		return forecast.TargetReference{}, fmt.Errorf("read open forecast target reference: %w", err)
	}
	if found && existing.TargetRevisionID == revisionID {
		return toDomainReference(existing, point), nil
	}
	if found {
		// A coordinate move: close the prior association so the reference
		// can open the new/shared one. History is preserved, never rewritten.
		if err := r.closeOpenReference(ctx, sourceCapability, sourceReference); err != nil {
			return forecast.TargetReference{}, fmt.Errorf("close forecast target reference for move: %w", err)
		}
	}
	if err := r.openOrRestore(ctx, sourceCapability, sourceReference, revisionID, existing.TargetRevisionID, found); err != nil {
		return forecast.TargetReference{}, err
	}
	return r.confirmOpenedReference(ctx, sourceCapability, sourceReference, revisionID, point)
}

// findOpenReference reads sourceCapability/sourceReference's open
// association; found is false when there is none.
func (r *TargetRegistry) findOpenReference(ctx context.Context, sourceCapability, sourceReference string) (generated.ForecastTargetReference, bool, error) {
	existing, err := r.getOpenReference(ctx, sourceCapability, sourceReference)
	if errors.Is(err, pgx.ErrNoRows) {
		return generated.ForecastTargetReference{}, false, nil
	}
	if err != nil {
		return generated.ForecastTargetReference{}, false, err
	}
	return existing, true, nil
}

// openOrRestore opens the association at revisionID. When moving, this
// call already closed the association at movingFromRevisionID, so a failed
// open attempts to restore it instead of leaving the reference dark.
func (r *TargetRegistry) openOrRestore(ctx context.Context, sourceCapability, sourceReference string, revisionID, movingFromRevisionID int64, moving bool) error {
	err := r.reopenAtRevision(ctx, sourceCapability, sourceReference, revisionID)
	if err == nil {
		return nil
	}
	if !moving {
		return fmt.Errorf("open forecast target reference: %w", err)
	}
	// The move's close already committed; without this, the reference would
	// be left with no active association at all until some caller notices
	// and retries. Best-effort restore a new association at the original
	// revision so it keeps being ingested even though this call's move
	// failed.
	if restoreErr := r.reopenAtRevision(ctx, sourceCapability, sourceReference, movingFromRevisionID); restoreErr != nil {
		return fmt.Errorf("open forecast target reference for move: %w (restoring the prior association also failed: %v)", err, restoreErr)
	}
	return fmt.Errorf("open forecast target reference for move (prior association at the original coordinate was restored): %w", err)
}

// confirmOpenedReference re-reads the open association and reports it only
// when it is at revisionID, the one this call requested.
func (r *TargetRegistry) confirmOpenedReference(ctx context.Context, sourceCapability, sourceReference string, revisionID int64, point forecast.Point) (forecast.TargetReference, error) {
	opened, err := r.getOpenReference(ctx, sourceCapability, sourceReference)
	if err != nil {
		return forecast.TargetReference{}, fmt.Errorf("read forecast target reference after opening: %w", err)
	}
	if opened.TargetRevisionID != revisionID {
		// A concurrent caller moved this reference to a different
		// destination than the one this call requested. The concurrent
		// winner's state stands; report the conflict rather than fabricate
		// this call's requested point against a revision it does not match.
		return forecast.TargetReference{}, fmt.Errorf("forecast: %s/%s was concurrently moved to a different coordinate", sourceCapability, sourceReference)
	}
	return toDomainReference(opened, point), nil
}

// Deactivate implements targets.TargetRegistry.
func (r *TargetRegistry) Deactivate(ctx context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error) {
	latest, err := r.validatedLatestReference(ctx, sourceCapability, sourceReference)
	if err != nil {
		return forecast.TargetReference{}, err
	}
	if latest.ValidUntil.Valid {
		// Already inactive: idempotent no-op.
		return toDomainReferenceFromLatest(latest), nil
	}

	if err := r.closeOpenReference(ctx, sourceCapability, sourceReference); err != nil {
		return forecast.TargetReference{}, fmt.Errorf("close forecast target reference: %w", err)
	}
	return r.refreshedLatestReference(ctx, sourceCapability, sourceReference)
}

// Reactivate implements targets.TargetRegistry.
func (r *TargetRegistry) Reactivate(ctx context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error) {
	latest, err := r.validatedLatestReference(ctx, sourceCapability, sourceReference)
	if err != nil {
		return forecast.TargetReference{}, err
	}
	if !latest.ValidUntil.Valid {
		// Already active: idempotent no-op.
		return toDomainReferenceFromLatest(latest), nil
	}

	if err := r.reopenAtRevision(ctx, sourceCapability, sourceReference, latest.TargetRevisionID); err != nil {
		return forecast.TargetReference{}, fmt.Errorf("open forecast target reference for reactivate: %w", err)
	}
	return r.refreshedLatestReference(ctx, sourceCapability, sourceReference)
}

// closeOpenReference closes sourceCapability/sourceReference's current open
// association. Naturally idempotent: a racing closer affects zero rows.
func (r *TargetRegistry) closeOpenReference(ctx context.Context, sourceCapability, sourceReference string) error {
	return r.queries.CloseForecastTargetReference(ctx, generated.CloseForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
	})
}

// reopenAtRevision opens a new association for sourceCapability/sourceReference
// at revisionID, tolerating (as a no-op) the case where a concurrent caller
// already opened one: the active-unique-index guarantees at most one open
// association survives either way, so the caller can treat this as done.
func (r *TargetRegistry) reopenAtRevision(ctx context.Context, sourceCapability, sourceReference string, revisionID int64) error {
	if _, err := r.queries.OpenForecastTargetReference(ctx, generated.OpenForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
		TargetRevisionID: revisionID,
	}); err != nil && !isActiveReferenceConflict(err) {
		return err
	}
	return nil
}

// validatedLatestReference validates provenance, then reads
// sourceCapability/sourceReference's most recent association (open or
// closed). Shared entry point for Deactivate/Reactivate, which both inspect
// the current state before deciding whether to act.
func (r *TargetRegistry) validatedLatestReference(ctx context.Context, sourceCapability, sourceReference string) (generated.GetLatestForecastTargetReferenceRow, error) {
	if err := forecast.ValidateTargetReference(sourceCapability, sourceReference); err != nil {
		return generated.GetLatestForecastTargetReferenceRow{}, err
	}
	return r.getLatestReference(ctx, sourceCapability, sourceReference)
}

// refreshedLatestReference re-reads sourceCapability/sourceReference's latest
// association after a mutation and converts it to a domain TargetReference.
// Shared exit point for Deactivate/Reactivate, which both report the row
// their own mutation just produced rather than fabricate it locally.
func (r *TargetRegistry) refreshedLatestReference(ctx context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error) {
	latest, err := r.getLatestReference(ctx, sourceCapability, sourceReference)
	if err != nil {
		return forecast.TargetReference{}, err
	}
	return toDomainReferenceFromLatest(latest), nil
}

// getLatestReference reads a reference's most recent association, open or
// closed. Returns forecast.ErrTargetReferenceNotFound when the reference has
// no registration history.
func (r *TargetRegistry) getLatestReference(ctx context.Context, sourceCapability, sourceReference string) (generated.GetLatestForecastTargetReferenceRow, error) {
	row, err := r.queries.GetLatestForecastTargetReference(ctx, generated.GetLatestForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return generated.GetLatestForecastTargetReferenceRow{}, forecast.ErrTargetReferenceNotFound
	}
	if err != nil {
		return generated.GetLatestForecastTargetReferenceRow{}, fmt.Errorf("read latest forecast target reference: %w", err)
	}
	return row, nil
}

// getOpenReference reads a reference's current (open) association, if any.
func (r *TargetRegistry) getOpenReference(ctx context.Context, sourceCapability, sourceReference string) (generated.ForecastTargetReference, error) {
	return r.queries.GetOpenForecastTargetReference(ctx, generated.GetOpenForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
	})
}

// List implements targets.TargetRegistry.
func (r *TargetRegistry) List(ctx context.Context, includeInactive bool) ([]forecast.TargetReference, error) {
	rows, err := r.queries.ListForecastTargetReferences(ctx, includeInactive)
	if err != nil {
		return nil, fmt.Errorf("list forecast target references: %w", err)
	}

	references := make([]forecast.TargetReference, 0, len(rows))
	for _, row := range rows {
		ref := forecast.TargetReference{
			SourceCapability: row.SourceCapability,
			SourceReference:  row.SourceReference,
			Revision:         forecast.TargetRevisionID(row.TargetRevisionID),
			Point:            forecast.Point{Latitude: row.Latitude, Longitude: row.Longitude},
			ValidFrom:        row.ValidFrom.Time,
			ValidUntil:       validUntilPointer(row.ValidUntil),
		}
		references = append(references, ref)
	}
	return references, nil
}

// isActiveReferenceConflict reports whether err is the unique-violation the
// partial active-association index raises for a concurrent open.
func isActiveReferenceConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == activeReferenceUniqueViolationConstraint
}

func toDomainReference(row generated.ForecastTargetReference, point forecast.Point) forecast.TargetReference {
	return forecast.TargetReference{
		SourceCapability: row.SourceCapability,
		SourceReference:  row.SourceReference,
		Revision:         forecast.TargetRevisionID(row.TargetRevisionID),
		Point:            point,
		ValidFrom:        row.ValidFrom.Time,
		ValidUntil:       validUntilPointer(row.ValidUntil),
	}
}

// toDomainReferenceFromLatest converts a joined latest-reference row (which
// carries its own point, unlike ForecastTargetReference) into a domain
// TargetReference.
func toDomainReferenceFromLatest(row generated.GetLatestForecastTargetReferenceRow) forecast.TargetReference {
	return forecast.TargetReference{
		SourceCapability: row.SourceCapability,
		SourceReference:  row.SourceReference,
		Revision:         forecast.TargetRevisionID(row.TargetRevisionID),
		Point:            forecast.Point{Latitude: row.Latitude, Longitude: row.Longitude},
		ValidFrom:        row.ValidFrom.Time,
		ValidUntil:       validUntilPointer(row.ValidUntil),
	}
}

// validUntilPointer converts a nullable valid_until column into
// TargetReference.ValidUntil: nil while the row's association is current.
func validUntilPointer(validUntil pgtype.Timestamptz) *time.Time {
	if !validUntil.Valid {
		return nil
	}
	t := validUntil.Time
	return &t
}
