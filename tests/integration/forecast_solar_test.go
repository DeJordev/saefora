//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

func archiveSolarDay(point forecast.Point, date forecast.CivilDate) forecast.SolarDay {
	base := time.Date(date.Year, date.Month, date.Day, 0, 0, 0, 0, time.UTC)
	return forecast.SolarDay{
		Point:      point,
		Date:       date,
		Sunrise:    base.Add(6*time.Hour + 30*time.Minute),
		SolarNoon:  base.Add(12 * time.Hour),
		Sunset:     base.Add(18*time.Hour + 30*time.Minute),
		Duration:   12 * time.Hour,
		Provenance: forecast.Provenance{SourceField: "solar", SourceVersion: "v1"},
	}
}

func TestForecastSolarArchiveRoundTripsDay(t *testing.T) {
	store, queries, registry, pool := archiveStores(t)
	point := forecast.Point{Latitude: 44.01, Longitude: -7.11}
	revision := archiveTargetRevision(t, registry, pool, "round-trip-solar-day", point)
	date := forecast.CivilDate{Year: 2026, Month: 9, Day: 21}
	want := archiveSolarDay(point, date)
	ctx := context.Background()

	if err := store.StoreSolarDay(ctx, revision, want); err != nil {
		t.Fatalf("store solar day: %v", err)
	}

	rows, err := queries.ListForecastSolarDaysForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list solar days: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected exactly 1 row, got %d", len(rows))
	}
	got := rows[0]
	if !got.CivilDate.Time.Equal(time.Date(date.Year, date.Month, date.Day, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected civil date %v, got %v", date, got.CivilDate.Time)
	}
	if !got.Sunrise.Time.Equal(want.Sunrise) || !got.SolarNoon.Time.Equal(want.SolarNoon) || !got.Sunset.Time.Equal(want.Sunset) {
		t.Fatalf("expected sunrise/noon/sunset %v/%v/%v, got %v/%v/%v", want.Sunrise, want.SolarNoon, want.Sunset, got.Sunrise.Time, got.SolarNoon.Time, got.Sunset.Time)
	}
	if time.Duration(got.DurationSeconds)*time.Second != want.Duration {
		t.Fatalf("expected duration %v, got %ds", want.Duration, got.DurationSeconds)
	}
	assertProvenance(t, want.Provenance, got.SourceField, got.SourceVersion)
}

func TestForecastSolarArchiveReplayingIdenticalDayChangesNoRow(t *testing.T) {
	store, queries, registry, pool := archiveStores(t)
	point := forecast.Point{Latitude: 44.02, Longitude: -7.12}
	revision := archiveTargetRevision(t, registry, pool, "replay-identical-solar-day", point)
	day := archiveSolarDay(point, forecast.CivilDate{Year: 2026, Month: 9, Day: 21})
	ctx := context.Background()

	if err := store.StoreSolarDay(ctx, revision, day); err != nil {
		t.Fatalf("first store: %v", err)
	}
	first, err := queries.ListForecastSolarDaysForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list after first store: %v", err)
	}
	if len(first) != 1 {
		t.Fatalf("expected exactly 1 row after first store, got %d", len(first))
	}

	if err := store.StoreSolarDay(ctx, revision, day); err != nil {
		t.Fatalf("second (replay) store: %v", err)
	}
	second, err := queries.ListForecastSolarDaysForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list after replay: %v", err)
	}
	if len(second) != 1 || second[0].ID != first[0].ID {
		t.Fatalf("expected the same single row after an identical replay, got %+v then %+v", first, second)
	}
}

func TestForecastSolarArchiveLatestDayWins(t *testing.T) {
	store, queries, registry, pool := archiveStores(t)
	point := forecast.Point{Latitude: 44.03, Longitude: -7.13}
	revision := archiveTargetRevision(t, registry, pool, "latest-solar-day-wins", point)
	date := forecast.CivilDate{Year: 2026, Month: 9, Day: 21}
	ctx := context.Background()

	original := archiveSolarDay(point, date)
	if err := store.StoreSolarDay(ctx, revision, original); err != nil {
		t.Fatalf("store original day: %v", err)
	}
	corrected := original
	corrected.Duration = 11 * time.Hour
	if err := store.StoreSolarDay(ctx, revision, corrected); err != nil {
		t.Fatalf("store corrected day: %v", err)
	}

	rows, err := queries.ListForecastSolarDaysForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list solar days: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected exactly 1 row after a correction, got %d", len(rows))
	}
	if time.Duration(rows[0].DurationSeconds)*time.Second != corrected.Duration {
		t.Fatalf("expected the corrected duration %v to win, got %ds", corrected.Duration, rows[0].DurationSeconds)
	}
}

