package adminapp

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/operations"
	"github.com/DeJordev/saefora/internal/forecast/targets"
)

// fakeRegistry is an in-memory targets.TargetRegistry for exercising
// dispatch without a database. Register mirrors production by running the
// real forecast.ValidateTargetInput before deferring to registerFunc, so
// tests exercise the same validation-error shape the PostgreSQL adapter
// returns.
type fakeRegistry struct {
	registerFunc   func(ctx context.Context, sourceCapability, sourceReference string, point forecast.Point) (forecast.TargetReference, error)
	listFunc       func(ctx context.Context, includeInactive bool) ([]forecast.TargetReference, error)
	deactivateFunc func(ctx context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error)
	reactivateFunc func(ctx context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error)
}

func (f *fakeRegistry) Register(ctx context.Context, sourceCapability, sourceReference string, point forecast.Point) (forecast.TargetReference, error) {
	if err := forecast.ValidateTargetInput(sourceCapability, sourceReference, point); err != nil {
		return forecast.TargetReference{}, err
	}
	return f.registerFunc(ctx, sourceCapability, sourceReference, point)
}

func (f *fakeRegistry) List(ctx context.Context, includeInactive bool) ([]forecast.TargetReference, error) {
	return f.listFunc(ctx, includeInactive)
}

// Deactivate and Reactivate mirror Register: they run the real
// forecast.ValidateTargetReference before deferring to the test's own func,
// so tests exercise the same validation-error shape the PostgreSQL adapter
// returns.
func (f *fakeRegistry) Deactivate(ctx context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error) {
	if err := forecast.ValidateTargetReference(sourceCapability, sourceReference); err != nil {
		return forecast.TargetReference{}, err
	}
	return f.deactivateFunc(ctx, sourceCapability, sourceReference)
}

func (f *fakeRegistry) Reactivate(ctx context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error) {
	if err := forecast.ValidateTargetReference(sourceCapability, sourceReference); err != nil {
		return forecast.TargetReference{}, err
	}
	return f.reactivateFunc(ctx, sourceCapability, sourceReference)
}

var _ targets.TargetRegistry = (*fakeRegistry)(nil)

// connectingTo returns connectors that hand dispatch registry and record
// whether the caller released it via the returned close function.
func connectingTo(registry targets.TargetRegistry, closed *bool) connectors {
	return connectors{targets: func() (targets.TargetRegistry, func(), error) {
		return registry, func() { *closed = true }, nil
	}}
}

// failingToConnect returns connectors that fail before any store is reached,
// simulating missing configuration or a connectivity problem.
func failingToConnect(err error) connectors {
	return connectors{
		targets: func() (targets.TargetRegistry, func(), error) { return nil, nil, err },
		status:  func() (operations.StatusReader, func(), error) { return nil, nil, err },
	}
}

// neverConnect fails the test if dispatch ever connects, proving a help or
// parse-error path stayed database-free.
func neverConnect(t *testing.T) connectors {
	t.Helper()
	return connectors{
		targets: func() (targets.TargetRegistry, func(), error) {
			t.Fatal("connect must not be called on this path")
			return nil, nil, nil
		},
		status: func() (operations.StatusReader, func(), error) {
			t.Fatal("connect must not be called on this path")
			return nil, nil, nil
		},
	}
}

func TestDispatchPrintsForecastHelpWithoutArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch(nil, &stdout, &stderr, neverConnect(t))

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "target register") || !strings.Contains(stdout.String(), "target list") ||
		!strings.Contains(stdout.String(), "target deactivate") || !strings.Contains(stdout.String(), "target reactivate") ||
		!strings.Contains(stdout.String(), "  status") {
		t.Fatalf("expected forecast help listing every command, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no error output, got %q", stderr.String())
	}
}

func TestDispatchPrintsForecastHelpForHelpFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"--help"}, &stdout, &stderr, neverConnect(t))

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "target register") || !strings.Contains(stdout.String(), "target deactivate") {
		t.Fatalf("expected forecast help, got %q", stdout.String())
	}
}

func TestDispatchRejectsUnsupportedForecastCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"retire"}, &stdout, &stderr, neverConnect(t))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no standard output, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "unsupported") {
		t.Fatalf("expected an unsupported-command error, got %q", stderr.String())
	}
}

func TestDispatchPrintsTargetHelpWithoutSubcommand(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"target"}, &stdout, &stderr, neverConnect(t))

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "register") || !strings.Contains(stdout.String(), "list") ||
		!strings.Contains(stdout.String(), "deactivate") || !strings.Contains(stdout.String(), "reactivate") {
		t.Fatalf("expected target help listing all commands, got %q", stdout.String())
	}
}

func TestDispatchRejectsUnsupportedTargetCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"target", "retire"}, &stdout, &stderr, neverConnect(t))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "unsupported") {
		t.Fatalf("expected an unsupported-command error, got %q", stderr.String())
	}
}

func TestTargetRegisterPrintsHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"target", "register", "--help"}, &stdout, &stderr, neverConnect(t))

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "--source-capability") || !strings.Contains(stdout.String(), "--latitude") {
		t.Fatalf("expected register flag usage, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no error output, got %q", stderr.String())
	}
}

func TestTargetRegisterRejectsUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"target", "register", "--bogus", "x"}, &stdout, &stderr, neverConnect(t))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no standard output, got %q", stdout.String())
	}
}

func TestTargetRegisterRejectsUnexpectedArgument(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{
		"target", "register",
		"--source-capability", "route-catalog",
		"--source-reference", "trial",
		"--latitude", "42",
		"--longitude", "-8",
		"extra",
	}, &stdout, &stderr, neverConnect(t))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "extra") {
		t.Fatalf("expected the unexpected argument named in stderr, got %q", stderr.String())
	}
}

func TestTargetRegisterMapsValidationErrorToUsageExit(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	registry := &fakeRegistry{registerFunc: func(context.Context, string, string, forecast.Point) (forecast.TargetReference, error) {
		t.Fatal("registerFunc must not run when input validation already rejected the call")
		return forecast.TargetReference{}, nil
	}}

	status := dispatch([]string{
		"target", "register",
		"--source-capability", "route-catalog",
		"--source-reference", "trial",
		"--latitude", "142",
		"--longitude", "-8",
	}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no standard output, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "latitude") {
		t.Fatalf("expected the validation reason in stderr, got %q", stderr.String())
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetRegisterMapsOperationalErrorToFailureExitWithoutLeakingDetail(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	registry := &fakeRegistry{registerFunc: func(context.Context, string, string, forecast.Point) (forecast.TargetReference, error) {
		return forecast.TargetReference{}, errors.New("dial postgres://saefora:development-only@127.0.0.1:55432/saefora: connection refused")
	}}

	status := dispatch([]string{
		"target", "register",
		"--source-capability", "route-catalog",
		"--source-reference", "trial",
		"--latitude", "42",
		"--longitude", "-8",
	}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 1 {
		t.Fatalf("expected status 1, got %d", status)
	}
	if strings.Contains(stderr.String(), "postgres://") || strings.Contains(stderr.String(), "development-only") {
		t.Fatalf("expected no connection string in stderr, got %q", stderr.String())
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetRegisterPrintsRegisteredReferenceOnSuccess(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	validFrom := time.Date(2026, 9, 20, 10, 0, 0, 0, time.UTC)
	registry := &fakeRegistry{registerFunc: func(_ context.Context, sourceCapability, sourceReference string, point forecast.Point) (forecast.TargetReference, error) {
		return forecast.TargetReference{
			SourceCapability: sourceCapability,
			SourceReference:  sourceReference,
			Revision:         12,
			Point:            point,
			ValidFrom:        validFrom,
		}, nil
	}}

	status := dispatch([]string{
		"target", "register",
		"--source-capability", "route-catalog",
		"--source-reference", "trial-reference",
		"--latitude", "42",
		"--longitude", "-8",
	}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 0 {
		t.Fatalf("expected status 0, got %d; stderr=%q", status, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no error output, got %q", stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"active", "route-catalog/trial-reference", "revision=12", "42.000000", "-8.000000", "2026-09-20T10:00:00Z"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected output to contain %q, got %q", want, out)
		}
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetRegisterReportsConnectConfigurationErrorAsUsageExit(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{
		"target", "register",
		"--source-capability", "route-catalog",
		"--source-reference", "trial",
		"--latitude", "42",
		"--longitude", "-8",
	}, &stdout, &stderr, failingToConnect(errors.New("DATABASE_URL is required and must not be blank")))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "DATABASE_URL") {
		t.Fatalf("expected the configuration error in stderr, got %q", stderr.String())
	}
}

func TestTargetListPrintsHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"target", "list", "--help"}, &stdout, &stderr, neverConnect(t))

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "--state") {
		t.Fatalf("expected list flag usage, got %q", stdout.String())
	}
}

func TestTargetListRejectsUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"target", "list", "--bogus"}, &stdout, &stderr, neverConnect(t))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
}

