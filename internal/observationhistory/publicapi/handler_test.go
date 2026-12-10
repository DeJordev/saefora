package publicapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
	history "github.com/DeJordev/saefora/internal/observationhistory"
	types "github.com/oapi-codegen/runtime/types"
)

type reader struct{ err error }

func (reader) Stations(context.Context) ([]history.Station, error) { return nil, nil }
func (r reader) Day(_ context.Context, id int32, date time.Time) (history.Day, error) {
	return history.Day{StationID: id, Date: date, StationName: "Santiago-EOAS"}, r.err
}
func (r reader) Comparisons(context.Context, int32, time.Time) ([]history.ComparisonSeries, error) {
	return nil, r.err
}

type inventoryReader struct {
	reader
	stations []history.Station
}

func (r inventoryReader) Stations(context.Context) ([]history.Station, error) {
	return r.stations, nil
}

func TestStationInventoryIncludesPositionAndAvailableAltitude(t *testing.T) {
	lat, lon, seaLevel := 42.88, -8.55, 0.0
	handler := New(inventoryReader{stations: []history.Station{
		{ID: 1, Name: "Coast", Latitude: &lat, Longitude: &lon, Altitude: &seaLevel},
		{ID: 2, Name: "Inland", Latitude: &lat, Longitude: &lon},
	}})
	result, err := handler.ListObservationStations(t.Context(), api.ListObservationStationsRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	if err := result.VisitListObservationStationsResponse(w); err != nil {
		t.Fatal(err)
	}
	var stations []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &stations); err != nil || len(stations) != 2 {
		t.Fatalf("invalid inventory: %s (%v)", w.Body, err)
	}
	if stations[0]["latitude"] != lat || stations[0]["longitude"] != lon || stations[0]["altitudeMeters"] != seaLevel {
		t.Fatalf("missing public position or sea-level altitude: %v", stations[0])
	}
	if _, ok := stations[1]["altitudeMeters"]; ok {
		t.Fatalf("unknown altitude must be omitted: %v", stations[1])
	}
}

func TestStationInventoryPublishesArchivedRangeOnlyWhenPresent(t *testing.T) {
	lat, lon := 42.88, -8.55
	first := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	handler := New(inventoryReader{stations: []history.Station{
		{ID: 1, Name: "Archived", Latitude: &lat, Longitude: &lon, Archived: &history.DateRange{First: first, Last: last}},
		{ID: 2, Name: "Empty", Latitude: &lat, Longitude: &lon},
	}})
	result, err := handler.ListObservationStations(t.Context(), api.ListObservationStationsRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	if err := result.VisitListObservationStationsResponse(w); err != nil {
		t.Fatal(err)
	}
	var stations []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &stations); err != nil || len(stations) != 2 {
		t.Fatalf("invalid inventory: %s (%v)", w.Body, err)
	}
	if stations[0]["firstDate"] != "2019-03-01" || stations[0]["lastDate"] != "2026-12-09" {
		t.Fatalf("archived range not published as dates: %v", stations[0])
	}
	for _, field := range []string{"firstDate", "lastDate"} {
		if _, ok := stations[1][field]; ok {
			t.Fatalf("station without archive must omit %s: %v", field, stations[1])
		}
	}
}

func TestStationDayDistinguishesEmptyInvalidAndReadFailure(t *testing.T) {
	request := api.GetObservationDayRequestObject{StationId: 10124, Date: types.Date{Time: time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)}}
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{"empty", nil, 200},
		{"unknown", history.ErrUnknownStation, 400},
		{"not archived", history.ErrDateNotArchived, 400},
		{"read failure", errors.New("database unavailable"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := New(reader{tc.err}).GetObservationDay(context.Background(), request)
			if tc.status == 0 {
				if !errors.Is(err, tc.err) {
					t.Fatalf("got %v, want %v", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			if err := result.VisitGetObservationDayResponse(w); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status {
				t.Fatalf("status %d, want %d", w.Code, tc.status)
			}
			if result, ok := result.(api.GetObservationDay200JSONResponse); ok && result.Measurements == nil {
				t.Fatal("empty day should have an empty array")
			}
		})
	}
}
