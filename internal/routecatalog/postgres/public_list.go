package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// ListPublicRoutes implements publicroute.Lister with one statement, which
// reads one snapshot, so a concurrent replacement never mixes two revisions
// in a page.
func (s *Store) ListPublicRoutes(ctx context.Context, query publicroute.ListQuery, at time.Time) ([]publicroute.SummaryRecord, error) {
	params := generated.ListEligiblePublicSummariesParams{
		At:       pgtype.Timestamptz{Time: at, Valid: true},
		RowLimit: int32(query.Limit),
	}
	if query.After != nil {
		params.After = pgtype.UUID{Bytes: *query.After, Valid: true}
	}
	if query.Area != nil {
		params.Filtered = true
		params.West, params.South, params.East, params.North = query.Area.West, query.Area.South, query.Area.East, query.Area.North
	}
	if query.MaxDurationMinutes != nil {
		// The list use case validates the maximum to 1..math.MaxInt32.
		params.MaxDurationMinutes = pgtype.Int4{Int32: int32(*query.MaxDurationMinutes), Valid: true}
	}
	rows, err := s.queries.ListEligiblePublicSummaries(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list eligible public summaries: %w", err)
	}
	records := make([]publicroute.SummaryRecord, len(rows))
	for i, row := range rows {
		if records[i], err = summaryRecord(row); err != nil {
			return nil, err
		}
	}
	return records, nil
}

func summaryRecord(row generated.ListEligiblePublicSummariesRow) (publicroute.SummaryRecord, error) {
	// Only a synced revision has a source name, and it has no manual name.
	synced := row.NameText.Valid
	if !synced && (!row.NameGl.Valid || !row.ShortDescriptionGl.Valid || !row.IntendedDurationMinutes.Valid) {
		return publicroute.SummaryRecord{}, fmt.Errorf("%w: public revision lacks required data", publicroute.ErrCorruptData)
	}
	record := publicroute.SummaryRecord{
		RouteID:                 row.RouteID.Bytes,
		NameGL:                  row.NameGl.String,
		ShortDescriptionGL:      row.ShortDescriptionGl.String,
		NameES:                  pointerFromText(row.NameEs),
		ShortDescriptionES:      pointerFromText(row.ShortDescriptionEs),
		SpanishReviewStatus:     pointerFromText(row.SpanishReviewStatus),
		DistanceMeters:          row.DistanceM,
		CalculatedAscentMeters:  pointerFromFloat8(row.CalculatedAscentM),
		EditorialAscentMeters:   pointerFromFloat8(row.EditorialAscentM),
		IntendedDurationMinutes: int(row.IntendedDurationMinutes.Int32),
		Extent: publicroute.Area{
			West:  row.ExtentWest,
			South: row.ExtentSouth,
			East:  row.ExtentEast,
			North: row.ExtentNorth,
		},
	}
	if synced {
		text := publicroute.NewSyncedText(
			publicroute.SourceName{Text: row.NameText.String, Lang: row.NameLang.String},
			row.Provider.String, row.SourceKey.String, pointerFromText(row.ShortDescriptionGl),
		)
		record.Synced = &text
	}
	return record, nil
}
