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
)

// activeReferenceUniqueViolationConstraint is the FC-08 partial unique index
// a concurrent OpenForecastTargetReference collides with when another caller
// already opened an association for the same reference.
const activeReferenceUniqueViolationConstraint = "forecast_target_references_active_idx"

// TargetRegistry implements forecast.TargetRegistry against the FC-08
// forecast_target_revisions/forecast_target_references schema.
type TargetRegistry struct {
	queries *generated.Queries
}

// NewTargetRegistry builds a TargetRegistry over db, which may be a
// *pgxpool.Pool or any other generated.DBTX.
func NewTargetRegistry(db generated.DBTX) *TargetRegistry {
	return &TargetRegistry{queries: generated.New(db)}
}

var _ forecast.TargetRegistry = (*TargetRegistry)(nil)

// Register implements forecast.TargetRegistry.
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

	existing, err := r.getOpenReference(ctx, sourceCapability, sourceReference)
	switch {
	case err == nil:
		return resolveExistingReference(existing, revisionID, point)
	case errors.Is(err, pgx.ErrNoRows):
		// No open association yet; fall through to open one.
	default:
		return forecast.TargetReference{}, fmt.Errorf("read open forecast target reference: %w", err)
	}

	if _, err := r.queries.OpenForecastTargetReference(ctx, generated.OpenForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
		TargetRevisionID: revisionID,
	}); err != nil {
		if !isActiveReferenceConflict(err) {
			return forecast.TargetReference{}, fmt.Errorf("open forecast target reference: %w", err)
		}
		// Lost a concurrent race to open the same reference: resolve exactly
		// as if the now-open row had been observed up front.
	}

	opened, err := r.getOpenReference(ctx, sourceCapability, sourceReference)
	if err != nil {
		return forecast.TargetReference{}, fmt.Errorf("read forecast target reference after opening: %w", err)
	}
	return resolveExistingReference(opened, revisionID, point)
}

// getOpenReference reads a reference's current (open) association, if any.
func (r *TargetRegistry) getOpenReference(ctx context.Context, sourceCapability, sourceReference string) (generated.ForecastTargetReference, error) {
	return r.queries.GetOpenForecastTargetReference(ctx, generated.GetOpenForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
	})
}

// List implements forecast.TargetRegistry.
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

// resolveExistingReference reconciles an already-open reference row with the
// revision the caller's requested point resolved to: a match is the
// idempotent-repeat case, a mismatch is an unsupported coordinate change.
func resolveExistingReference(row generated.ForecastTargetReference, revisionID int64, point forecast.Point) (forecast.TargetReference, error) {
	if row.TargetRevisionID != revisionID {
		return forecast.TargetReference{}, forecast.ErrTargetRevisionChangeNotSupported
	}
	return toDomainReference(row, point), nil
}

// isActiveReferenceConflict reports whether err is the unique-violation the
// FC-08 partial active-association index raises for a concurrent open.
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

// validUntilPointer converts a nullable valid_until column into
// TargetReference.ValidUntil: nil while the row's association is current.
func validUntilPointer(validUntil pgtype.Timestamptz) *time.Time {
	if !validUntil.Valid {
		return nil
	}
	t := validUntil.Time
	return &t
}
