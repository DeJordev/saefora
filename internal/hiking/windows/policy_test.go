package windows

import (
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

func TestClassifyNumericObservation(t *testing.T) {
	tests := []struct {
		name     string
		classify func(float64) hiking.Category
		value    float64
		want     hiking.Category
	}{
		{"precipitation below 0.2", classifyPrecipitation, 0.19, hiking.CategoryFavorable},
		{"precipitation at 0.2", classifyPrecipitation, 0.2, hiking.CategoryMixed},
		{"precipitation above 0.2", classifyPrecipitation, 0.21, hiking.CategoryMixed},
		{"precipitation below 2", classifyPrecipitation, 1.99, hiking.CategoryMixed},
		{"precipitation at 2", classifyPrecipitation, 2, hiking.CategoryUnfavorable},
		{"precipitation above 2", classifyPrecipitation, 2.01, hiking.CategoryUnfavorable},
		{"wind below 20 after conversion", classifyWind, 19.9 / 3.6, hiking.CategoryFavorable},
		{"wind at 20 after conversion", classifyWind, 20 / 3.6, hiking.CategoryMixed},
		{"wind above 20 after conversion", classifyWind, 20.1 / 3.6, hiking.CategoryMixed},
		{"wind below 35 after conversion", classifyWind, 34.9 / 3.6, hiking.CategoryMixed},
		{"wind at 35 after conversion", classifyWind, 35 / 3.6, hiking.CategoryUnfavorable},
		{"wind above 35 after conversion", classifyWind, 35.1 / 3.6, hiking.CategoryUnfavorable},
		{"wind conversion rounds just below 20 up", classifyWind, 19.96 / 3.6, hiking.CategoryMixed},
		{"wind conversion rounds just below 35 up", classifyWind, 34.96 / 3.6, hiking.CategoryUnfavorable},
		{"temperature below 0", classifyTemperature, -0.1, hiking.CategoryUnfavorable},
		{"temperature at 0", classifyTemperature, 0, hiking.CategoryMixed},
		{"temperature above 0", classifyTemperature, 0.1, hiking.CategoryMixed},
		{"temperature below 5", classifyTemperature, 4.9, hiking.CategoryMixed},
		{"temperature at 5", classifyTemperature, 5, hiking.CategoryFavorable},
		{"temperature above 5", classifyTemperature, 5.1, hiking.CategoryFavorable},
		{"temperature below 25", classifyTemperature, 24.9, hiking.CategoryFavorable},
		{"temperature at 25", classifyTemperature, 25, hiking.CategoryMixed},
		{"temperature above 25", classifyTemperature, 25.1, hiking.CategoryMixed},
		{"temperature below 30", classifyTemperature, 29.9, hiking.CategoryMixed},
		{"temperature at 30", classifyTemperature, 30, hiking.CategoryUnfavorable},
		{"temperature above 30", classifyTemperature, 30.1, hiking.CategoryUnfavorable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.classify(test.value); got != test.want {
				t.Errorf("category = %q, want %q", got, test.want)
			}
		})
	}
}

func TestClassifyDaylight(t *testing.T) {
	day := time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)
	at := func(hour, minute int) time.Time {
		return day.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	}
	solar := hiking.SolarDay{Sunrise: at(8, 0), Sunset: at(18, 0)}
	tests := []struct {
		name       string
		start, end time.Time
		solar      hiking.SolarDay
		want       hiking.Category
	}{
		{"at sunrise", at(8, 0), at(9, 0), solar, hiking.CategoryFavorable},
		{"at sunset", at(17, 0), at(18, 0), solar, hiking.CategoryFavorable},
		{"one minute before sunrise", at(7, 59), at(8, 59), solar, hiking.CategoryMixed},
		{"one minute after sunset", at(17, 1), at(18, 1), solar, hiking.CategoryMixed},
		{"at sunrise margin", at(7, 30), at(8, 30), solar, hiking.CategoryMixed},
		{"one minute before sunrise margin", at(7, 29), at(8, 29), solar, hiking.CategoryUnfavorable},
		{"at sunset margin", at(17, 30), at(18, 30), solar, hiking.CategoryMixed},
		{"one minute after sunset margin", at(17, 31), at(18, 31), solar, hiking.CategoryUnfavorable},
		{"crosses UTC midnight", at(23, 0), day.Add(24 * time.Hour), hiking.SolarDay{Sunrise: day, Sunset: at(23, 59)}, hiking.CategoryUnfavorable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := classifyDaylight(test.start, test.end, test.solar); got != test.want {
				t.Errorf("category = %q, want %q", got, test.want)
			}
		})
	}
}

func TestHikingV1Identity(t *testing.T) {
	if PolicyVersion != "hiking-v1" {
		t.Errorf("PolicyVersion = %q, want hiking-v1", PolicyVersion)
	}
	if hiking.CategoryFavorable != "favorable" || hiking.CategoryMixed != "mixed" || hiking.CategoryUnfavorable != "unfavorable" {
		t.Error("category codes do not match the hiking-v1 contract")
	}
}
