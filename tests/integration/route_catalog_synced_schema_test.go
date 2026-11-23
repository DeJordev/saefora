//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestRouteCatalogSyncedMigrationRollbackAndReapply(t *testing.T) {
	maintURL, dispURL, dbName := parseDatabaseURL(t)
	t.Cleanup(func() { assertDatabaseDropped(t, maintURL, dbName) })
	createDisposableDatabase(t, maintURL, dbName)
	runGooseCommand(t, dispURL, "up-to", "23")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dispURL)
	if err != nil {
		t.Fatalf("connect to disposable database: %v", err)
	}
	defer conn.Close(ctx)

	synced := []string{"route_source_identities", "route_revision_sources"}
	assertMigrationVersion(t, ctx, conn, 23)
	assertTablesExist(t, ctx, conn, synced, true)

	runGooseCommand(t, dispURL, "down-to", "22")
	assertMigrationVersion(t, ctx, conn, 22)
	assertTablesExist(t, ctx, conn, synced, false)
	assertTablesExist(t, ctx, conn, []string{"routes", "route_revisions"}, true)
	var originColumns int
	if err := conn.QueryRow(ctx, `
		SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'route_revisions' AND column_name = 'origin'`).Scan(&originColumns); err != nil {
		t.Fatalf("read origin column: %v", err)
	}
	if originColumns != 0 {
		t.Fatalf("route_revisions.origin survived rollback")
	}

	runGooseCommand(t, dispURL, "up-to", "23")
	assertMigrationVersion(t, ctx, conn, 23)
	assertTablesExist(t, ctx, conn, synced, true)

	routeID := uuid.New()
	if _, err := conn.Exec(ctx, fmt.Sprintf("INSERT INTO routes (id) VALUES ('%s')", routeID)); err != nil {
		t.Fatalf("insert route: %v", err)
	}
	revision := insertStatement("route_revisions", syncedRevisionColumns, map[string]string{"route_id": "'" + routeID.String() + "'"})
	if _, err := conn.Exec(ctx, revision); err != nil {
		t.Fatalf("insert synced revision: %v", err)
	}
	rollback := exec.Command("go", "tool", "goose", "-dir", "db/migrations", "postgres", dispURL, "down-to", "22")
	rollback.Dir = "../.."
	if out, err := rollback.CombinedOutput(); err == nil {
		t.Fatalf("rollback with a synced revision succeeded:\n%s", out)
	}
	assertMigrationVersion(t, ctx, conn, 23)
}

// syncedSchemaTrack is a short WGS 84 line inside Galicia.
const syncedSchemaTrack = "ST_GeomFromText('LINESTRING(-8.545 42.880, -8.543 42.885, -8.540 42.890)', 4326)"

// syncedRevisionColumns are the default literals of a valid synced revision.
var syncedRevisionColumns = [][2]string{
	{"route_id", ""},
	{"revision_number", "1"},
	{"origin", "'synced'"},
	{"source", "'osm:relation/5434597'"},
	{"track", syncedSchemaTrack},
	{"distance_m", "6620"},
	{"calculated_ascent_m", "254"},
	{"intended_duration_minutes", "126"},
}

// syncedSourceColumns are the default literals of valid revision provenance.
var syncedSourceColumns = [][2]string{
	{"route_revision_id", ""},
	{"route_id", ""},
	{"name_text", "'Ruta da Pedra e da Auga'"},
	{"name_lang", "'und'"},
	{"source_url", "'https://www.openstreetmap.org/relation/5434597'"},
	{"license", "'ODbL 1.0'"},
	{"license_url", "'https://opendatacommons.org/licenses/odbl/1-0/'"},
	{"attribution", "'© Contribuidores de OpenStreetMap'"},
	{"attribution_url", "'https://www.openstreetmap.org/copyright'"},
	{"author", "'Contribuidores de OpenStreetMap'"},
	{"extracted_at", "'2026-11-23T10:00:00Z'"},
	{"source_updated_on", "'2025-05-02'"},
	{"updated_on_kind", "'source_record'"},
	{"portal_updated_on", "NULL"},
	{"source_version", "'15'"},
	{"content_sha256", "'" + strings.Repeat("ab", 32) + "'"},
	{"route_character", "NULL"},
	{"duration_kind", "'estimated'"},
	{"elevation_model", "'IGN MDT25'"},
	{"elevation_license", "'CC BY 4.0'"},
	{"elevation_license_url", "'https://creativecommons.org/licenses/by/4.0/'"},
	{"elevation_attribution", "'scne.es'"},
	{"elevation_input_sha256", "'" + strings.Repeat("cd", 32) + "'"},
}

