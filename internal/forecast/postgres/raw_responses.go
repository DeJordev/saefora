package postgres

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// RawResponseStore implements forecast.RawResponseStore against the FC-13
// forecast_raw_responses schema. Response bytes are gzip-compressed before
// INSERT and decompressed after SELECT; forecast.RawResponseArtifact itself
// never carries a compressed representation.
type RawResponseStore struct {
	queries *generated.Queries
}

// NewRawResponseStore builds a RawResponseStore over db, which may be a
// *pgxpool.Pool or any other generated.DBTX.
func NewRawResponseStore(db generated.DBTX) *RawResponseStore {
	return &RawResponseStore{queries: generated.New(db)}
}

var _ forecast.RawResponseStore = (*RawResponseStore)(nil)

// Store implements forecast.RawResponseStore.
func (s *RawResponseStore) Store(ctx context.Context, artifact forecast.RawResponseArtifact) (forecast.RawResponseID, error) {
	if err := forecast.ValidateRawResponseArtifact(artifact); err != nil {
		return 0, err
	}

	compressed, err := compressRawResponse(artifact.Response)
	if err != nil {
		return 0, fmt.Errorf("compress forecast raw response: %w", err)
	}

	id, err := s.queries.InsertForecastRawResponse(ctx, generated.InsertForecastRawResponseParams{
		Model:              artifact.Model,
		Grid:               artifact.Grid,
		ModelRun:           toTimestamptz(artifact.ModelRun),
		RetrievedAt:        toTimestamptz(artifact.RetrievedAt),
		CompressedResponse: compressed,
	})
	if err != nil {
		return 0, fmt.Errorf("insert forecast raw response: %w", err)
	}
	return forecast.RawResponseID(id), nil
}

// Get implements forecast.RawResponseStore.
func (s *RawResponseStore) Get(ctx context.Context, id forecast.RawResponseID) (forecast.RawResponseArtifact, error) {
	row, err := s.queries.GetForecastRawResponse(ctx, int64(id))
	if err != nil {
		return forecast.RawResponseArtifact{}, fmt.Errorf("read forecast raw response: %w", err)
	}

	response, err := decompressRawResponse(row.CompressedResponse)
	if err != nil {
		return forecast.RawResponseArtifact{}, fmt.Errorf("decompress forecast raw response: %w", err)
	}

	return forecast.RawResponseArtifact{
		Model:       row.Model,
		Grid:        row.Grid,
		ModelRun:    row.ModelRun.Time,
		RetrievedAt: row.RetrievedAt.Time,
		Response:    response,
	}, nil
}

// DeleteOlderThan implements forecast.RawResponseStore.
func (s *RawResponseStore) DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	removed, err := s.queries.DeleteForecastRawResponsesOlderThan(ctx, toTimestamptz(cutoff))
	if err != nil {
		return 0, fmt.Errorf("delete expired forecast raw responses: %w", err)
	}
	return removed, nil
}

// compressRawResponse gzip-compresses response for storage.
func compressRawResponse(response []byte) ([]byte, error) {
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	if _, err := writer.Write(response); err != nil {
		return nil, fmt.Errorf("write gzip stream: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("close gzip stream: %w", err)
	}
	return buf.Bytes(), nil
}

// decompressRawResponse reverses compressRawResponse, returning a safe error
// for empty, truncated or non-gzip input rather than panicking.
func decompressRawResponse(compressed []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("open gzip stream: %w", err)
	}
	defer reader.Close()

	response, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("read gzip stream: %w", err)
	}
	return response, nil
}

func toTimestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}
