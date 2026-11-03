package publicapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	"github.com/DeJordev/saefora/internal/locationexperience/resolve"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// The use case is the production implementation of the consumer-owned port.
var _ publicapi.Resolver = (*resolve.Resolver)(nil)

// fakeResolver answers every resolution with answer and records the
// selections it received.
type fakeResolver struct {
	mu         sync.Mutex
	selections []locationexperience.GeographicNameSelection
	answer     func(context.Context, locationexperience.GeographicNameSelection) (locationexperience.GeographicNameResolution, error)
}

func (f *fakeResolver) Resolve(ctx context.Context, selection locationexperience.GeographicNameSelection) (locationexperience.GeographicNameResolution, error) {
	f.mu.Lock()
	f.selections = append(f.selections, selection)
	f.mu.Unlock()
	return f.answer(ctx, selection)
}

func (f *fakeResolver) received() []locationexperience.GeographicNameSelection {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]locationexperience.GeographicNameSelection(nil), f.selections...)
}

func resolverAnswering(resolution locationexperience.GeographicNameResolution, err error) *fakeResolver {
	return &fakeResolver{answer: func(context.Context, locationexperience.GeographicNameSelection) (locationexperience.GeographicNameResolution, error) {
		return resolution, err
	}}
}

func newResolutionHandler(resolver publicapi.Resolver) publicapi.ResolutionHandler {
	return publicapi.NewResolutionHandler(resolver, searchlimit.New())
}

// resolutionRequest decodes raw exactly as the generated transport does.
func resolutionRequest(t *testing.T, raw string) api.ResolveGeographicNameRequestObject {
	t.Helper()
	var body api.GeographicNameResolutionRequest
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	return api.ResolveGeographicNameRequestObject{Body: &body}
}

func ngbeRequest(t *testing.T, id string) api.ResolveGeographicNameRequestObject {
	t.Helper()
	return resolutionRequest(t, fmt.Sprintf(`{"source":"ngbe","id":%q}`, id))
}

// resolutionRefusal returns the status and code of a documented refusal,
// failing for any other response.
func resolutionRefusal(t *testing.T, response api.ResolveGeographicNameResponseObject) (int, api.GeographicNameResolutionApiErrorCode) {
	t.Helper()
	switch r := response.(type) {
	case api.ResolveGeographicName400JSONResponse:
		assertNoStore(t, r.Headers.CacheControl)
		return 400, r.Body.Code
	case api.ResolveGeographicName404JSONResponse:
		assertNoStore(t, r.Headers.CacheControl)
		return 404, r.Body.Code
	case api.ResolveGeographicName503JSONResponse:
		assertNoStore(t, r.Headers.CacheControl)
		return 503, r.Body.Code
	default:
		t.Fatalf("response = %#v, want a resolution refusal", response)
		return 0, ""
	}
}

// resolutionBody returns the JSON of a successful resolution response.
func resolutionBody(t *testing.T, response api.ResolveGeographicNameResponseObject) string {
	t.Helper()
	ok, isOK := response.(api.ResolveGeographicName200JSONResponse)
	if !isOK {
		t.Fatalf("response = %#v, want 200", response)
	}
	assertNoStore(t, ok.Headers.CacheControl)
	body, err := json.Marshal(ok.Body)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return string(body)
}

func TestResolveGeographicNameResolvesTheExactSelectionOnceAndProjectsIt(t *testing.T) {
	tests := map[string]struct {
		request    string
		selection  locationexperience.GeographicNameSelection
		resolution locationexperience.GeographicNameResolution
		want       string
	}{
		"population": {
			request:    `{"source":"cartociudad_population","id":"pob_1.a:B-2"}`,
			selection:  locationexperience.GeographicNameSelection{Source: locationexperience.SourceCartoCiudadPopulation, ID: "pob_1.a:B-2"},
			resolution: resolvedPopulation("pob_1.a:B-2", 42.88, -8.54),
			want:       `{"coordinate":{"latitude":42.88,"longitude":-8.54},"id":"pob_1.a:B-2","kind":{"code":"population"},"name":"Lugar","source":"cartociudad_population"}`,
		},
		"ngbe keeps leading zeros": {
			request:    `{"source":"ngbe","id":"0077"}`,
			selection:  locationexperience.GeographicNameSelection{Source: locationexperience.SourceNGBE, ID: "0077"},
			resolution: resolvedNGBE("0077", "2.1.8", 42.88, -8.54),
			want:       `{"coordinate":{"latitude":42.88,"longitude":-8.54},"id":"0077","kind":{"code":"ngbe","ngbeCode":"2.1.8"},"name":"Lugar","source":"ngbe"}`,
		},
		"a point outside Galicia still resolves": {
			request:    `{"source":"ngbe","id":"77"}`,
			selection:  locationexperience.GeographicNameSelection{Source: locationexperience.SourceNGBE, ID: "77"},
			resolution: resolvedNGBE("77", "2.1.8", 40.42, -3.7),
			want:       `{"coordinate":{"latitude":40.42,"longitude":-3.7},"id":"77","kind":{"code":"ngbe","ngbeCode":"2.1.8"},"name":"Lugar","source":"ngbe"}`,
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			resolver := resolverAnswering(test.resolution, nil)

			response, err := newResolutionHandler(resolver).ResolveGeographicName(context.Background(), resolutionRequest(t, test.request))
			if err != nil {
				t.Fatalf("ResolveGeographicName: %v", err)
			}

			if got := resolver.received(); len(got) != 1 || got[0] != test.selection {
				t.Fatalf("resolved %d selections, want exactly the requested one", len(got))
			}
			if got := resolutionBody(t, response); got != test.want {
				t.Fatalf("body = %s\nwant   %s", got, test.want)
			}
		})
	}
}