// insertStatement renders an INSERT of defaults with overrides applied by
// column name; an override of "" omits the column so its default applies, and
// an override of a column outside defaults adds it, in name order.
func insertStatement(table string, defaults [][2]string, overrides map[string]string) string {
	columns := make([]string, 0, len(defaults))
	values := make([]string, 0, len(defaults))
	add := func(column, value string) {
		if value != "" {
			columns = append(columns, column)
			values = append(values, value)
		}
	}
	known := make(map[string]bool, len(defaults))
	for _, column := range defaults {
		known[column[0]] = true
		value := column[1]
		if override, ok := overrides[column[0]]; ok {
			value = override
		}
		add(column[0], value)
	}
	extra := make([]string, 0, len(overrides))
	for column := range overrides {
		if !known[column] {
			extra = append(extra, column)
		}
	}
	sort.Strings(extra)
	for _, column := range extra {
		add(column, overrides[column])
	}
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", table, strings.Join(columns, ", "), strings.Join(values, ", "))
}

// syncedSchemaCase is a list of statements and the constraint it must
// violate, empty when the statements must succeed.
type syncedSchemaCase struct {
	name       string
	constraint string
	statements []string
}

// syncedSchemaFixture seeds one synced route (identity osm relation/5434597,
// revision 1 with provenance), one manual draft route and one bare synced
// revision whose route has no identity, and renders statements against them.
type syncedSchemaFixture struct {
	synced, manual, bare uuid.UUID
}

func quoted(id uuid.UUID) string { return "'" + id.String() + "'" }

func (f syncedSchemaFixture) revisionOf(id uuid.UUID, number int) string {
	return fmt.Sprintf("(SELECT id FROM route_revisions WHERE route_id = %s AND revision_number = %d)", quoted(id), number)
}

// revision renders synced revision 2 of the synced route unless overridden.
func (f syncedSchemaFixture) revision(overrides map[string]string) string {
	defaults := map[string]string{"route_id": quoted(f.synced), "revision_number": "2"}
	for column, value := range overrides {
		defaults[column] = value
	}
	return insertStatement("route_revisions", syncedRevisionColumns, defaults)
}

// source renders provenance of synced revision 2 unless overridden.
func (f syncedSchemaFixture) source(overrides map[string]string) string {
	defaults := map[string]string{"route_revision_id": f.revisionOf(f.synced, 2), "route_id": quoted(f.synced)}
	for column, value := range overrides {
		defaults[column] = value
	}
	return insertStatement("route_revision_sources", syncedSourceColumns, defaults)
}

func (f syncedSchemaFixture) withRevision(sourceOverrides map[string]string) []string {
	return []string{f.revision(nil), f.source(sourceOverrides)}
}

func (f syncedSchemaFixture) seed(ctx context.Context) func(pgx.Tx) error {
	statements := []string{
		fmt.Sprintf("INSERT INTO routes (id) VALUES (%s), (%s), (%s)", quoted(f.synced), quoted(f.manual), quoted(f.bare)),
		fmt.Sprintf("INSERT INTO route_source_identities (route_id, provider, source_key) VALUES (%s, 'osm', 'relation/5434597')", quoted(f.synced)),
		f.revision(map[string]string{"revision_number": "1"}),
		f.source(map[string]string{"route_revision_id": f.revisionOf(f.synced, 1)}),
		fmt.Sprintf(`INSERT INTO route_revisions (route_id, revision_number, source, raw_gpx, track, distance_m)
			VALUES (%s, 1, 'Fonte manual', '\x3c677078', %s, 1200)`, quoted(f.manual), syncedSchemaTrack),
		f.revision(map[string]string{"route_id": quoted(f.bare), "revision_number": "1"}),
	}
	return func(tx pgx.Tx) error {
		for _, statement := range statements {
			if _, err := tx.Exec(ctx, statement); err != nil {
				return fmt.Errorf("%s: %w", statement, err)
			}
		}
		return nil
	}
}

