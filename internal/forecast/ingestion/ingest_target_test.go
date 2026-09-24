package ingestion

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/operations"
)

type fakeNumericProvider struct {
	response   NumericForecast
	point      Point
	calls      int
	err        error
	afterFetch func()
}

func (p *fakeNumericProvider) FetchNumeric(_ context.Context, point Point) (NumericForecast, error) {
	p.calls++
	p.point = point
	if p.afterFetch != nil {
		p.afterFetch()
	}
	if p.err != nil {
		return NumericForecast{}, p.err
	}
	return p.response, nil
}

type fakeSolarProvider struct {
	days      []SolarDay
	absences  []SolarAbsence
	err       error
	calls     int
	gotPoint  Point
	gotStart  CivilDate
	gotEnd    CivilDate
	afterCall func()
}

func (p *fakeSolarProvider) FetchSolar(_ context.Context, point Point, startDate, endDate CivilDate) ([]SolarDay, []SolarAbsence, error) {
	p.calls++
	p.gotPoint = point
	p.gotStart = startDate
	p.gotEnd = endDate
	if p.afterCall != nil {
		p.afterCall()
	}
	if p.err != nil {
		return nil, nil, p.err
	}
	return p.days, p.absences, nil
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

type storedAbsence struct {
	model    string
	grid     string
	modelRun time.Time
	absence  NumericAbsence
}

type fakeValueStore struct {
	values          []NumericValue
	sky             []SkyCondition
	absences        []storedAbsence
	solarDays       []SolarDay
	solarAbsences   []SolarAbsence
	valueErr        error
	skyCondErr      error
	absenceErr      error
	solarDayErr     error
	solarAbsenceErr error
	correctedValue  bool
	correctedSky    bool
	afterValue      func()
	afterSolarDay   func()
}

func (s *fakeValueStore) StoreValue(_ context.Context, _ TargetRevisionID, value NumericValue) (bool, error) {
	if s.valueErr != nil {
		return false, s.valueErr
	}
	s.values = append(s.values, value)
	if s.afterValue != nil {
		s.afterValue()
	}
	return s.correctedValue, nil
}

func (s *fakeValueStore) StoreSkyCondition(_ context.Context, _ TargetRevisionID, condition SkyCondition) (bool, error) {
	if s.skyCondErr != nil {
		return false, s.skyCondErr
	}
	s.sky = append(s.sky, condition)
	return s.correctedSky, nil
}

func (s *fakeValueStore) StoreAbsence(_ context.Context, _ TargetRevisionID, model, grid string, modelRun time.Time, absence NumericAbsence) error {
	if s.absenceErr != nil {
		return s.absenceErr
	}
	s.absences = append(s.absences, storedAbsence{model: model, grid: grid, modelRun: modelRun, absence: absence})
	return nil
}

func (s *fakeValueStore) StoreSolarDay(_ context.Context, _ TargetRevisionID, day SolarDay) error {
	if s.solarDayErr != nil {
		return s.solarDayErr
	}
	s.solarDays = append(s.solarDays, day)
	if s.afterSolarDay != nil {
		s.afterSolarDay()
	}
	return nil
}

func (s *fakeValueStore) StoreSolarAbsence(_ context.Context, _ TargetRevisionID, absence SolarAbsence) error {
	if s.solarAbsenceErr != nil {
		return s.solarAbsenceErr
	}
	s.solarAbsences = append(s.solarAbsences, absence)
	return nil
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

	result, err := IngestTarget(context.Background(), target, provider, &fakeSolarProvider{}, rawStore, valueStore, func() time.Time { return retrievedAt })
	if err != nil {
		t.Fatalf("ingest target: %v", err)
	}

	if provider.calls != 1 || provider.point != requested {
		t.Fatalf("expected one provider call for %v, got %d for %v", requested, provider.calls, provider.point)
	}
	assertRawArtifact(t, rawStore, provider.response.RawResponse, modelRun, retrievedAt)
	assertArchivedPoints(t, valueStore, requested, effective)
	if result != (IngestTargetResult{TargetRevision: 42, Model: "WRF", Grid: "1km", ModelRun: modelRun, BatchesFetched: 1, RawArtifacts: 1, NumericValues: 1, SkyConditions: 1}) {
		t.Fatalf("unexpected result: %+v", result)
	}
}

// assertRawArtifact checks exactly one raw artifact holds raw verbatim with
// the WRF 1 km run at modelRun, retrieved at retrievedAt.
func assertRawArtifact(t *testing.T, rawStore *fakeRawResponseStore, raw []byte, modelRun, retrievedAt time.Time) {
	t.Helper()
	if len(rawStore.artifacts) != 1 || string(rawStore.artifacts[0].Response) != string(raw) {
		t.Fatalf("expected one exact raw artifact, got %+v", rawStore.artifacts)
	}
	artifact := rawStore.artifacts[0]
	if artifact.Model != "WRF" || artifact.Grid != "1km" || !artifact.ModelRun.Equal(modelRun) || !artifact.RetrievedAt.Equal(retrievedAt) {
		t.Fatalf("raw artifact lost run metadata: %+v", artifact)
	}
}

// assertArchivedPoints checks exactly one value and one sky condition were
// archived, each keeping its requested and effective points.
func assertArchivedPoints(t *testing.T, valueStore *fakeValueStore, requested, effective Point) {
	t.Helper()
	if len(valueStore.values) != 1 || valueStore.values[0].RequestedPoint != requested || valueStore.values[0].EffectivePoint != effective {
		t.Fatalf("numeric provenance not preserved: %+v", valueStore.values)
	}
	if len(valueStore.sky) != 1 || valueStore.sky[0].RequestedPoint != requested || valueStore.sky[0].EffectivePoint != effective {
		t.Fatalf("sky provenance not preserved: %+v", valueStore.sky)
	}
}

func TestIngestTargetStopsBeforeArchiveWhenRawStoreFails(t *testing.T) {
	storeErr := errors.New("raw store failed")
	provider := &fakeNumericProvider{response: validNumericForecast()}
	rawStore := &fakeRawResponseStore{err: storeErr}
	valueStore := &fakeValueStore{}

	_, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, provider, &fakeSolarProvider{}, rawStore, valueStore, fixedClock())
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

	_, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: validNumericForecast()}, &fakeSolarProvider{}, &fakeRawResponseStore{}, valueStore, fixedClock())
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

	_, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: response}, &fakeSolarProvider{}, &fakeRawResponseStore{}, valueStore, fixedClock())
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

	_, err := IngestTarget(ctx, TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: validNumericForecast()}, &fakeSolarProvider{}, rawStore, valueStore, fixedClock())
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

	_, err := IngestTarget(ctx, TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, provider, &fakeSolarProvider{}, &fakeRawResponseStore{}, &fakeValueStore{}, fixedClock())
	if !errors.Is(err, providerErr) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestReconcilePartialStoresEveryAbsenceCause(t *testing.T) {
	requested := Point{Longitude: -8.5, Latitude: 43.2}
	response := validNumericForecast()
	response.Absences = []NumericAbsence{
		{Cause: CauseSourceAbsent, SourceField: "wind", RequestedPoint: requested, ValidInstant: response.ModelRun.Add(2 * time.Hour)},
		{Cause: CauseNormalizationRejected, SourceField: "cloud_area_fraction", RequestedPoint: requested, ValidInstant: response.ModelRun.Add(3 * time.Hour), Detail: "invalid_unit"},
		{Cause: CauseUnprocessed, SourceField: "snow_level", RequestedPoint: requested, ValidInstant: response.ModelRun.Add(4 * time.Hour)},
	}
	valueStore := &fakeValueStore{}

	result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: requested}, &fakeNumericProvider{response: response}, &fakeSolarProvider{}, &fakeRawResponseStore{}, valueStore, fixedClock())
	if err != nil {
		t.Fatalf("ingest target: %v", err)
	}
	if result.Absences != 3 {
		t.Fatalf("expected 3 stored absences, got %d", result.Absences)
	}
	if result.Rejected != 1 {
		t.Fatalf("expected 1 normalization-rejected absence, got %d", result.Rejected)
	}
	if len(valueStore.absences) != 3 {
		t.Fatalf("expected 3 recorded absences, got %d", len(valueStore.absences))
	}
	assertStoredAbsenceCauses(t, valueStore.absences, response, CauseSourceAbsent, CauseNormalizationRejected, CauseUnprocessed)
	if len(valueStore.values) != 1 {
		t.Fatalf("expected the valid sibling value to still be stored, got %d", len(valueStore.values))
	}
}