func TestTargetListRejectsInvalidStateValue(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	registry := &fakeRegistry{listFunc: func(context.Context, bool) ([]forecast.TargetReference, error) {
		t.Fatal("listFunc must not run for an invalid --state value")
		return nil, nil
	}}

	status := dispatch([]string{"target", "list", "--state", "bogus"}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "--state") {
		t.Fatalf("expected the --state error in stderr, got %q", stderr.String())
	}
}

func TestTargetListPrintsActiveReferencesByDefault(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	var requestedIncludeInactive bool
	registry := &fakeRegistry{listFunc: func(_ context.Context, includeInactive bool) ([]forecast.TargetReference, error) {
		requestedIncludeInactive = includeInactive
		return []forecast.TargetReference{{
			SourceCapability: "route-catalog",
			SourceReference:  "trial",
			Revision:         3,
			Point:            forecast.Point{Latitude: 42, Longitude: -8},
			ValidFrom:        time.Date(2026, 9, 20, 10, 0, 0, 0, time.UTC),
		}}, nil
	}}

	status := dispatch([]string{"target", "list"}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 0 {
		t.Fatalf("expected status 0, got %d; stderr=%q", status, stderr.String())
	}
	if requestedIncludeInactive {
		t.Fatal("expected the default --state to request only active references")
	}
	if !strings.Contains(stdout.String(), "active route-catalog/trial") {
		t.Fatalf("expected the active reference listed, got %q", stdout.String())
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetListPrintsAllReferencesWithStateAll(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	var requestedIncludeInactive bool
	validUntil := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)
	registry := &fakeRegistry{listFunc: func(_ context.Context, includeInactive bool) ([]forecast.TargetReference, error) {
		requestedIncludeInactive = includeInactive
		return []forecast.TargetReference{{
			SourceCapability: "route-catalog",
			SourceReference:  "closed-trial",
			Revision:         3,
			Point:            forecast.Point{Latitude: 42, Longitude: -8},
			ValidFrom:        time.Date(2026, 9, 20, 10, 0, 0, 0, time.UTC),
			ValidUntil:       &validUntil,
		}}, nil
	}}

	status := dispatch([]string{"target", "list", "--state", "all"}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 0 {
		t.Fatalf("expected status 0, got %d; stderr=%q", status, stderr.String())
	}
	if !requestedIncludeInactive {
		t.Fatal("expected --state all to request every reference")
	}
	if !strings.Contains(stdout.String(), "inactive route-catalog/closed-trial") {
		t.Fatalf("expected the inactive reference listed, got %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "2026-09-21T00:00:00Z") {
		t.Fatalf("expected valid_until in the output, got %q", stdout.String())
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetListPrintsFriendlyMessageWhenEmpty(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	registry := &fakeRegistry{listFunc: func(context.Context, bool) ([]forecast.TargetReference, error) {
		return nil, nil
	}}

	status := dispatch([]string{"target", "list"}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "no forecast targets") {
		t.Fatalf("expected a friendly empty-result message, got %q", stdout.String())
	}
}

func TestTargetListMapsOperationalErrorToFailureExit(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	registry := &fakeRegistry{listFunc: func(context.Context, bool) ([]forecast.TargetReference, error) {
		return nil, errors.New("read tcp 127.0.0.1:55432: i/o timeout")
	}}

	status := dispatch([]string{"target", "list"}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 1 {
		t.Fatalf("expected status 1, got %d", status)
	}
	if strings.Contains(stderr.String(), "127.0.0.1") {
		t.Fatalf("expected no address/connection detail in stderr, got %q", stderr.String())
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetListReportsConnectConfigurationErrorAsUsageExit(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"target", "list"}, &stdout, &stderr, failingToConnect(errors.New("DATABASE_URL is required and must not be blank")))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "DATABASE_URL") {
		t.Fatalf("expected the configuration error in stderr, got %q", stderr.String())
	}
}

func TestTargetDeactivatePrintsHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"target", "deactivate", "--help"}, &stdout, &stderr, neverConnect(t))

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "--source-capability") || !strings.Contains(stdout.String(), "--source-reference") {
		t.Fatalf("expected deactivate flag usage, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no error output, got %q", stderr.String())
	}
}

func TestTargetDeactivateRejectsUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"target", "deactivate", "--bogus", "x"}, &stdout, &stderr, neverConnect(t))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no standard output, got %q", stdout.String())
	}
}

func TestTargetDeactivateRejectsUnexpectedArgument(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{
		"target", "deactivate",
		"--source-capability", "route-catalog",
		"--source-reference", "trial",
		"extra",
	}, &stdout, &stderr, neverConnect(t))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "extra") {
		t.Fatalf("expected the unexpected argument named in stderr, got %q", stderr.String())
	}
}

