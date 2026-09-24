//go:build live

package provider

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast/meteosix"
)

// TestLiveMeteoSIXSmoke calls the real MeteoSIX service with a locally
// exported key. It is invoked only by a person running
// `go test -count=1 -tags=live ./tests/provider/...`; without a key it skips.
// A provider failure fails the test and is itself live evidence.
func TestLiveMeteoSIXSmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	result := Run(ctx, Options{
		Lookup:     os.LookupEnv,
		Endpoints:  Endpoints{Numeric: meteosix.OfficialNumericEndpoint, Solar: meteosix.OfficialSolarEndpoint},
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
		Now:        time.Now,
	})

	switch result.Outcome {
	case OutcomeSkipped:
		t.Skip(SkipMessage)
	case OutcomeFail:
		t.Fatalf("live MeteoSIX smoke failed: %s\n%s", result.Failure, result.Summary)
	default:
		t.Log(result.Summary)
	}
}