// assertStoredAbsenceCauses checks every stored absence carries response's
// run identity and that each of causes was stored.
func assertStoredAbsenceCauses(t *testing.T, stored []storedAbsence, response NumericForecast, causes ...AbsenceCause) {
	t.Helper()
	seenCauses := map[AbsenceCause]bool{}
	for _, absence := range stored {
		if absence.model != response.Model || absence.grid != response.Grid || !absence.modelRun.Equal(response.ModelRun) {
			t.Fatalf("expected absence to carry the response's run identity, got %+v", absence)
		}
		seenCauses[absence.absence.Cause] = true
	}
	for _, cause := range causes {
		if !seenCauses[cause] {
			t.Fatalf("expected cause %q to be stored, got %+v", cause, stored)
		}
	}
}

func TestReconcilePartialAcceptsAWhollyAbsentResponse(t *testing.T) {
	requested := Point{Longitude: -8.5, Latitude: 43.2}
	response := NumericForecast{
		Model:       "WRF",
		Grid:        "1km",
		RawResponse: []byte(`{"type":"FeatureCollection"}`),
		Absences:    []NumericAbsence{{Cause: CauseTargetError, RequestedPoint: requested, Detail: "TARGET_ERROR"}},
	}
	valueStore := &fakeValueStore{}

	result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: requested}, &fakeNumericProvider{response: response}, &fakeSolarProvider{}, &fakeRawResponseStore{}, valueStore, fixedClock())
	if err != nil {
		t.Fatalf("expected a wholly-absent response to succeed, got %v", err)
	}
	if result.Absences != 1 || result.NumericValues != 0 || result.SkyConditions != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(valueStore.absences) != 1 || !valueStore.absences[0].modelRun.IsZero() {
		t.Fatalf("expected one absence with a zero (unknown) model run, got %+v", valueStore.absences)
	}
}