func TestTargetDeactivateMapsValidationErrorToUsageExit(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	registry := &fakeRegistry{deactivateFunc: func(context.Context, string, string) (forecast.TargetReference, error) {
		t.Fatal("deactivateFunc must not run when input validation already rejected the call")
		return forecast.TargetReference{}, nil
	}}

	status := dispatch([]string{
		"target", "deactivate",
		"--source-capability", "route-catalog",
		"--source-reference", "",
	}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "source reference") {
		t.Fatalf("expected the validation reason in stderr, got %q", stderr.String())
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetDeactivateMapsReferenceNotFoundToUsageExit(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	registry := &fakeRegistry{deactivateFunc: func(context.Context, string, string) (forecast.TargetReference, error) {
		return forecast.TargetReference{}, forecast.ErrTargetReferenceNotFound
	}}

	status := dispatch([]string{
		"target", "deactivate",
		"--source-capability", "route-catalog",
		"--source-reference", "never-registered",
	}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "not found") {
		t.Fatalf("expected the not-found reason in stderr, got %q", stderr.String())
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetDeactivateMapsOperationalErrorToFailureExitWithoutLeakingDetail(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	registry := &fakeRegistry{deactivateFunc: func(context.Context, string, string) (forecast.TargetReference, error) {
		return forecast.TargetReference{}, errors.New("dial postgres://saefora:development-only@127.0.0.1:55432/saefora: connection refused")
	}}

	status := dispatch([]string{
		"target", "deactivate",
		"--source-capability", "route-catalog",
		"--source-reference", "trial",
	}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 1 {
		t.Fatalf("expected status 1, got %d", status)
	}
	if strings.Contains(stderr.String(), "postgres://") || strings.Contains(stderr.String(), "development-only") {
		t.Fatalf("expected no connection string in stderr, got %q", stderr.String())
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetDeactivatePrintsReferenceOnSuccess(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	validFrom := time.Date(2026, 9, 20, 10, 0, 0, 0, time.UTC)
	validUntil := time.Date(2026, 9, 21, 8, 0, 0, 0, time.UTC)
	registry := &fakeRegistry{deactivateFunc: func(_ context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error) {
		return forecast.TargetReference{
			SourceCapability: sourceCapability,
			SourceReference:  sourceReference,
			Revision:         12,
			Point:            forecast.Point{Latitude: 42, Longitude: -8},
			ValidFrom:        validFrom,
			ValidUntil:       &validUntil,
		}, nil
	}}

	status := dispatch([]string{
		"target", "deactivate",
		"--source-capability", "route-catalog",
		"--source-reference", "trial-reference",
	}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 0 {
		t.Fatalf("expected status 0, got %d; stderr=%q", status, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"inactive", "route-catalog/trial-reference", "revision=12", "2026-09-21T08:00:00Z"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected output to contain %q, got %q", want, out)
		}
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetDeactivateReportsConnectConfigurationErrorAsUsageExit(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{
		"target", "deactivate",
		"--source-capability", "route-catalog",
		"--source-reference", "trial",
	}, &stdout, &stderr, failingToConnect(errors.New("DATABASE_URL is required and must not be blank")))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "DATABASE_URL") {
		t.Fatalf("expected the configuration error in stderr, got %q", stderr.String())
	}
}

func TestTargetReactivatePrintsHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"target", "reactivate", "--help"}, &stdout, &stderr, neverConnect(t))

	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
	if !strings.Contains(stdout.String(), "--source-capability") || !strings.Contains(stdout.String(), "--source-reference") {
		t.Fatalf("expected reactivate flag usage, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no error output, got %q", stderr.String())
	}
}

func TestTargetReactivateRejectsUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{"target", "reactivate", "--bogus", "x"}, &stdout, &stderr, neverConnect(t))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no standard output, got %q", stdout.String())
	}
}

func TestTargetReactivateRejectsUnexpectedArgument(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{
		"target", "reactivate",
		"--source-capability", "route-catalog",
		"--source-reference", "trial",
		"extra",
	}, &stdout, &stderr, neverConnect(t))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "extra") {
		t.Fatalf("expected the unexpected argument named in stderr, got %q", stderr.String())
	}
}

