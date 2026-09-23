package migrations

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestExpectedVersionAcceptsValidMigrationSet(t *testing.T) {
	version, err := expectedVersion(fstest.MapFS{
		"00001_platform.sql":  &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT 1;\n-- +goose Down\nSELECT 1;\n")},
		"00002_locations.sql": &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT 1;\n-- +goose Down\nSELECT 1;\n")},
	})
	if err != nil {
		t.Fatalf("expected valid migration set, got %v", err)
	}
	if version != 2 {
		t.Fatalf("expected latest version 2, got %d", version)
	}
}

func TestExpectedVersionUsesEmbeddedMigrationSet(t *testing.T) {
	version, err := ExpectedVersion()
	if err != nil {
		t.Fatalf("expected embedded migration set to be valid, got %v", err)
	}
	if version != 11 {
		t.Fatalf("expected embedded migration version 11, got %d", version)
	}
}

func TestExpectedVersionRejectsInvalidMigrationSets(t *testing.T) {
	tests := map[string]struct {
		files fstest.MapFS
		want  string
	}{
		"empty": {
			files: fstest.MapFS{},
			want:  "no migration files",
		},
		"non numeric version": {
			files: fstest.MapFS{
				"initial_platform.sql": &fstest.MapFile{Data: []byte("-- +goose Up\n-- +goose Down\n")},
			},
			want: "numeric-versioned",
		},
		"directory": {
			files: fstest.MapFS{
				"nested/00001_platform.sql": &fstest.MapFile{Data: []byte("-- +goose Up\n-- +goose Down\n")},
			},
			want: "contains directory",
		},
		"version overflows int64": {
			files: fstest.MapFS{
				strings.Repeat("9", 64) + "_platform.sql": &fstest.MapFile{Data: []byte("-- +goose Up\n-- +goose Down\n")},
			},
			want: "parse migration version",
		},
		"duplicate version": {
			files: fstest.MapFS{
				"00001_platform.sql": &fstest.MapFile{Data: []byte("-- +goose Up\n-- +goose Down\n")},
				"1_locations.sql":    &fstest.MapFile{Data: []byte("-- +goose Up\n-- +goose Down\n")},
			},
			want: "duplicate migration version",
		},
		"missing up section": {
			files: fstest.MapFS{
				"00001_platform.sql": &fstest.MapFile{Data: []byte("-- +goose Down\nSELECT 1;\n")},
			},
			want: "Up section",
		},
		"missing down section": {
			files: fstest.MapFS{
				"00001_platform.sql": &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT 1;\n")},
			},
			want: "Down section",
		},
		"marker text outside a Goose section": {
			files: fstest.MapFS{
				"00001_platform.sql": &fstest.MapFile{Data: []byte("-- notes: -- +goose Up\n-- +goose Down\n")},
			},
			want: "Up section",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := expectedVersion(test.files)
			if err == nil {
				t.Fatal("expected invalid migration set to return an error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected error containing %q, got %q", test.want, err)
			}
		})
	}
}