func TestReconcilePartialRejectsAbsenceWithWrongRequestedPoint(t *testing.T) {
	response := validNumericForecast()
	response.Absences = []NumericAbsence{{
		Cause:          CauseSourceAbsent,
		SourceField:    "wind",
		RequestedPoint: Point{Longitude: -9.9, Latitude: 40.1},
		ValidInstant:   response.ModelRun.Add(time.Hour),
	}}

	_, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: response}, &fakeSolarProvider{}, &fakeRawResponseStore{}, &fakeValueStore{}, fixedClock())
	if err == nil {
		t.Fatal("expected an inconsistent absence requested point to be rejected")
	}
}

func TestReconcilePartialStopsAfterAbsenceStoreFailure(t *testing.T) {
	storeErr := errors.New("absence store failed")
	response := validNumericForecast()
	response.Absences = []NumericAbsence{{Cause: CauseSourceAbsent, SourceField: "wind", RequestedPoint: response.Values[0].RequestedPoint, ValidInstant: response.ModelRun.Add(time.Hour)}}
	valueStore := &fakeValueStore{absenceErr: storeErr}

	_, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: response}, &fakeSolarProvider{}, &fakeRawResponseStore{}, valueStore, fixedClock())
	if !errors.Is(err, storeErr) {
		t.Fatalf("expected absence store error, got %v", err)
	}
	if len(valueStore.values) != 1 {
		t.Fatalf("expected the numeric value to be stored before the absence failure, got %d", len(valueStore.values))
	}
}

func TestReconcileCorrectionCountsChangedValue(t *testing.T) {
	valueStore := &fakeValueStore{correctedValue: true}

	result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: validNumericForecast()}, &fakeSolarProvider{}, &fakeRawResponseStore{}, valueStore, fixedClock())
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

	result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: response}, &fakeSolarProvider{}, &fakeRawResponseStore{}, valueStore, fixedClock())
	if err != nil {
		t.Fatalf("ingest target: %v", err)
	}
	if result.Corrections != 1 {
		t.Fatalf("expected 1 correction for a changed sky condition, got %d", result.Corrections)
	}
}