func TestTargetReactivateMapsValidationErrorToUsageExit(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	registry := &fakeRegistry{reactivateFunc: func(context.Context, string, string) (forecast.TargetReference, error) {
		t.Fatal("reactivateFunc must not run when input validation already rejected the call")
		return forecast.TargetReference{}, nil
	}}

	status := dispatch([]string{
		"target", "reactivate",
		"--source-capability", "",
		"--source-reference", "trial",
	}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "source capability") {
		t.Fatalf("expected the validation reason in stderr, got %q", stderr.String())
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetReactivateMapsReferenceNotFoundToUsageExit(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	registry := &fakeRegistry{reactivateFunc: func(context.Context, string, string) (forecast.TargetReference, error) {
		return forecast.TargetReference{}, forecast.ErrTargetReferenceNotFound
	}}

	status := dispatch([]string{
		"target", "reactivate",
		"--source-capability", "route-catalog",
		"--source-reference", "never-registered",
	}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "not found") {
		t.Fatalf("expected the not-found reason in stderr, got %q", stderr.String())
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetReactivateMapsOperationalErrorToFailureExitWithoutLeakingDetail(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	registry := &fakeRegistry{reactivateFunc: func(context.Context, string, string) (forecast.TargetReference, error) {
		return forecast.TargetReference{}, errors.New("read tcp 127.0.0.1:55432: i/o timeout")
	}}

	status := dispatch([]string{
		"target", "reactivate",
		"--source-capability", "route-catalog",
		"--source-reference", "trial",
	}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 1 {
		t.Fatalf("expected status 1, got %d", status)
	}
	if strings.Contains(stderr.String(), "127.0.0.1") {
		t.Fatalf("expected no address/connection detail in stderr, got %q", stderr.String())
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetReactivatePrintsReferenceOnSuccess(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var closed bool
	validFrom := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	registry := &fakeRegistry{reactivateFunc: func(_ context.Context, sourceCapability, sourceReference string) (forecast.TargetReference, error) {
		return forecast.TargetReference{
			SourceCapability: sourceCapability,
			SourceReference:  sourceReference,
			Revision:         12,
			Point:            forecast.Point{Latitude: 42, Longitude: -8},
			ValidFrom:        validFrom,
		}, nil
	}}

	status := dispatch([]string{
		"target", "reactivate",
		"--source-capability", "route-catalog",
		"--source-reference", "trial-reference",
	}, &stdout, &stderr, connectingTo(registry, &closed))

	if status != 0 {
		t.Fatalf("expected status 0, got %d; stderr=%q", status, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"active", "route-catalog/trial-reference", "revision=12", "2026-09-21T09:00:00Z"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected output to contain %q, got %q", want, out)
		}
	}
	if !closed {
		t.Fatal("expected the registry connection to be released")
	}
}

func TestTargetReactivateReportsConnectConfigurationErrorAsUsageExit(t *testing.T) {
	var stdout, stderr bytes.Buffer

	status := dispatch([]string{
		"target", "reactivate",
		"--source-capability", "route-catalog",
		"--source-reference", "trial",
	}, &stdout, &stderr, failingToConnect(errors.New("DATABASE_URL is required and must not be blank")))

	if status != 2 {
		t.Fatalf("expected status 2, got %d", status)
	}
	if !strings.Contains(stderr.String(), "DATABASE_URL") {
		t.Fatalf("expected the configuration error in stderr, got %q", stderr.String())
	}
}

// The dispatch-level tests above prove connectFunc failures are reported
// safely for whatever error a connectFunc returns. The two tests below prove
// the one production connectFunc, connectPostgresRegistry, actually returns
// such a safe error itself — in particular that a malformed DATABASE_URL
// never reaches stderr through it, which nothing else in this file exercises.

func TestConnectPostgresRegistryRejectsMissingDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	registry, closeRegistry, err := connectPostgresRegistry()

	if registry != nil {
		t.Fatalf("expected a nil registry on failure, got %v", registry)
	}
	if closeRegistry != nil {
		t.Fatal("expected a nil closeRegistry on failure")
	}
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("expected a DATABASE_URL configuration error, got %v", err)
	}
}

func TestConnectPostgresRegistryRedactsMalformedDatabaseURL(t *testing.T) {
	const malformedDatabaseURL = "not-a-valid-url"
	t.Setenv("DATABASE_URL", malformedDatabaseURL)

	registry, closeRegistry, err := connectPostgresRegistry()

	if registry != nil {
		t.Fatalf("expected a nil registry on failure, got %v", registry)
	}
	if closeRegistry != nil {
		t.Fatal("expected a nil closeRegistry on failure")
	}
	if err == nil {
		t.Fatal("expected an error for a malformed DATABASE_URL")
	}
	if strings.Contains(err.Error(), malformedDatabaseURL) {
		t.Fatalf("expected no connection string in the error, got %v", err)
	}
}