func TestForecastSolarArchiveKeepsDistinctTargetRevisionsSeparate(t *testing.T) {
	store, queries, registry, pool := archiveStores(t)
	pointA := forecast.Point{Latitude: 44.04, Longitude: -7.14}
	pointB := forecast.Point{Latitude: 44.05, Longitude: -7.15}
	revisionA := archiveTargetRevision(t, registry, pool, "distinct-solar-a", pointA)
	revisionB := archiveTargetRevision(t, registry, pool, "distinct-solar-b", pointB)
	date := forecast.CivilDate{Year: 2026, Month: 9, Day: 21}
	ctx := context.Background()

	if err := store.StoreSolarDay(ctx, revisionA, archiveSolarDay(pointA, date)); err != nil {
		t.Fatalf("store day for revision A: %v", err)
	}
	if err := store.StoreSolarDay(ctx, revisionB, archiveSolarDay(pointB, date)); err != nil {
		t.Fatalf("store day for revision B: %v", err)
	}

	rowsA, err := queries.ListForecastSolarDaysForTargetRevision(ctx, int64(revisionA))
	if err != nil {
		t.Fatalf("list revision A: %v", err)
	}
	rowsB, err := queries.ListForecastSolarDaysForTargetRevision(ctx, int64(revisionB))
	if err != nil {
		t.Fatalf("list revision B: %v", err)
	}
	if len(rowsA) != 1 || len(rowsB) != 1 {
		t.Fatalf("expected exactly 1 row per target revision, got %d and %d", len(rowsA), len(rowsB))
	}
}

func TestForecastSolarArchiveRoundTripsAbsence(t *testing.T) {
	store, queries, registry, pool := archiveStores(t)
	point := forecast.Point{Latitude: 44.06, Longitude: -7.16}
	revision := archiveTargetRevision(t, registry, pool, "round-trip-solar-absence", point)
	want := forecast.SolarAbsence{
		Cause:  forecast.CauseSourceAbsent,
		Point:  point,
		Date:   forecast.CivilDate{Year: 2026, Month: 9, Day: 21},
		Detail: "",
	}
	ctx := context.Background()

	if err := store.StoreSolarAbsence(ctx, revision, want); err != nil {
		t.Fatalf("store solar absence: %v", err)
	}

	rows, err := queries.ListForecastSolarAbsencesForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list solar absences: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected exactly 1 row, got %d", len(rows))
	}
	got := rows[0]
	if !got.CivilDate.Time.Equal(time.Date(want.Date.Year, want.Date.Month, want.Date.Day, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected civil date %v, got %v", want.Date, got.CivilDate.Time)
	}
	if got.Cause != string(want.Cause) || got.Detail != want.Detail {
		t.Fatalf("expected cause/detail %s/%s, got %s/%s", want.Cause, want.Detail, got.Cause, got.Detail)
	}
}

func TestForecastSolarArchiveStoresTargetErrorWithZeroCivilDateSentinel(t *testing.T) {
	store, queries, registry, pool := archiveStores(t)
	point := forecast.Point{Latitude: 44.07, Longitude: -7.17}
	revision := archiveTargetRevision(t, registry, pool, "solar-target-error-sentinel", point)
	want := forecast.SolarAbsence{Cause: forecast.CauseTargetError, Point: point, Detail: "TARGET_ERROR"}
	ctx := context.Background()

	if err := store.StoreSolarAbsence(ctx, revision, want); err != nil {
		t.Fatalf("store solar absence: %v", err)
	}

	rows, err := queries.ListForecastSolarAbsencesForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list solar absences: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected exactly 1 row, got %d", len(rows))
	}
	if !rows[0].CivilDate.Time.Equal(time.Time{}) {
		t.Fatalf("expected the zero-date sentinel '0001-01-01', got %v", rows[0].CivilDate.Time)
	}
}