func (f syncedSchemaFixture) violations() []syncedSchemaCase {
	return []syncedSchemaCase{
		{"unknown origin", "route_revisions_origin_check", []string{f.revision(map[string]string{"origin": "'imported'"})}},
		{"synced revision with GPX", "route_revisions_origin_gpx", []string{f.revision(map[string]string{"raw_gpx": `'\x3c677078'`})}},
		{"manual revision without GPX", "route_revisions_origin_gpx", []string{f.revision(map[string]string{"origin": "'manual'"})}},
		{"synced revision with editorial name", "route_revisions_synced_without_editorial", []string{f.revision(map[string]string{"name_gl": "'Nome editorial'"})}},
		{"synced revision with Spanish description", "route_revisions_synced_without_editorial", []string{f.revision(map[string]string{"short_description_es": "'Descripción'"})}},
		{"synced revision with access review", "route_revisions_synced_without_editorial", []string{f.revision(map[string]string{"access_reviewed_at": "now()"})}},
		{"synced revision with rights basis", "route_revisions_synced_without_editorial", []string{f.revision(map[string]string{"rights_basis": "'license'"})}},
		{"synced revision with permission expiry", "route_revisions_synced_without_editorial", []string{f.revision(map[string]string{"permission_expires_at": "now()"})}},
		{"synced revision with editorial ascent", "route_revisions_synced_without_editorial", []string{f.revision(map[string]string{"editorial_ascent_m": "10", "editorial_ascent_source": "'mapa'"})}},
		{"synced revision without duration", "route_revisions_synced_duration", []string{f.revision(map[string]string{"intended_duration_minutes": "NULL"})}},
		{"synced revision over 720 minutes", "route_revisions_synced_duration", []string{f.revision(map[string]string{"intended_duration_minutes": "721"})}},
		{"second identity for a route", "route_source_identities_pkey", []string{fmt.Sprintf("INSERT INTO route_source_identities (route_id, provider, source_key) VALUES (%s, 'xunta', '0049/e05')", quoted(f.synced))}},
		{"identity claimed by another route", "route_source_identities_provider_source_key_key", []string{fmt.Sprintf("INSERT INTO route_source_identities (route_id, provider, source_key) VALUES (%s, 'osm', 'relation/5434597')", quoted(f.bare))}},
		{"unknown provider", "route_source_identities_key", []string{fmt.Sprintf("INSERT INTO route_source_identities (route_id, provider, source_key) VALUES (%s, 'ign', 'relation/1')", quoted(f.bare))}},
		{"malformed osm key", "route_source_identities_key", []string{fmt.Sprintf("INSERT INTO route_source_identities (route_id, provider, source_key) VALUES (%s, 'osm', 'way/1')", quoted(f.bare))}},
		{"malformed xunta key", "route_source_identities_key", []string{fmt.Sprintf("INSERT INTO route_source_identities (route_id, provider, source_key) VALUES (%s, 'xunta', '49/E05')", quoted(f.bare))}},
		{"second provenance of a revision", "route_revision_sources_pkey", []string{f.source(map[string]string{"route_revision_id": f.revisionOf(f.synced, 1)})}},
		{"provenance of a manual revision", "route_revision_sources_route_revision_id_route_id_origin_fkey", []string{
			fmt.Sprintf(`INSERT INTO route_revisions (route_id, revision_number, source, raw_gpx, track, distance_m)
			VALUES (%s, 2, 'Fonte manual', '\x3c677078', %s, 1200)`, quoted(f.synced), syncedSchemaTrack),
			f.source(map[string]string{}),
		}},
		{"provenance of a route without identity", "route_revision_sources_route_id_fkey", []string{f.source(map[string]string{"route_revision_id": f.revisionOf(f.bare, 1), "route_id": quoted(f.bare)})}},
		{"provenance of another route's revision", "route_revision_sources_route_revision_id_route_id_origin_fkey", []string{
			fmt.Sprintf("INSERT INTO route_source_identities (route_id, provider, source_key) VALUES (%s, 'xunta', '0049/e05')", quoted(f.bare)),
			f.revision(map[string]string{}),
			f.source(map[string]string{"route_id": quoted(f.bare)}),
		}},
		{"unknown name language", "route_revision_sources_name_lang_check", f.withRevision(map[string]string{"name_lang": "'pt'"})},
		{"blank source name", "route_revision_sources_name_text_check", f.withRevision(map[string]string{"name_text": "' '"})},
		{"non-https source URL", "route_revision_sources_source_url_check", f.withRevision(map[string]string{"source_url": "'http://www.openstreetmap.org/relation/5434597'"})},
		{"extraction kind with source date", "route_revision_sources_updated_on", f.withRevision(map[string]string{"updated_on_kind": "'extraction'"})},
		{"source kind without source date", "route_revision_sources_updated_on", f.withRevision(map[string]string{"source_updated_on": "NULL"})},
		{"unknown update kind", "route_revision_sources_updated_on_kind_check", f.withRevision(map[string]string{"updated_on_kind": "'portal'"})},
		{"malformed content digest", "route_revision_sources_content_sha256_check", f.withRevision(map[string]string{"content_sha256": "'ABC'"})},
		{"unknown route character", "route_revision_sources_route_character_check", f.withRevision(map[string]string{"route_character": "'official'"})},
		{"unknown duration kind", "route_revision_sources_duration_kind_check", f.withRevision(map[string]string{"duration_kind": "'curated'"})},
		{"malformed elevation digest", "route_revision_sources_elevation_input_sha256_check", f.withRevision(map[string]string{"elevation_input_sha256": "'xyz'"})},
	}
}

