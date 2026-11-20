//go:build integration

package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func smokePrivateInputs() []string {
	values := append(coordinateForms(smokeCoordinateCase.selected, smokeNamedCase.selected), visitorValues()...)
	values = append(values, "privacy-cookie")
	if databaseURL := os.Getenv("DATABASE_URL"); databaseURL != "" {
		values = append(values, databaseURL)
	}
	return values
}

// Only the exact credential field of the weather request or the exact query
// of a CartoCiudad request may carry the corresponding test input.
func smokeSourceCarriesPrivateInput(request *http.Request, allowedField, allowedValue string) bool {
	query := request.URL.Query()
	if values := query[allowedField]; len(values) == 1 && values[0] == allowedValue {
		query.Del(allowedField)
	}
	private := append(smokePrivateInputs(), smokeSearchText, smokeForecastKey)
	observed := request.URL.EscapedPath() + "?" + query.Encode() + fmt.Sprint(request.Header)
	return len(leaks(observed, private)) != 0
}

// Assert the diagnostics and stored text from the actual browser run as well as
// the direct HTTP contract test. A positive message proves each capture works.
func (o *smokeOwner) assertPrivateDiagnostics(t *testing.T) {
	t.Helper()
	appLog, proxy := o.logs.String(), o.proxyLog.String()
	if !strings.Contains(appLog, "location forecast evaluation temporarily failed") {
		t.Error("application capture missed the expected temporary failure")
	}
	if !strings.Contains(proxy, `"serving initial configuration"`) {
		t.Error("proxy capture missed its startup event")
	}
	forbidden := o.privateValues()
	assertNoLeak(t, "application logs", appLog, forbidden)
	assertNoLeak(t, "proxy logs", proxy, forbidden)
}

func (o *smokeOwner) privateValues() []string {
	return append(smokePrivateInputs(), smokeSearchText, smokeForecastKey, o.control.token)
}

// Read the current cell before a later phase can drop or replace it.
func (o *smokeOwner) verifyPrivateCacheText(ctx context.Context, cell smokeCell) error {
	var payload []byte
	err := o.storage.pool.QueryRow(ctx, `SELECT compressed_response FROM forecast_point_raw_responses
		WHERE generation_id IN (SELECT id FROM forecast_point_generations WHERE run_id = $1`+smokeCellFilter+`)`,
		o.storage.runID, cell.easting, cell.northing).Scan(&payload)
	if err != nil {
		return errors.New("read owned weather response")
	}
	text, err := smokeRawText(payload)
	if err != nil {
		return err
	}
	if found := leaks(text, o.privateValues()); len(found) != 0 {
		return fmt.Errorf("stored raw response carries %d forbidden values", len(found))
	}
	return nil
}

func smokeRawText(payload []byte) (string, error) {
	const limit = 1 << 20
	reader, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return "", errors.New("invalid compressed weather response")
	}
	defer reader.Close()
	raw, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil || len(raw) == 0 || len(raw) > limit {
		return "", errors.New("weather response is empty, unreadable or exceeds the fixture bound")
	}
	return string(raw), nil
}
