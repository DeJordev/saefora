package postgres_test

import (
	"bytes"
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
)

func TestLineStringToWKB_And_WKBToLineString(t *testing.T) {
	coords := []routecatalog.Coordinate{
		{Latitude: 42.8805, Longitude: -8.5456},
		{Latitude: 42.8810, Longitude: -8.5460},
		{Latitude: 42.8815, Longitude: -8.5465},
		{Latitude: 42.8805, Longitude: -8.5456}, // loop closing point
	}

	wkb := postgres.CoordinatesToWKB(coords)
	if len(wkb) != 9+16*len(coords) {
		t.Fatalf("unexpected wkb length: got %d, want %d", len(wkb), 9+16*len(coords))
	}

	decoded, err := postgres.WKBToCoordinates(wkb)
	if err != nil {
		t.Fatalf("unexpected decoding error: %v", err)
	}

	if len(decoded) != len(coords) {
		t.Fatalf("got %d coordinates, want %d", len(decoded), len(coords))
	}

	for i := range coords {
		if decoded[i].Latitude != coords[i].Latitude || decoded[i].Longitude != coords[i].Longitude {
			t.Errorf("point %d mismatch: got %+v, want %+v", i, decoded[i], coords[i])
		}
	}
}

func TestWKBToCoordinates_Invalid(t *testing.T) {
	cases := []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"too short header", []byte{1, 2, 0, 0}},
		{"invalid byte order", []byte{3, 2, 0, 0, 0, 1, 0, 0, 0}},
		{"unsupported geometry type", []byte{1, 1, 0, 0, 0, 1, 0, 0, 0}}, // Point instead of LineString
		{"truncated points data", []byte{1, 2, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := postgres.WKBToCoordinates(tc.data)
			if err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestCoordinatesToWKB_Empty(t *testing.T) {
	wkb := postgres.CoordinatesToWKB(nil)
	if !bytes.Equal(wkb, nil) {
		t.Errorf("expected nil for empty coordinates, got %v", wkb)
	}
}
