package adminapp

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

func TestInspect_MissingAndInvalidArguments(t *testing.T) {
	validUUID := uuid.New().String()

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing all flags",
			args: []string{"inspect"},
			want: "--route-id and --revision are required",
		},
		{
			name: "missing revision",
			args: []string{"inspect", "--route-id", validUUID},
			want: "--route-id and --revision are required",
		},
		{
			name: "missing route-id",
			args: []string{"inspect", "--revision", "1"},
			want: "--route-id and --revision are required",
		},
		{
			name: "extra positional argument",
			args: []string{"inspect", "--route-id", validUUID, "--revision", "1", "extra"},
			want: "unexpected positional arguments",
		},
		{
			name: "unknown flag",
			args: []string{"inspect", "--route-id", validUUID, "--revision", "1", "--unknown"},
			want: "flag provided but not defined: -unknown",
		},
		{
			name: "invalid route-id UUID",
			args: []string{"inspect", "--route-id", "not-a-uuid", "--revision", "1"},
			want: "invalid route-id UUID",
		},
		{
			name: "revision not an integer",
			args: []string{"inspect", "--route-id", validUUID, "--revision", "abc"},
			want: "revision number must be between 1 and 2147483647",
		},
		{
			name: "revision zero",
			args: []string{"inspect", "--route-id", validUUID, "--revision", "0"},
			want: "revision number must be between 1 and 2147483647",
		},
		{
			name: "revision negative",
			args: []string{"inspect", "--route-id", validUUID, "--revision", "-5"},
			want: "revision number must be between 1 and 2147483647",
		},
		{
			name: "revision exceeds max int32",
			args: []string{"inspect", "--route-id", validUUID, "--revision", fmt.Sprintf("%d", int64(math.MaxInt32)+1)},
			want: "revision number must be between 1 and 2147483647",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := Run(context.Background(), tc.args, &stdout, &stderr)
			if status != 2 {
				t.Fatalf("expected status 2, got %d; stderr=%q", status, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("expected stderr to contain %q, got %q", tc.want, stderr.String())
			}
			if stdout.Len() != 0 {
				t.Fatalf("expected empty stdout, got %q", stdout.String())
			}
		})
	}
}

func TestInspect_DatabaseConfigurationErrors(t *testing.T) {
	validUUID := uuid.New().String()

	t.Run("missing DATABASE_URL", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		var stdout, stderr bytes.Buffer
		status := Run(context.Background(), []string{"inspect", "--route-id", validUUID, "--revision", "1"}, &stdout, &stderr)
		if status != 2 {
			t.Fatalf("expected status 2, got %d; stderr=%q", status, stderr.String())
		}
		if !strings.Contains(stderr.String(), "DATABASE_URL is required and must not be blank") {
			t.Fatalf("expected DATABASE_URL missing message, got %q", stderr.String())
		}
	})

	t.Run("invalid DATABASE_URL", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "not-a-valid-url ::::")
		var stdout, stderr bytes.Buffer
		status := Run(context.Background(), []string{"inspect", "--route-id", validUUID, "--revision", "1"}, &stdout, &stderr)
		if status != 2 {
			t.Fatalf("expected status 2, got %d; stderr=%q", status, stderr.String())
		}
		if !strings.Contains(stderr.String(), "invalid DATABASE_URL") {
			t.Fatalf("expected invalid DATABASE_URL message, got %q", stderr.String())
		}
	})
}

func TestInspect_NotFoundReportsSafeMessage(t *testing.T) {
	validUUID := uuid.New().String()
	fakeStore := &fakeDraftStore{
		getFn: func(ctx context.Context, routeID uuid.UUID, revisionNumber int) (drafts.Draft, error) {
			return drafts.Draft{}, drafts.ErrNotFound
		},
	}

	connect := func(context.Context) (*drafts.UseCase, func(), error) {
		return drafts.NewUseCase(fakeStore), func() {}, nil
	}
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), []string{"inspect", "--route-id", validUUID, "--revision", "1"}, &stdout, &stderr, connect)

	if status != 2 {
		t.Fatalf("expected status 2, got %d; stderr=%q", status, stderr.String())
	}
	if !strings.Contains(stderr.String(), "route draft not found") {
		t.Fatalf("expected 'route draft not found', got %q", stderr.String())
	}
}

