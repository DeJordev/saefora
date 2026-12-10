// Package observationhistory defines observations archived by station and date.
package observationhistory

import (
	"errors"
	"time"
)

// Station identifies a MeteoGalicia station and its published site. Archived
// is read from the archive, never from the provider, and is nil when the
// station holds no original or interpolated value.
type Station struct {
	ID        int32      `json:"idEstacion"`
	Name      string     `json:"estacion"`
	Latitude  *float64   `json:"lat"`
	Longitude *float64   `json:"lon"`
	Altitude  *float64   `json:"altitude"`
	Archived  *DateRange `json:"-"`
}

// DateRange bounds archived dates; dates inside it can still lack values.
type DateRange struct {
	First time.Time
	Last  time.Time
}

// Measurement is one daily parameter with its original unit and quality code.
type Measurement struct {
	StationID int32
	Day       time.Time
	Parameter string
	Unit      string
	Quality   int16
	Value     *float64
}

// ErrUnknownStation identifies a station absent from the archived inventory.
var ErrUnknownStation = errors.New("unknown observation station")

// ErrDateNotArchived identifies a date after the station's last fully fetched
// day, whose absence of records would otherwise be indistinguishable from an
// empty provider day.
var ErrDateNotArchived = errors.New("observation date not archived")

// ErrDayWithoutRecords identifies an archived date holding no daily
// measurement for the station; its hourly detail is never retrieved.
var ErrDayWithoutRecords = errors.New("observation day without daily records")

// Day contains the recorded parameters of one station on the provider's date.
type Day struct {
	StationID    int32
	StationName  string
	Date         time.Time
	Measurements []Measurement
	Coverage     []Coverage
}

// Coverage summarizes the recorded values of one parameter; its date range can have gaps.
type Coverage struct {
	Parameter string
	First     time.Time
	Last      time.Time
	Days      int
}

// HourlyMeasurement preserves a published UTC instant and its parameter quality.
type HourlyMeasurement struct {
	Instant   time.Time
	Parameter string
	Unit      string
	Quality   int16
	Value     *float64
}