func (f syncedSchemaFixture) validCases() []syncedSchemaCase {
	return []syncedSchemaCase{
		{"synced revision of 720 minutes with Galician source description", "", []string{
			f.revision(map[string]string{"intended_duration_minutes": "720", "short_description_gl": "'Descrición da fonte'"}),
			f.source(map[string]string{}),
		}},
		{"Xunta stage with file date, portal date and tourist character", "", []string{
			fmt.Sprintf("INSERT INTO route_source_identities (route_id, provider, source_key) VALUES (%s, 'xunta', '0049/e05')", quoted(f.bare)),
			f.source(map[string]string{
				"route_revision_id": f.revisionOf(f.bare, 1), "route_id": quoted(f.bare),
				"updated_on_kind": "'source_file'", "portal_updated_on": "'2024-03-01'",
				"route_character": "'tourist_route'", "name_lang": "'gl'",
			}),
		}},
		{"extraction date only", "", f.withRevision(map[string]string{"source_updated_on": "NULL", "updated_on_kind": "'extraction'"})},
	}
}

// TestRouteCatalogSyncedSchemaConstraints proves the synced-revision
// invariants PostgreSQL enforces independently of any adapter. Each case runs
// in its own rolled-back transaction after the fixture's seed.
func TestRouteCatalogSyncedSchemaConstraints(t *testing.T) {
	pool := routeCatalogPool(t)
	ctx := context.Background()
	f := syncedSchemaFixture{synced: uuid.New(), manual: uuid.New(), bare: uuid.New()}
	seed := f.seed(ctx)
	for _, tc := range f.violations() {
		t.Run(tc.name, func(t *testing.T) {
			err := execRolledBack(ctx, pool, seed, nil, tc.statements...)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || !strings.HasPrefix(pgErr.Code, "23") {
				t.Fatalf("statement = %v, want an integrity constraint violation", err)
			}
			if pgErr.ConstraintName != tc.constraint {
				t.Fatalf("violated constraint = %q, want %q", pgErr.ConstraintName, tc.constraint)
			}
		})
	}
	for _, tc := range f.validCases() {
		t.Run(tc.name, func(t *testing.T) {
			if err := execRolledBack(ctx, pool, seed, nil, tc.statements...); !errors.Is(err, errRollback) {
				t.Fatalf("valid statements rejected: %v", err)
			}
		})
	}
}
