package routesourcing

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing/derive"
	xuntaapi "github.com/DeJordev/saefora/internal/routesourcing/xunta"
)

// XuntaSource provides one admitted dataset with its verified provenance.
type XuntaSource interface {
	Fetch(ctx context.Context, dataset string) (xuntaapi.Dataset, error)
}

// XuntaCapture inventories one Xunta dataset. Inventory identifies the catalog
// revision affected when the dataset's verified inventory proves a known stage
// absent. Now stamps the extraction instant.
type XuntaCapture struct {
	Dataset   XuntaSource
	Elevation ElevationSource
	Inventory Inventory
	Now       func() time.Time
}

// Capture preserves all identified stage identities, including invalid
// tracks, and derives a record for every stage the adapter verified. Only a
// dataset whose portal inventory matches its KMZ is complete and can yield
// evidence of absence.
func (c XuntaCapture) Capture(ctx context.Context, code string) Capture {
	scope := Scope{Provider: syncedroute.ProviderXunta, Dataset: code}
	dataset, err := c.Dataset.Fetch(ctx, code)
	if err != nil {
		return Capture{Scope: scope, Err: fmt.Errorf("fetch Xunta %s: %w", code, err)}
	}
	if err := ctx.Err(); err != nil {
		return Capture{Scope: scope, Err: err}
	}
	capture := Capture{Scope: scope, Complete: dataset.InventoryVerified, Records: make([]CapturedRecord, 0, len(dataset.Stages))}
	for _, stage := range dataset.Stages {
		if err := ctx.Err(); err != nil {
			return Capture{Scope: scope, Err: err}
		}
		capture.Records = append(capture.Records, c.captureStage(ctx, stage, dataset))
	}
	for _, id := range dataset.Absent {
		proof, err := c.absence(ctx, id)
		capture.Withdrawals = append(capture.Withdrawals, proof...)
		capture.Err = errors.Join(capture.Err, err)
	}
	if err := ctx.Err(); err != nil {
		return Capture{Scope: scope, Err: err}
	}
	return capture
}

func (c XuntaCapture) captureStage(ctx context.Context, stage xuntaapi.Stage, dataset xuntaapi.Dataset) CapturedRecord {
	entry := CapturedRecord{Record: syncedroute.Record{Identity: stage.Identity}, Omission: stage.Err}
	if stage.Err != nil {
		return entry
	}
	for _, gap := range stage.JoinsMeters {
		entry.Notes = append(entry.Notes, fmt.Sprintf("joined consecutive segments (%.2f m)", gap))
	}
	record, err := c.deriveStage(ctx, stage, dataset, c.Now())
	switch {
	case expectedDerivationOmission(err):
		entry.Omission = err
	case err != nil:
		entry.Err = fmt.Errorf("derive %s: %w", stage.Identity, err)
	default:
		entry.Record = record
	}
	return entry
}

func (c XuntaCapture) deriveStage(ctx context.Context, stage xuntaapi.Stage, dataset xuntaapi.Dataset, extracted time.Time) (syncedroute.Record, error) {
	coverage, err := c.Elevation.Coverage(ctx, stage.Track)
	if err != nil {
		return syncedroute.Record{}, err
	}
	derived, err := derive.Route(stage.Track, 0, coverage.Grid)
	if err != nil {
		return syncedroute.Record{}, err
	}
	return xuntaRecord(stage, dataset, derived, coverage.SHA256, extracted)
}

func (c XuntaCapture) absence(ctx context.Context, id syncedroute.Identity) ([]WithdrawalEvidence, error) {
	known, err := c.Inventory.FindRoute(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", id, err)
	}
	if known == nil {
		return nil, nil
	}
	proof := WithdrawalEvidence{Identity: id, Cause: ConfirmedAbsent}
	switch {
	case known.Withdrawn && known.SourceWithdrawnThrough == 0:
		return nil, nil // A manual withdrawal belongs to the operator.
	case known.Public.Number > 0:
		// Replay a source withdrawal so the catalog can finish retiring
		// references or closing the replacement after a previous failure.
		proof.PublicRevision = known.Public.Number
	case known.Latest.Number > 0:
		proof.PendingRevision = known.Latest.Number
	default:
		return nil, nil
	}
	return []WithdrawalEvidence{proof}, nil
}

func xuntaRecord(stage xuntaapi.Stage, dataset xuntaapi.Dataset, derived derive.Result, elevationSHA256 string, extracted time.Time) (syncedroute.Record, error) {
	portalDate := dataset.PortalUpdatedOn.UTC()
	source := syncedroute.Source{
		URL: dataset.URL, Author: dataset.Author,
		License: dataset.License, LicenseURL: "https://creativecommons.org/licenses/by-sa/4.0/",
		Attribution: "Fonte dos datos: Xunta de Galicia", AttributionURL: "https://abertos.xunta.gal",
		ExtractedAt: extracted, PortalUpdatedOn: &portalDate, UpdatedOnKind: syncedroute.UpdatedOnExtraction,
	}
	if !dataset.LastModified.IsZero() {
		updated := dataset.LastModified.UTC()
		source.UpdatedOn, source.UpdatedOnKind = &updated, syncedroute.UpdatedOnSourceFile
	}
	record := syncedroute.Record{
		Identity: stage.Identity, Name: stage.Name, Track: stage.Track, Character: dataset.Character,
		DistanceMeters: derived.LengthMeters, AscentMeters: float64(derived.AscentMeters),
		DurationMinutes: derived.DurationMinutes, DurationKind: syncedroute.DurationEstimated,
		Points: make([]syncedroute.Point, len(derived.Points)), Source: source, Elevation: mdt25Elevation,
	}
	for i, point := range derived.Points {
		record.Points[i] = syncedroute.Point{TrackIndex: point.VertexIndex, AltitudeMeters: point.ElevationMeters}
	}
	digest, err := xuntaRecordDigest(record)
	if err != nil {
		return syncedroute.Record{}, err
	}
	// The dataset has no version for an individual stage.
	record.Source.Version, record.Source.ContentSHA256 = digest, digest
	record.Elevation.InputSHA256 = elevationSHA256
	return record, nil
}

// xuntaRecordDigest identifies the normalized record before transport
// metadata, like the raw MDT25 response hash, has been attached. The portal
// date advances daily even when the KMZ is unchanged, so only the provenance
// keeps it.
func xuntaRecordDigest(record syncedroute.Record) (string, error) {
	record.Source.ExtractedAt, record.Source.PortalUpdatedOn = time.Time{}, nil
	encoded, err := json.Marshal(record)
	if err != nil {
		return "", fmt.Errorf("encode Xunta revision: %w", err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(encoded)), nil
}
