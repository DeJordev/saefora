package forecast

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeNumericProvider struct {
	response NumericForecast
	point    Point
	calls    int
	err      error
}

func (p *fakeNumericProvider) FetchNumeric(_ context.Context, point Point) (NumericForecast, error) {
	p.calls++
	p.point = point
	if p.err != nil {
		return NumericForecast{}, p.err
	}
	return p.response, nil
}

type fakeRawResponseStore struct {
	artifacts  []RawResponseArtifact
	err        error
	afterStore func()
}

func (s *fakeRawResponseStore) Store(_ context.Context, artifact RawResponseArtifact) (RawResponseID, error) {
	if s.err != nil {
		return 0, s.err
	}
	s.artifacts = append(s.artifacts, artifact)
	if s.afterStore != nil {
		s.afterStore()
	}
	return RawResponseID(len(s.artifacts)), nil
}

func (s *fakeRawResponseStore) Get(_ context.Context, id RawResponseID) (RawResponseArtifact, error) {
	if id <= 0 || int(id) > len(s.artifacts) {
		return RawResponseArtifact{}, errors.New("raw artifact not found")
	}
	return s.artifacts[id-1], nil
}

func (s *fakeRawResponseStore) DeleteOlderThan(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}

type fakeValueStore struct {
	values         []NumericValue
	sky            []SkyCondition
	valueErr       error
	skyCondErr     error
	correctedValue bool
	correctedSky   bool
}

func (s *fakeValueStore) StoreValue(_ context.Context, _ TargetRevisionID, value NumericValue) (bool, error) {
	if s.valueErr != nil {
		return false, s.valueErr
	}
	s.values = append(s.values, value)
	return s.correctedValue, nil
}

func (s *fakeValueStore) StoreSkyCondition(_ context.Context, _ TargetRevisionID, condition SkyCondition) (bool, error) {
	if s.skyCondErr != nil {
		return false, s.skyCondErr
	}
	s.sky = append(s.sky, condition)
	return s.correctedSky, nil
}

func TestIngestTargetStoresRawAndNormalizedValues(t *testing.T) {
	modelRun := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)
	validInstant := modelRun.Add(6 * time.Hour)
	requested := Point{Longitude: -8.51, Latitude: 43.21}
	effective := Point{Longitude: -8.505, Latitude: 43.215}
	provider := &fakeNumericProvider{response: NumericForecast{
		Model:       "WRF",
		Grid:        "1km",
		ModelRun:    modelRun,
		RawResponse: []byte(`{"type":"FeatureCollection"}`),
		Values: []NumericValue{{
			Model:          "WRF",
			Grid:           "1km",
			ModelRun:       modelRun,
			ValidInstant:   validInstant,
			Variable:       VariableAirTemperature,
			Unit:           UnitDegreesCelsius,
			Value:          18.4,
			RequestedPoint: requested,
			EffectivePoint: effective,
			Provenance:     Provenance{SourceField: "temperature", SourceVersion: "meteosix_v5"},
		}},
		SkyConditions: []SkyCondition{{
			Model:          "WRF",
			Grid:           "1km",
			ModelRun:       modelRun,
			ValidInstant:   validInstant,
			Code:           "SUNNY",
			RequestedPoint: requested,
			EffectivePoint: effective,
			Provenance:     Provenance{SourceField: "sky_state", SourceVersion: "meteosix_v5"},
		}},
	}}
	rawStore := &fakeRawResponseStore{}
	valueStore := &fakeValueStore{}
	retrievedAt := time.Date(2026, 9, 21, 7, 30, 0, 0, time.UTC)
	target := TargetReference{Revision: 42, Point: requested}

	result, err := IngestTarget(context.Background(), target, provider, rawStore, valueStore, func() time.Time { return retrievedAt })
	if err != nil {
		t.Fatalf("ingest target: %v", err)
	}

	if provider.calls != 1 || provider.point != requested {
		t.Fatalf("expected one provider call for %v, got %d for %v", requested, provider.calls, provider.point)
	}
	if len(rawStore.artifacts) != 1 || string(rawStore.artifacts[0].Response) != string(provider.response.RawResponse) {
		t.Fatalf("expected one exact raw artifact, got %+v", rawStore.artifacts)
	}
	artifact := rawStore.artifacts[0]
	if artifact.Model != "WRF" || artifact.Grid != "1km" || !artifact.ModelRun.Equal(modelRun) || !artifact.RetrievedAt.Equal(retrievedAt) {
		t.Fatalf("raw artifact lost run metadata: %+v", artifact)
	}
	if len(valueStore.values) != 1 || valueStore.values[0].RequestedPoint != requested || valueStore.values[0].EffectivePoint != effective {
		t.Fatalf("numeric provenance not preserved: %+v", valueStore.values)
	}
	if len(valueStore.sky) != 1 || valueStore.sky[0].RequestedPoint != requested || valueStore.sky[0].EffectivePoint != effective {
		t.Fatalf("sky provenance not preserved: %+v", valueStore.sky)
	}
	if result != (IngestTargetResult{TargetRevision: 42, BatchesFetched: 1, RawArtifacts: 1, NumericValues: 1, SkyConditions: 1}) {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestIngestTargetStopsBeforeArchiveWhenRawStoreFails(t *testing.T) {
	storeErr := errors.New("raw store failed")
	provider := &fakeNumericProvider{response: validNumericForecast()}
	rawStore := &fakeRawResponseStore{err: storeErr}
	valueStore := &fakeValueStore{}

	_, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, provider, rawStore, valueStore, fixedClock())
	if !errors.Is(err, storeErr) {
		t.Fatalf("expected raw store error, got %v", err)
	}
	if len(valueStore.values) != 0 || len(valueStore.sky) != 0 {
		t.Fatalf("expected no archive writes after raw store failure")
	}
}

