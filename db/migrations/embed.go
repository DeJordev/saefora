// Package migrations embeds and validates the Goose migrations required by the API.
package migrations

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"
)

//go:embed *.sql
var files embed.FS

var migrationName = regexp.MustCompile(`^([0-9]+)_[^.]+\.sql$`)

// ExpectedVersion returns the latest migration version embedded in the API build.
func ExpectedVersion() (int64, error) {
	return expectedVersion(files)
}

func expectedVersion(files fs.FS) (int64, error) {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return 0, fmt.Errorf("read embedded migrations: %w", err)
	}
	if len(entries) == 0 {
		return 0, fmt.Errorf("embedded migration set contains no migration files")
	}

	versions := make(map[int64]struct{}, len(entries))
	var latest int64
	for _, entry := range entries {
		if entry.IsDir() {
			return 0, fmt.Errorf("embedded migration set contains directory %q", entry.Name())
		}

		matches := migrationName.FindStringSubmatch(entry.Name())
		if matches == nil {
			return 0, fmt.Errorf("embedded migration %q is not numeric-versioned Goose SQL", entry.Name())
		}
		version, err := strconv.ParseInt(matches[1], 10, 64)
		if err != nil {
			return 0, fmt.Errorf("parse migration version in %q: %w", entry.Name(), err)
		}
		if _, exists := versions[version]; exists {
			return 0, fmt.Errorf("duplicate migration version %d", version)
		}
		versions[version] = struct{}{}

		contents, err := fs.ReadFile(files, path.Join(".", entry.Name()))
		if err != nil {
			return 0, fmt.Errorf("read embedded migration %q: %w", entry.Name(), err)
		}
		if !hasGooseSection(string(contents), "Up") {
			return 0, fmt.Errorf("embedded migration %q has no Goose Up section", entry.Name())
		}
		if !hasGooseSection(string(contents), "Down") {
			return 0, fmt.Errorf("embedded migration %q has no Goose Down section", entry.Name())
		}
		if version > latest {
			latest = version
		}
	}

	return latest, nil
}

func hasGooseSection(contents, section string) bool {
	marker := "-- +goose " + section
	for line := range strings.Lines(contents) {
		if strings.TrimSpace(line) == marker {
			return true
		}
	}
	return false
}