func TestReconcileCorrectionCountsZeroForNewAndUnchangedValues(t *testing.T) {
	valueStore := &fakeValueStore{}

	result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: validNumericForecast()}, &fakeSolarProvider{}, &fakeRawResponseStore{}, valueStore, fixedClock())
	if err != nil {
		t.Fatalf("ingest target: %v", err)
	}
	if result.Corrections != 0 {
		t.Fatalf("expected 0 corrections for a first-time insert or unchanged replay, got %d", result.Corrections)
	}
}

func TestSolarCoverageRangeDerivesMinMaxDate(t *testing.T) {
	point := Point{Longitude: -8.5, Latitude: 43.2}
	day1 := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)
	day3 := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)

	tests := map[string]struct {
		response  NumericForecast
		wantStart CivilDate
		wantEnd   CivilDate
		wantOK    bool
	}{
		"single value instant": {
			response:  NumericForecast{Values: []NumericValue{{ValidInstant: day2.Add(6 * time.Hour)}}},
			wantStart: CivilDate{Year: 2026, Month: 9, Day: 21},
			wantEnd:   CivilDate{Year: 2026, Month: 9, Day: 21},
			wantOK:    true,
		},
		"values and sky conditions span multiple days": {
			response: NumericForecast{
				Values:        []NumericValue{{ValidInstant: day2.Add(6 * time.Hour)}, {ValidInstant: day1.Add(3 * time.Hour)}},
				SkyConditions: []SkyCondition{{ValidInstant: day3.Add(9 * time.Hour)}},
			},
			wantStart: CivilDate{Year: 2026, Month: 9, Day: 20},
			wantEnd:   CivilDate{Year: 2026, Month: 9, Day: 22},
			wantOK:    true,
		},
		"absence with a real instant extends coverage": {
			response: NumericForecast{
				Values:   []NumericValue{{ValidInstant: day2.Add(6 * time.Hour)}},
				Absences: []NumericAbsence{{Cause: CauseSourceAbsent, RequestedPoint: point, ValidInstant: day3.Add(1 * time.Hour)}},
			},
			wantStart: CivilDate{Year: 2026, Month: 9, Day: 21},
			wantEnd:   CivilDate{Year: 2026, Month: 9, Day: 22},
			wantOK:    true,
		},
		"wholly unconfirmed response has no coverage": {
			response: NumericForecast{
				Absences: []NumericAbsence{{Cause: CauseTargetError, RequestedPoint: point}},
			},
			wantOK: false,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			start, end, ok := forecast.SolarCoverageRange(tc.response)
			if ok != tc.wantOK {
				t.Fatalf("expected ok=%v, got %v (start=%+v end=%+v)", tc.wantOK, ok, start, end)
			}
			if !ok {
				return
			}
			if start != tc.wantStart || end != tc.wantEnd {
				t.Fatalf("expected range [%+v, %+v], got [%+v, %+v]", tc.wantStart, tc.wantEnd, start, end)
			}
		})
	}
}

func TestIngestTargetRequestsSolarForConfirmedCoverage(t *testing.T) {
	requested := Point{Longitude: -8.5, Latitude: 43.2}
	response := validNumericForecast()
	wantStart, wantEnd, ok := forecast.SolarCoverageRange(response)
	if !ok {
		t.Fatal("expected the fixture response to confirm a coverage range")
	}
	day := SolarDay{Point: requested, Date: wantStart, Provenance: Provenance{SourceField: "solar", SourceVersion: "v1"}}
	absence := SolarAbsence{Cause: CauseSourceAbsent, Point: requested, Date: wantEnd}
	solarProvider := &fakeSolarProvider{days: []SolarDay{day}, absences: []SolarAbsence{absence}}
	valueStore := &fakeValueStore{}

	result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: requested}, &fakeNumericProvider{response: response}, solarProvider, &fakeRawResponseStore{}, valueStore, fixedClock())
	if err != nil {
		t.Fatalf("ingest target: %v", err)
	}
	if solarProvider.calls != 1 || solarProvider.gotPoint != requested || solarProvider.gotStart != wantStart || solarProvider.gotEnd != wantEnd {
		t.Fatalf("expected one FetchSolar call for %v [%+v, %+v], got %d calls for %v [%+v, %+v]",
			requested, wantStart, wantEnd, solarProvider.calls, solarProvider.gotPoint, solarProvider.gotStart, solarProvider.gotEnd)
	}
	if len(valueStore.solarDays) != 1 || len(valueStore.solarAbsences) != 1 {
		t.Fatalf("expected the returned day/absence to be stored, got %d/%d", len(valueStore.solarDays), len(valueStore.solarAbsences))
	}
	if result.Solar != (SolarIngestOutcome{Days: 1, Absences: 1}) {
		t.Fatalf("unexpected solar outcome: %+v", result.Solar)
	}
}