func TestInspect_StorageFailureMasksSensitiveDetails(t *testing.T) {
	validUUID := uuid.New().String()
	secretGPX := "SECRET_GPX_HEX_LEAK"
	hexSecret := fmt.Sprintf("\\x%x", secretGPX)
	secretDB := "postgres://user:secretpw@secret-host:5432/db"

	injectedErr := fmt.Errorf("read failed with %s and %s on %s: detail sql select from revisions", secretGPX, hexSecret, secretDB)

	fakeStore := &fakeDraftStore{
		getFn: func(ctx context.Context, routeID uuid.UUID, revisionNumber int) (drafts.Draft, error) {
			return drafts.Draft{}, injectedErr
		},
	}

	connect := func(context.Context) (*drafts.UseCase, func(), error) {
		return drafts.NewUseCase(fakeStore), func() {}, nil
	}
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), []string{"inspect", "--route-id", validUUID, "--revision", "1"}, &stdout, &stderr, connect)

	if status != 1 {
		t.Fatalf("expected status 1, got %d; stderr=%q", status, stderr.String())
	}
	if !strings.Contains(stderr.String(), "could not read route draft") {
		t.Fatalf("expected 'could not read route draft', got %q", stderr.String())
	}

	combined := stdout.String() + stderr.String()
	if strings.Contains(combined, secretGPX) {
		t.Fatalf("literal GPX fragment leaked: %q", combined)
	}
	if strings.Contains(combined, hexSecret) {
		t.Fatalf("hex-encoded GPX fragment leaked: %q", combined)
	}
	if strings.Contains(combined, "secretpw") || strings.Contains(combined, "secret-host") {
		t.Fatalf("database credential leaked: %q", combined)
	}
	if strings.Contains(combined, "detail sql select") {
		t.Fatalf("SQL detail leaked: %q", combined)
	}
}

func TestInspect_SuccessOutputWithAscentAndMultilineSource(t *testing.T) {
	routeID := uuid.MustParse("b0000000-0000-0000-0000-000000000002")
	ascent := 350.5
	createdAt := time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC)

	fakeStore := &fakeDraftStore{
		getFn: func(ctx context.Context, rID uuid.UUID, revNum int) (drafts.Draft, error) {
			return drafts.Draft{
				RouteID:                routeID,
				RevisionID:             101,
				RevisionNumber:         1,
				Source:                 "Federación Galega\nde Montañismo\r\n\tSection 1",
				Track:                  []routecatalog.Coordinate{{Latitude: 42.88, Longitude: -8.54}, {Latitude: 42.89, Longitude: -8.55}},
				DistanceMeters:         12500.4,
				CalculatedAscentMeters: &ascent,
				CreatedAt:              createdAt,
			}, nil
		},
	}

	connect := func(context.Context) (*drafts.UseCase, func(), error) {
		return drafts.NewUseCase(fakeStore), func() {}, nil
	}
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), []string{"inspect", "--route-id", routeID.String(), "--revision", "1"}, &stdout, &stderr, connect)

	if status != 0 {
		t.Fatalf("expected status 0, got %d; stderr=%q", status, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr, got %q", stderr.String())
	}

	out := stdout.String()
	assertSourceEscapedOnSingleLine(t, out)
	assertContainsSubstrings(t, out, []string{
		"route_id: b0000000-0000-0000-0000-000000000002\n",
		"revision_id: 101\n",
		"revision_number: 1\n",
		"status: draft\n",
		"distance_m: 12500.4\n",
		"calculated_ascent_m: 350.5\n",
		"track_points: 2\n",
		"created_at: 2026-09-26T12:00:00Z\n",
	})
	assertForbiddenSubstrings(t, out, []string{
		"42.88",
		"-8.54",
		"<gpx",
		"/api/",
	})
}

func TestInspect_SuccessOutputWithAbsentAscent(t *testing.T) {
	routeID := uuid.MustParse("b0000000-0000-0000-0000-000000000002")
	createdAt := time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC)

	fakeStore := &fakeDraftStore{
		getFn: func(ctx context.Context, rID uuid.UUID, revNum int) (drafts.Draft, error) {
			return drafts.Draft{
				RouteID:                routeID,
				RevisionID:             102,
				RevisionNumber:         1,
				Source:                 "Test Source",
				Track:                  []routecatalog.Coordinate{{Latitude: 42.88, Longitude: -8.54}},
				DistanceMeters:         500.0,
				CalculatedAscentMeters: nil,
				CreatedAt:              createdAt,
			}, nil
		},
	}

	connect := func(context.Context) (*drafts.UseCase, func(), error) {
		return drafts.NewUseCase(fakeStore), func() {}, nil
	}
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), []string{"inspect", "--route-id", routeID.String(), "--revision", "1"}, &stdout, &stderr, connect)

	if status != 0 {
		t.Fatalf("expected status 0, got %d; stderr=%q", status, stderr.String())
	}
	out := stdout.String()
	assertContainsSubstrings(t, out, []string{"calculated_ascent_m: absent\n"})
	assertForbiddenSubstrings(t, out, []string{"calculated_ascent_m: 0"})
}

func TestInspect_SourceUnicodeSeparatorsStayOnOneLine(t *testing.T) {
	var stdout bytes.Buffer
	writeDraftSummary(&stdout, drafts.Draft{Source: "first\u2028second\u2029third"})

	if !strings.Contains(stdout.String(), "source: first\\u2028second\\u2029third\n") {
		t.Fatalf("source separators were not escaped: %q", stdout.String())
	}
}

func assertSourceEscapedOnSingleLine(t *testing.T, out string) {
	t.Helper()
	var sourceLine string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.HasPrefix(l, "source: ") {
			sourceLine = l
		}
	}
	if sourceLine == "" {
		t.Fatalf("missing source line in output: %q", out)
	}
	if !strings.Contains(sourceLine, `\n`) || !strings.Contains(sourceLine, `\r`) || !strings.Contains(sourceLine, `\t`) {
		t.Fatalf("expected escaped control characters in source line, got %q", sourceLine)
	}
}
