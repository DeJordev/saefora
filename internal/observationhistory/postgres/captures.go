package postgres

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"time"
)

// SaveCapture retains one compressed original response with its retrieval URL.
func (a Archive) SaveCapture(ctx context.Context, target string, body []byte) error {
	var compressed bytes.Buffer
	encoder := gzip.NewWriter(&compressed)
	if _, err := encoder.Write(body); err != nil {
		return fmt.Errorf("compress observation response: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return fmt.Errorf("finish observation response compression: %w", err)
	}
	_, err := a.pool.Exec(ctx, "INSERT INTO observation_source_responses (request_url, gzip_body) VALUES ($1, $2)", target, compressed.Bytes())
	if err != nil {
		return fmt.Errorf("retain original observation response: %w", err)
	}
	return nil
}

// PruneCaptures removes original responses older than the retention cutoff.
func (a Archive) PruneCaptures(ctx context.Context, cutoff time.Time) error {
	if _, err := a.pool.Exec(ctx, "DELETE FROM observation_source_responses WHERE received_at < $1", cutoff); err != nil {
		return fmt.Errorf("prune original observation responses: %w", err)
	}
	return nil
}
