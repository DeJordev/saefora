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

const xuntaSeedKey = "0049/e05"

// ErrOutsideXuntaSeed is the omission of a verified 0049 stage that this
// synchronization does not admit: only the Sigüeiro–Santiago seed is.
var ErrOutsideXuntaSeed = errors.New("stage outside the admitted Xunta seed")

// XuntaSource provides a 0049 dataset whose portal and KMZ inventories agree.
type XuntaSource interface {
	Fetch0049(context.Context) (xuntaapi.Dataset, error)
}

// XuntaCapture inventories dataset 0049 and admits only its Sigüeiro–Santiago
// seed for processing. Inventory identifies the catalog revision affected
// when the source proves the seed absent. Now stamps the extraction instant.
type XuntaCapture struct {
	Dataset   XuntaSource
	Elevation ElevationSource
	Inventory Inventory
	Now       func() time.Time
}

// Capture preserves all verified stage identities, including invalid tracks.
// Only the seed can yield a catalog record or evidence of absence.
func (c XuntaCapture) Capture(ctx context.Context) Capture {
	scope := Scope{Provider: syncedroute.ProviderXunta, Dataset: "0049"}
	dataset, err := c.Dataset.Fetch0049(ctx)
	if err != nil {
		return Capture{Scope: scope, Err: fmt.Errorf("fetch Xunta 0049: %w", err)}
	}
	if err := ctx.Err(); err != nil {
		return Capture{Scope: scope, Err: err}
	}
	capture := Capture{Scope: scope, Complete: true, Records: make([]CapturedRecord, 0, len(dataset.Stages))}
	seed := syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: xuntaSeedKey}
	present := false
	for _, stage := range dataset.Stages {
		entry := CapturedRecord{Record: syncedroute.Record{Identity: stage.Identity}, Omission: ErrOutsideXuntaSeed}
		if stage.Identity == seed {
			present = true
			entry = c.captureSeed(ctx, stage, dataset, c.Now())
		}
		capture.Records = append(capture.Records, entry)
	}
	if !present {
		capture.Withdrawals, capture.Err = c.absence(ctx, seed)
	}
	if err := ctx.Err(); err != nil {
		return Capture{Scope: scope, Err: err}
	}
	return capture
}

func (c XuntaCapture) captureSeed(ctx context.Context, stage xuntaapi.Stage, dataset xuntaapi.Dataset, extracted time.Time) CapturedRecord {
	entry := CapturedRecord{Record: syncedroute.Record{Identity: stage.Identity}, Omission: stage.Err}
	if stage.Err != nil {
		return entry
	}
	for _, gap := range stage.JoinsMeters {
		entry.Notes = append(entry.Notes, fmt.Sprintf("joined consecutive segments (%.2f m)", gap))
	}
	record, err := c.deriveSeed(ctx, stage, dataset, extracted)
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

func (c XuntaCapture) deriveSeed(ctx context.Context, stage xuntaapi.Stage, dataset xuntaapi.Dataset, extracted time.Time) (syncedroute.Record, error) {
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
		URL: xuntaapi.Dataset0049URL, Author: dataset.Author,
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
// metadata, like the raw MDT25 response hash, has been attached.
func xuntaRecordDigest(record syncedroute.Record) (string, error) {
	record.Source.ExtractedAt = time.Time{}
	encoded, err := json.Marshal(record)
	if err != nil {
		return "", fmt.Errorf("encode Xunta revision: %w", err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(encoded)), nil
}
