package forecast

import (
	"errors"
	"math"
	"testing"
)

func TestValidatePointInput(t *testing.T) {
	tests := []struct {
		name    string
		point   Point
		wantErr bool
	}{
		{name: "valid Galicia point", point: Point{Latitude: 42.5, Longitude: -8.5}},
		{name: "inclusive lower bounds", point: Point{Latitude: -90, Longitude: -180}},
		{name: "inclusive upper bounds", point: Point{Latitude: 90, Longitude: 180}},
		{name: "latitude below range", point: Point{Latitude: -90.001, Longitude: 0}, wantErr: true},
		{name: "latitude above range", point: Point{Latitude: 90.001, Longitude: 0}, wantErr: true},
		{name: "longitude below range", point: Point{Latitude: 0, Longitude: -180.001}, wantErr: true},
		{name: "longitude above range", point: Point{Latitude: 0, Longitude: 180.001}, wantErr: true},
		{name: "NaN latitude", point: Point{Latitude: math.NaN(), Longitude: 0}, wantErr: true},
		{name: "NaN longitude", point: Point{Latitude: 0, Longitude: math.NaN()}, wantErr: true},
		{name: "positive infinite latitude", point: Point{Latitude: math.Inf(1), Longitude: 0}, wantErr: true},
		{name: "negative infinite latitude", point: Point{Latitude: math.Inf(-1), Longitude: 0}, wantErr: true},
		{name: "positive infinite longitude", point: Point{Latitude: 0, Longitude: math.Inf(1)}, wantErr: true},
		{name: "negative infinite longitude", point: Point{Latitude: 0, Longitude: math.Inf(-1)}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePointInput(tt.point)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidPoint) {
					t.Fatalf("ValidatePointInput() error = %v, want ErrInvalidPoint", err)
				}
				if err.Error() != ErrInvalidPoint.Error() {
					t.Fatalf("error disclosed validation details: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidatePointInput() error = %v", err)
			}
		})
	}
}
