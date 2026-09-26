package adminapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

type fakeDraftStore struct {
	importFn func(ctx context.Context, params drafts.CreateParams) (drafts.ImportResult, error)
	getFn    func(ctx context.Context, routeID uuid.UUID, revisionNumber int) (drafts.Draft, error)
}

func (f *fakeDraftStore) CreateDraft(ctx context.Context, params drafts.CreateParams) (drafts.ImportResult, error) {
	if f.importFn != nil {
		return f.importFn(ctx, params)
	}
	return drafts.ImportResult{}, errors.New("unimplemented")
}

func (f *fakeDraftStore) GetDraft(ctx context.Context, routeID uuid.UUID, revisionNumber int) (drafts.Draft, error) {
	if f.getFn != nil {
		return f.getFn(ctx, routeID, revisionNumber)
	}
	return drafts.Draft{}, errors.New("unimplemented")
}

const validGPX = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <trk>
    <name>Test</name>
    <trkseg>
      <trkpt lat="42.8805" lon="-8.5456"><ele>260.0</ele></trkpt>
      <trkpt lat="42.8810" lon="-8.5460"><ele>275.0</ele></trkpt>
    </trkseg>
  </trk>
</gpx>`

func writeTempFile(t *testing.T, content []byte) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "track.gpx")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}
	return path
}

func TestImport_MissingAndInvalidArguments(t *testing.T) {
	gpxPath := writeTempFile(t, []byte(validGPX))

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing all flags",
			args: []string{"import"},
			want: "--gpx and --source are required",
		},
		{
			name: "missing source",
			args: []string{"import", "--gpx", gpxPath},
			want: "--gpx and --source are required",
		},
		{
			name: "missing gpx",
			args: []string{"import", "--source", "Fed Montaña"},
			want: "--gpx and --source are required",
		},
		{
			name: "extra positional argument",
			args: []string{"import", "--gpx", gpxPath, "--source", "Fed", "extra"},
			want: "unexpected positional arguments",
		},
		{
			name: "unknown flag",
			args: []string{"import", "--gpx", gpxPath, "--source", "Fed", "--unknown"},
			want: "flag provided but not defined: -unknown",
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

func TestImport_BlankSourceRejectedWithStatus2(t *testing.T) {
	gpxPath := writeTempFile(t, []byte(validGPX))

	var stdout, stderr bytes.Buffer
	status := Run(context.Background(), []string{"import", "--gpx", gpxPath, "--source", "   "}, &stdout, &stderr)
	if status != 2 {
		t.Fatalf("expected status 2, got %d; stderr=%q", status, stderr.String())
	}
	if !strings.Contains(stderr.String(), "source cannot be blank") {
		t.Fatalf("expected blank source message, got %q", stderr.String())
	}
}

func TestImport_FileNotFoundOrUnreadable(t *testing.T) {
	var stdout, stderr bytes.Buffer
	missingPath := filepath.Join(t.TempDir(), "nonexistent.gpx")
	status := Run(context.Background(), []string{"import", "--gpx", missingPath, "--source", "Fed"}, &stdout, &stderr)

	if status != 2 {
		t.Fatalf("expected status 2, got %d; stderr=%q", status, stderr.String())
	}
	if !strings.Contains(stderr.String(), "could not read GPX file") {
		t.Fatalf("expected 'could not read GPX file', got %q", stderr.String())
	}
	// Assert path is not leaked in stderr
	if strings.Contains(stderr.String(), missingPath) {
		t.Fatalf("path leaked in stderr: %q", stderr.String())
	}
}

func TestImport_FileExceeds10MiB(t *testing.T) {
	// 10 MiB + 1 byte
	largeContent := make([]byte, 10*1024*1024+1)
	largePath := writeTempFile(t, largeContent)

	var stdout, stderr bytes.Buffer
	status := Run(context.Background(), []string{"import", "--gpx", largePath, "--source", "Fed"}, &stdout, &stderr)

	if status != 2 {
		t.Fatalf("expected status 2, got %d; stderr=%q", status, stderr.String())
	}
	if !strings.Contains(stderr.String(), "GPX file exceeds maximum size of 10 MiB") {
		t.Fatalf("expected 10 MiB size error, got %q", stderr.String())
	}
}

func TestImport_MalformedGPXReportsSafeParserReason(t *testing.T) {
	malformedPath := writeTempFile(t, []byte("<not-gpx>broken"))

	connect := func(context.Context) (*drafts.UseCase, func(), error) {
		return drafts.NewUseCase(&fakeDraftStore{}), func() {}, nil
	}
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), []string{"import", "--gpx", malformedPath, "--source", "Fed"}, &stdout, &stderr, connect)

	if status != 2 {
		t.Fatalf("expected status 2, got %d; stderr=%q", status, stderr.String())
	}
	if !strings.Contains(stderr.String(), "GPX XML is malformed or has an invalid root") {
		t.Fatalf("expected malformed XML reason, got %q", stderr.String())
	}
}

func TestImport_DatabaseConfigurationErrors(t *testing.T) {
	gpxPath := writeTempFile(t, []byte(validGPX))

	t.Run("missing DATABASE_URL", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		var stdout, stderr bytes.Buffer
		status := Run(context.Background(), []string{"import", "--gpx", gpxPath, "--source", "Fed"}, &stdout, &stderr)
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
		status := Run(context.Background(), []string{"import", "--gpx", gpxPath, "--source", "Fed"}, &stdout, &stderr)
		if status != 2 {
			t.Fatalf("expected status 2, got %d; stderr=%q", status, stderr.String())
		}
		if !strings.Contains(stderr.String(), "invalid DATABASE_URL") {
			t.Fatalf("expected invalid DATABASE_URL message, got %q", stderr.String())
		}
	})
}

func TestImport_StorageFailureMasksSensitiveDetails(t *testing.T) {
	gpxPath := writeTempFile(t, []byte(validGPX))

	// Injected error carrying literal and hex-encoded GPX fragments and private DB info
	secretGPX := "SECRET_GPX_PAYLOAD"
	hexSecret := fmt.Sprintf("\\x%x", secretGPX)
	secretDB := "postgres://user:secretpw@secret-host:5432/db"

	injectedErr := fmt.Errorf("storage failure with %s and %s on %s: detail sql insert into table", secretGPX, hexSecret, secretDB)

	fakeStore := &fakeDraftStore{
		importFn: func(ctx context.Context, params drafts.CreateParams) (drafts.ImportResult, error) {
			return drafts.ImportResult{}, injectedErr
		},
	}

	connect := func(context.Context) (*drafts.UseCase, func(), error) {
		return drafts.NewUseCase(fakeStore), func() {}, nil
	}
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), []string{"import", "--gpx", gpxPath, "--source", "Fed"}, &stdout, &stderr, connect)

	if status != 1 {
		t.Fatalf("expected status 1, got %d; stderr=%q", status, stderr.String())
	}
	if !strings.Contains(stderr.String(), "could not save route draft") {
		t.Fatalf("expected 'could not save route draft', got %q", stderr.String())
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
	if strings.Contains(combined, "detail sql insert") {
		t.Fatalf("SQL detail leaked: %q", combined)
	}
}

func TestImport_WrappedStorageValidationErrorsStayPrivate(t *testing.T) {
	gpxPath := writeTempFile(t, []byte(validGPX))
	for _, tc := range []struct {
		name  string
		cause error
	}{
		{"blank source", drafts.ErrBlankSource},
		{"GPX validation", &gpx.ValidationError{Reason: gpx.MalformedXML}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			secret := "PRIVATE_GPX_AND_DATABASE_URL"
			fakeStore := &fakeDraftStore{
				importFn: func(context.Context, drafts.CreateParams) (drafts.ImportResult, error) {
					return drafts.ImportResult{}, fmt.Errorf("storage detail %s: %w", secret, tc.cause)
				},
			}
			connect := func(context.Context) (*drafts.UseCase, func(), error) {
				return drafts.NewUseCase(fakeStore), func() {}, nil
			}
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), []string{"import", "--gpx", gpxPath, "--source", "Fed"}, &stdout, &stderr, connect)
			if status != 1 || stderr.String() != "error: could not save route draft\n" || stdout.Len() != 0 {
				t.Fatalf("storage failure status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}

func TestImport_SuccessOutputFormatting(t *testing.T) {
	gpxPath := writeTempFile(t, []byte(validGPX))

	routeID := uuid.MustParse("a0000000-0000-0000-0000-000000000001")
	fakeStore := &fakeDraftStore{
		importFn: func(ctx context.Context, params drafts.CreateParams) (drafts.ImportResult, error) {
			return drafts.ImportResult{
				RouteID:        routeID,
				RevisionID:     42,
				RevisionNumber: 1,
			}, nil
		},
	}

	connect := func(context.Context) (*drafts.UseCase, func(), error) {
		return drafts.NewUseCase(fakeStore), func() {}, nil
	}
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), []string{"import", "--gpx", gpxPath, "--source", "Fed"}, &stdout, &stderr, connect)

	if status != 0 {
		t.Fatalf("expected status 0, got %d; stderr=%q", status, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr, got %q", stderr.String())
	}

	out := stdout.String()
	assertContainsSubstrings(t, out, []string{
		"route_id: a0000000-0000-0000-0000-000000000001\n",
		"revision_id: 42\n",
		"revision_number: 1\n",
	})
	assertForbiddenSubstrings(t, out, []string{
		"42.8805",
		"-8.5456",
		"<gpx",
		"<trk",
		"/api/",
		"http",
		"Fed",
	})
}

func assertContainsSubstrings(t *testing.T, s string, subs []string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Fatalf("expected output to contain %q, got %q", sub, s)
		}
	}
}

func assertForbiddenSubstrings(t *testing.T, s string, subs []string) {
	t.Helper()
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			t.Fatalf("forbidden substring %q leaked in output: %q", sub, s)
		}
	}
}