func TestIngestTargetRejectsSolarPointMismatch(t *testing.T) {
	requested := Point{Longitude: -8.5, Latitude: 43.2}
	mismatched := Point{Longitude: -8.6, Latitude: 43.3}
	response := validNumericForecast()
	start, _, ok := forecast.SolarCoverageRange(response)
	if !ok {
		t.Fatal("expected the fixture response to confirm a coverage range")
	}

	tests := map[string]struct {
		days     []SolarDay
		absences []SolarAbsence
	}{
		"day": {
			days: []SolarDay{{Point: mismatched, Date: start}},
		},
		"absence": {
			absences: []SolarAbsence{{Cause: CauseSourceAbsent, Point: mismatched, Date: start}},
		},
	}

	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			valueStore := &fakeValueStore{}
			solarProvider := &fakeSolarProvider{days: testCase.days, absences: testCase.absences}

			result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: requested}, &fakeNumericProvider{response: response}, solarProvider, &fakeRawResponseStore{}, valueStore, fixedClock())
			if err != nil {
				t.Fatalf("expected the atmospheric pass to still succeed, got %v", err)
			}
			if result.Solar.Err == nil {
				t.Fatal("expected a mismatched solar point to be rejected")
			}
			if len(valueStore.solarDays) != 0 || len(valueStore.solarAbsences) != 0 {
				t.Fatalf("expected no solar writes for a mismatched point, got %d/%d", len(valueStore.solarDays), len(valueStore.solarAbsences))
			}
		})
	}
}

func TestIngestTargetSkipsSolarWhenNoDateConfirmed(t *testing.T) {
	requested := Point{Longitude: -8.5, Latitude: 43.2}
	response := NumericForecast{
		Model:       "WRF",
		Grid:        "1km",
		RawResponse: []byte(`{"type":"FeatureCollection"}`),
		Absences:    []NumericAbsence{{Cause: CauseTargetError, RequestedPoint: requested, Detail: "TARGET_ERROR"}},
	}
	solarProvider := &fakeSolarProvider{}

	result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: requested}, &fakeNumericProvider{response: response}, solarProvider, &fakeRawResponseStore{}, &fakeValueStore{}, fixedClock())
	if err != nil {
		t.Fatalf("ingest target: %v", err)
	}
	if solarProvider.calls != 0 {
		t.Fatalf("expected no FetchSolar call for a wholly-unconfirmed response, got %d", solarProvider.calls)
	}
	if result.Solar != (SolarIngestOutcome{}) {
		t.Fatalf("expected a zero-value solar outcome, got %+v", result.Solar)
	}
}

func TestIngestTargetKeepsAtmosphericResultOnSolarFetchFailure(t *testing.T) {
	solarErr := errors.New("solar fetch failed")
	solarProvider := &fakeSolarProvider{err: solarErr}
	valueStore := &fakeValueStore{}

	result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, &fakeNumericProvider{response: validNumericForecast()}, solarProvider, &fakeRawResponseStore{}, valueStore, fixedClock())
	if err != nil {
		t.Fatalf("expected the atmospheric pass to still succeed, got %v", err)
	}
	if result.NumericValues != 1 {
		t.Fatalf("expected the atmospheric result to be unaffected, got %+v", result)
	}
	if !errors.Is(result.Solar.Err, solarErr) {
		t.Fatalf("expected the solar fetch failure to be recorded explicitly, got %+v", result.Solar)
	}
}