func TestResolveGeographicNameRefusesInvalidRequestsBeforeResolving(t *testing.T) {
	bodies := map[string]string{
		"empty object":           `{}`,
		"unknown source":         `{"source":"catastro","id":"1"}`,
		"missing source":         `{"id":"1"}`,
		"non-string source":      `{"source":7,"id":"1"}`,
		"population without id":  `{"source":"cartociudad_population"}`,
		"population null id":     `{"source":"cartociudad_population","id":null}`,
		"population numeric id":  `{"source":"cartociudad_population","id":1}`,
		"population empty id":    `{"source":"cartociudad_population","id":""}`,
		"population bad byte":    `{"source":"cartociudad_population","id":"a/b"}`,
		"population non-ascii":   `{"source":"cartociudad_population","id":"ñ"}`,
		"population 65 bytes":    fmt.Sprintf(`{"source":"cartociudad_population","id":%q}`, strings.Repeat("a", 65)),
		"ngbe without id":        `{"source":"ngbe"}`,
		"ngbe numeric id":        `{"source":"ngbe","id":77}`,
		"ngbe non-digit id":      `{"source":"ngbe","id":"7a"}`,
		"ngbe 21 digits":         fmt.Sprintf(`{"source":"ngbe","id":%q}`, strings.Repeat("7", 21)),
		"non-object JSON string": `"ngbe"`,
	}
	requests := map[string]api.ResolveGeographicNameRequestObject{
		"missing body": {},
		"zero union":   {Body: &api.GeographicNameResolutionRequest{}},
	}
	for name, raw := range bodies {
		requests[name] = resolutionRequest(t, raw)
	}
	for name, request := range requests {
		t.Run(name, func(t *testing.T) {
			resolver := resolverAnswering(locationexperience.GeographicNameResolution{}, nil)

			response, err := newResolutionHandler(resolver).ResolveGeographicName(context.Background(), request)
			if err != nil {
				t.Fatalf("ResolveGeographicName: %v", err)
			}

			if status, code := resolutionRefusal(t, response); status != 400 || code != api.GeographicNameResolutionApiErrorCodeInvalidRequest {
				t.Fatalf("refusal = %d %s, want 400 invalid_request", status, code)
			}
			if calls := len(resolver.received()); calls != 0 {
				t.Fatalf("resolved %d times, want none", calls)
			}
		})
	}
}

func TestResolveGeographicNameAcceptsTheInclusiveIdentifierLimits(t *testing.T) {
	population := strings.Repeat("a", 64)
	item := strings.Repeat("7", 20)
	tests := map[string]locationexperience.GeographicNameResolution{
		fmt.Sprintf(`{"source":"cartociudad_population","id":%q}`, population): resolvedPopulation(population, 42.88, -8.54),
		fmt.Sprintf(`{"source":"ngbe","id":%q}`, item):                         resolvedNGBE(item, "2.1.8", 42.88, -8.54),
	}
	for raw, resolution := range tests {
		response, err := newResolutionHandler(resolverAnswering(resolution, nil)).ResolveGeographicName(context.Background(), resolutionRequest(t, raw))
		if err != nil {
			t.Fatalf("ResolveGeographicName: %v", err)
		}

		resolutionBody(t, response)
	}
}

