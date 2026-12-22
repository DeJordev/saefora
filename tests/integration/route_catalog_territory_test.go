//go:build integration

package integration_test

import (
	"context"
	"encoding/hex"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/territory"
)

// TestRouteCatalogTerritoryAssignment uses synthetic municipalities cut as
// latitude bands over the track of syncedRecord(8), which runs north from
// 42.760 to 42.762.
func TestRouteCatalogTerritoryAssignment(t *testing.T) {
	f := newStagingFixture(t)
	routeID := f.publishSynced(t, syncedRecord(8))
	const south, north = 42.760, 42.762
	at := func(share float64) float64 { return south + share*(north-south) }
	band := func(code string, from, to float64) territory.Municipality {
		return territoryBand(t, f, code, from, to)
	}

	for _, test := range []struct {
		name  string
		bands []territory.Municipality
		want  []string
	}{
		{"drops a share under ten percent", []territory.Municipality{
			band("00001", at(0), at(0.05)), band("00002", at(0.05), at(0.35)), band("00003", at(0.35), at(1)),
		}, []string{"00003", "00002"}},
		{"keeps only the longest when none reaches ten percent", []territory.Municipality{
			band("00002", at(0), at(0.04)), band("00001", at(0.5), at(0.58)),
		}, []string{"00001"}},
		{"breaks a tie on a shared border by code", []territory.Municipality{
			band("00009", at(0), at(1)), band("00004", at(0), at(1)),
		}, []string{"00004", "00009"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			edition := "test-" + uuid.NewString()
			t.Cleanup(func() { deleteTerritoryEdition(t, f, edition) })
			assign := territory.NewUseCase(f.store, edition, func() ([]territory.Municipality, error) { return test.bands, nil })

			if _, err := assign.Assign(t.Context(), 100_000); err != nil {
				t.Fatalf("Assign() error = %v", err)
			}
			first := assignedCodes(t, f, routeID, edition)
			if !slices.Equal(first, test.want) {
				t.Fatalf("municipalities = %v, want %v", first, test.want)
			}
			if _, err := assign.Assign(t.Context(), 100_000); err != nil {
				t.Fatalf("repeated Assign() error = %v", err)
			}
			if again := assignedCodes(t, f, routeID, edition); !slices.Equal(again, first) {
				t.Fatalf("repeated municipalities = %v, want %v", again, first)
			}
		})
	}
}

// territoryBand returns a municipality covering the fixture longitudes between
// two latitudes, as WKB built by PostGIS.
func territoryBand(t *testing.T, f stagingFixture, code string, from, to float64) territory.Municipality {
	t.Helper()
	var encoded string
	err := f.pool.QueryRow(context.Background(), `
		SELECT encode(ST_AsBinary(ST_Multi(ST_MakeEnvelope(-8.11, $1, -8.09, $2))), 'hex')`, from, to).Scan(&encoded)
	if err != nil {
		t.Fatalf("build band: %v", err)
	}
	wkb, err := hex.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode band: %v", err)
	}
	return territory.Municipality{Code: code, WKB: wkb}
}

// assignedCodes returns the route's municipalities, the main one first.
func assignedCodes(t *testing.T, f stagingFixture, routeID uuid.UUID, edition string) []string {
	t.Helper()
	var codes []string
	err := f.pool.QueryRow(context.Background(), `
		SELECT coalesce(array_agg(m.municipality_code ORDER BY m.length_m DESC, m.municipality_code), '{}')
		FROM route_revision_municipalities m
		JOIN route_revisions r ON r.id = m.route_revision_id
		WHERE r.route_id = $1 AND m.boundary_edition = $2`, routeID, edition).Scan(&codes)
	if err != nil {
		t.Fatalf("read municipalities: %v", err)
	}
	return codes
}

func deleteTerritoryEdition(t *testing.T, f stagingFixture, edition string) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `DELETE FROM route_revision_municipalities WHERE boundary_edition = $1`, edition); err != nil {
		t.Errorf("delete test assignments: %v", err)
	}
}