func TestIngestTargetKeepsAtmosphericResultOnSolarStoreFailure(t *testing.T) {
	requested := Point{Longitude: -8.5, Latitude: 43.2}
	response := validNumericForecast()
	start, _, _ := forecast.SolarCoverageRange(response)
	storeErr := errors.New("solar store failed")
	solarProvider := &fakeSolarProvider{days: []SolarDay{{Point: requested, Date: start}}}
	valueStore := &fakeValueStore{solarDayErr: storeErr}

	result, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: requested}, &fakeNumericProvider{response: response}, solarProvider, &fakeRawResponseStore{}, valueStore, fixedClock())
	if err != nil {
		t.Fatalf("expected the atmospheric pass to still succeed, got %v", err)
	}
	if result.NumericValues != 1 {
		t.Fatalf("expected the atmospheric result to be unaffected, got %+v", result)
	}
	if !errors.Is(result.Solar.Err, storeErr) {
		t.Fatalf("expected the solar store failure to be recorded explicitly, got %+v", result.Solar)
	}
}

func TestIngestTargetStopsSolarStorageAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	requested := Point{Longitude: -8.5, Latitude: 43.2}
	response := validNumericForecast()
	start, _, _ := forecast.SolarCoverageRange(response)
	solarProvider := &fakeSolarProvider{
		days:      []SolarDay{{Point: requested, Date: start}},
		afterCall: cancel,
	}
	valueStore := &fakeValueStore{}

	_, err := IngestTarget(ctx, TargetReference{Revision: 7, Point: requested}, &fakeNumericProvider{response: response}, solarProvider, &fakeRawResponseStore{}, valueStore, fixedClock())
	if err != nil {
		t.Fatalf("expected the atmospheric pass to still succeed, got %v", err)
	}
	if len(valueStore.solarDays) != 0 {
		t.Fatalf("expected no solar day store call after cancellation, got %+v", valueStore.solarDays)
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

// TestIngestTargetMarksOnlyStoreFailuresAsPersistence proves store failures
// carry operations.ErrPersistence so the pass records a persistence category,
// while provider failures stay unmarked.
func TestIngestTargetMarksOnlyStoreFailuresAsPersistence(t *testing.T) {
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
	response.Absences = []NumericAbsence{{Cause: CauseSourceAbsent, SourceField: "wind", RequestedPoint: response.Values[0].RequestedPoint, ValidInstant: response.ModelRun.Add(time.Hour)}}
	storeErr := errors.New("store failed")

	cases := []struct {
		name        string
		provider    *fakeNumericProvider
		rawStore    *fakeRawResponseStore
		valueStore  *fakeValueStore
		persistence bool
	}{
		{"raw response", &fakeNumericProvider{response: response}, &fakeRawResponseStore{err: storeErr}, &fakeValueStore{}, true},
		{"numeric value", &fakeNumericProvider{response: response}, &fakeRawResponseStore{}, &fakeValueStore{valueErr: storeErr}, true},
		{"sky condition", &fakeNumericProvider{response: response}, &fakeRawResponseStore{}, &fakeValueStore{skyCondErr: storeErr}, true},
		{"absence", &fakeNumericProvider{response: response}, &fakeRawResponseStore{}, &fakeValueStore{absenceErr: storeErr}, true},
		{"provider", &fakeNumericProvider{err: errors.New("provider failed")}, &fakeRawResponseStore{}, &fakeValueStore{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := IngestTarget(context.Background(), TargetReference{Revision: 7, Point: Point{Longitude: -8.5, Latitude: 43.2}}, tc.provider, &fakeSolarProvider{}, tc.rawStore, tc.valueStore, fixedClock())
			if err == nil {
				t.Fatal("expected an ingestion error")
			}
			if errors.Is(err, operations.ErrPersistence) != tc.persistence {
				t.Fatalf("persistence marker = %v, want %v (err=%v)", errors.Is(err, operations.ErrPersistence), tc.persistence, err)
			}
			if tc.persistence && !errors.Is(err, storeErr) {
				t.Fatalf("expected the store cause to remain wrapped, got %v", err)
			}
		})
	}
}