func TestResolveGeographicNameMapsSourceOutcomesToRefusals(t *testing.T) {
	tests := map[string]struct {
		err    error
		status int
		code   api.GeographicNameResolutionApiErrorCode
	}{
		"absent or unusable result": {
			err:    fmt.Errorf("read item: %w", locationexperience.ErrResultUnavailable),
			status: 404, code: api.GeographicNameResolutionApiErrorCodeResultUnavailable,
		},
		"source failure": {
			err:    fmt.Errorf("read item: %w", locationexperience.ErrResolutionUnavailable),
			status: 503, code: api.GeographicNameResolutionApiErrorCodeSourceUnavailable,
		},
		"own budget expiry with a live caller": {
			err:    fmt.Errorf("%w: %w", locationexperience.ErrResolutionUnavailable, context.DeadlineExceeded),
			status: 503, code: api.GeographicNameResolutionApiErrorCodeSourceUnavailable,
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			resolver := resolverAnswering(locationexperience.GeographicNameResolution{}, test.err)

			response, err := newResolutionHandler(resolver).ResolveGeographicName(context.Background(), ngbeRequest(t, "77"))
			if err != nil {
				t.Fatalf("ResolveGeographicName: %v", err)
			}

			if status, code := resolutionRefusal(t, response); status != test.status || code != test.code {
				t.Fatalf("refusal = %d %s, want %d %s", status, code, test.status, test.code)
			}
		})
	}
}

func TestResolveGeographicNameReturnsDefectsWithoutTheirCause(t *testing.T) {
	hostile := errors.New("GET https://upstream.example/" + sentinelSearchID + " " + sentinelSearchName)
	mismatched := resolvedNGBE("1"+sentinelSearchID, "2.1.8", 42.88, -8.54)
	mismatched.Name = sentinelSearchName
	unusable := resolvedNGBE(sentinelSearchID, "2.1.8", 0, 0)
	unusable.Name = sentinelSearchName
	excluded := resolvedNGBE(sentinelSearchID, "9.9.9", 42.88, -8.54)
	excluded.Name = sentinelSearchName
	tests := map[string]*fakeResolver{
		"unexpected error":               resolverAnswering(locationexperience.GeographicNameResolution{}, hostile),
		"resolver refuses the selection": resolverAnswering(locationexperience.GeographicNameResolution{}, locationexperience.ErrInvalidResolution),
		"result of another selection":    resolverAnswering(mismatched, nil),
		"result without a usable point":  resolverAnswering(unusable, nil),
		"result of an excluded class":    resolverAnswering(excluded, nil),
	}
	for name, resolver := range tests {
		t.Run(name, func(t *testing.T) {
			response, err := newResolutionHandler(resolver).ResolveGeographicName(context.Background(), ngbeRequest(t, sentinelSearchID))

			if err == nil || response != nil {
				t.Fatalf("ResolveGeographicName = %#v, %v; want only an error", response, err)
			}
			for _, text := range []string{err.Error(), fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", err)} {
				for _, private := range []string{sentinelSearchID, sentinelSearchName, "upstream.example", "42.88", "-8.54"} {
					if strings.Contains(text, private) {
						t.Fatalf("error %q discloses %q", text, private)
					}
				}
			}
		})
	}
}

func TestResolveGeographicNameLetsTheCallerPrevailOverALateOutcome(t *testing.T) {
	valid := resolvedNGBE("77", "2.1.8", 42.88, -8.54)
	late := map[string]struct {
		resolution locationexperience.GeographicNameResolution
		err        error
	}{
		"success":            {resolution: valid},
		"absent result":      {err: locationexperience.ErrResultUnavailable},
		"source failure":     {err: locationexperience.ErrResolutionUnavailable},
		"unexpected failure": {err: errors.New("late defect")},
		"incoherent result":  {resolution: resolvedNGBE("78", "2.1.8", 42.88, -8.54)},
	}
	for name, outcome := range late {
		for _, end := range []error{context.Canceled, context.DeadlineExceeded} {
			t.Run(name+"/"+end.Error(), func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				resolver := &fakeResolver{answer: func(context.Context, locationexperience.GeographicNameSelection) (locationexperience.GeographicNameResolution, error) {
					cancel()
					return outcome.resolution, outcome.err
				}}

				response, err := newResolutionHandler(resolver).ResolveGeographicName(ctxEndingWith(ctx, end), ngbeRequest(t, "77"))

				if response != nil || !errors.Is(err, end) {
					t.Fatalf("ResolveGeographicName = %#v, %v; want only %v", response, err, end)
				}
			})
		}
	}
}

func TestResolveGeographicNameDoesNotResolveForAnEndedCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	resolver := resolverAnswering(locationexperience.GeographicNameResolution{}, nil)

	response, err := newResolutionHandler(resolver).ResolveGeographicName(ctx, ngbeRequest(t, "77"))

	if response != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("ResolveGeographicName = %#v, %v; want only the cancellation", response, err)
	}
	if calls := len(resolver.received()); calls != 0 {
		t.Fatalf("resolved %d times, want none", calls)
	}
}