func TestIngestTargetStopsAfterNumericStoreFailure(t *testing.T) {
	storeErr := errors.New("numeric store failed")
	valueStore := &fakeValueStore{valueErr: storeErr}

	_, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: validNumericForecast()}, &fakeRawResponseStore{}, valueStore, fixedClock())
	if !errors.Is(err, storeErr) {
		t.Fatalf("expected numeric store error, got %v", err)
	}
	if len(valueStore.values) != 0 || len(valueStore.sky) != 0 {
		t.Fatalf("expected no archive values after numeric store failure")
	}
}

func TestIngestTargetStopsAfterSkyConditionStoreFailure(t *testing.T) {
	storeErr := errors.New("sky condition store failed")
	valueStore := &fakeValueStore{skyCondErr: storeErr}
	response := validNumericForecast()
	response.SkyConditions = []SkyCondition{{
		Model:          response.Model,
		Grid:           response.Grid,
		ModelRun:       response.ModelRun,
		ValidInstant:   response.ModelRun.Add(time.Hour),
		Code:           "SUNNY",
		RequestedPoint: response.Values[0].RequestedPoint,
		EffectivePoint: response.Values[0].EffectivePoint,
		Provenance:     Provenance{SourceField: "sky_state", SourceVersion: "meteosix_v5"},
	}}

	_, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: response}, &fakeRawResponseStore{}, valueStore, fixedClock())
	if !errors.Is(err, storeErr) {
		t.Fatalf("expected sky condition store error, got %v", err)
	}
	if len(valueStore.values) != 1 || len(valueStore.sky) != 0 {
		t.Fatalf("expected numeric value before sky condition failure, got %d/%d", len(valueStore.values), len(valueStore.sky))
	}
}

func TestIngestTargetStopsArchiveAfterRawStoreCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	valueStore := &fakeValueStore{}
	rawStore := &fakeRawResponseStore{afterStore: cancel}

	_, err := IngestTarget(ctx, TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: validNumericForecast()}, rawStore, valueStore, fixedClock())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation after raw storage, got %v", err)
	}
	if len(valueStore.values) != 0 || len(valueStore.sky) != 0 {
		t.Fatalf("expected no archive writes after cancellation")
	}
}

func TestIngestTargetPropagatesCancellationToProvider(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	providerErr := context.Canceled
	provider := &fakeNumericProvider{err: providerErr}

	_, err := IngestTarget(ctx, TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, provider, &fakeRawResponseStore{}, &fakeValueStore{}, fixedClock())
	if !errors.Is(err, providerErr) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestReconcileCorrectionCountsChangedValue(t *testing.T) {
	valueStore := &fakeValueStore{correctedValue: true}

	result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: validNumericForecast()}, &fakeRawResponseStore{}, valueStore, fixedClock())
	if err != nil {
		t.Fatalf("ingest target: %v", err)
	}
	if result.Corrections != 1 {
		t.Fatalf("expected 1 correction for a changed value, got %d", result.Corrections)
	}
}

func TestReconcileCorrectionCountsChangedSkyCondition(t *testing.T) {
	valueStore := &fakeValueStore{correctedSky: true}
	response := validNumericForecast()
	response.SkyConditions = []SkyCondition{{
		Model:          response.Model,
		Grid:           response.Grid,
		ModelRun:       response.ModelRun,
		ValidInstant:   response.ModelRun.Add(time.Hour),
		Code:           "SUNNY",
		RequestedPoint: response.Values[0].RequestedPoint,
		EffectivePoint: response.Values[0].EffectivePoint,
		Provenance:     Provenance{SourceField: "sky_state", SourceVersion: "meteosix_v5"},
	}}

	result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: response}, &fakeRawResponseStore{}, valueStore, fixedClock())
	if err != nil {
		t.Fatalf("ingest target: %v", err)
	}
	if result.Corrections != 1 {
		t.Fatalf("expected 1 correction for a changed sky condition, got %d", result.Corrections)
	}
}

func TestReconcileCorrectionCountsZeroForNewAndUnchangedValues(t *testing.T) {
	valueStore := &fakeValueStore{}

	result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: validNumericForecast()}, &fakeRawResponseStore{}, valueStore, fixedClock())
	if err != nil {
		t.Fatalf("ingest target: %v", err)
	}
	if result.Corrections != 0 {
		t.Fatalf("expected 0 corrections for a first-time insert or unchanged replay, got %d", result.Corrections)
	}
}

func validNumericForecast() NumericForecast {
	modelRun := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)
	point := Point{Longitude: -8.5, Latitude: 43.2}
	return NumericForecast{
		Model:       "WRF",
		Grid:        "1km",
		ModelRun:    modelRun,
		RawResponse: []byte(`{"type":"FeatureCollection"}`),
		Values:      []NumericValue{{Model: "WRF", Grid: "1km", ModelRun: modelRun, ValidInstant: modelRun.Add(time.Hour), Variable: VariableAirTemperature, Unit: UnitDegreesCelsius, Value: 1, RequestedPoint: point, EffectivePoint: point, Provenance: Provenance{SourceField: "temperature", SourceVersion: "meteosix_v5"}}},
	}
}

func fixedClock() Clock {
	return func() time.Time { return time.Date(2026, 9, 21, 7, 30, 0, 0, time.UTC) }
}
