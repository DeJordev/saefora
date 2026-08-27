// Package config loads the environment configuration each forecast command
// requires, scoped to the effects that command actually performs.
package config

import (
	"log/slog"
	"os"
	"strings"
)

// redactedPlaceholder replaces a credential wherever it would otherwise be
// rendered. It is a constant so that redaction can never format the credential
// it is replacing.
const redactedPlaceholder = "[REDACTED]"

// APIKey is a MeteoSIX credential that redacts itself when formatted or
// logged. Use Reveal at the single boundary that must transmit it.
type APIKey string

// String returns a redacted placeholder so the credential cannot reach output
// through fmt verbs that consult String.
func (k APIKey) String() string { return redactedPlaceholder }

// GoString returns a redacted placeholder so the credential cannot reach
// output through the %#v verb, which bypasses String.
func (k APIKey) GoString() string { return redactedPlaceholder }

// LogValue returns a redacted placeholder so the credential cannot reach
// structured log records.
func (k APIKey) LogValue() slog.Value { return slog.StringValue(redactedPlaceholder) }

// Reveal returns the credential in clear text. Every call site is a deliberate
// disclosure and must be justified where it appears.
func (k APIKey) Reveal() string { return string(k) }

// MissingVariableError reports a required environment variable that was unset
// or blank. It carries the variable's name and never its value, so no error
// this package returns can disclose supplied configuration.
type MissingVariableError struct {
	Variable string
}

// Error implements error.
func (e MissingVariableError) Error() string {
	return e.Variable + " is required and must not be blank"
}

// Database is the configuration required by forecast operations that reach
// only the database.
type Database struct {
	URL string
}

// LoadDatabase reads the configuration for database-only forecast operations.
// It does not read METEOSIX_API_KEY.
func LoadDatabase() (Database, error) {
	return loadDatabase(os.LookupEnv)
}

func loadDatabase(lookup func(string) (string, bool)) (Database, error) {
	url, err := required(lookup, "DATABASE_URL")
	if err != nil {
		return Database{}, err
	}

	return Database{URL: url}, nil
}

// required returns the trimmed value of variable, or a MissingVariableError
// when it is unset, empty or entirely whitespace.
func required(lookup func(string) (string, bool), variable string) (string, error) {
	value, _ := lookup(variable)
	value = strings.TrimSpace(value)
	if value == "" {
		return "", MissingVariableError{Variable: variable}
	}

	return value, nil
}

// Provider is the configuration required by forecast operations that also call
// MeteoSIX.
type Provider struct {
	Database
	APIKey APIKey
}

// LoadProvider reads the configuration for forecast operations that call
// MeteoSIX.
func LoadProvider() (Provider, error) {
	return loadProvider(os.LookupEnv)
}

func loadProvider(lookup func(string) (string, bool)) (Provider, error) {
	database, err := loadDatabase(lookup)
	if err != nil {
		return Provider{}, err
	}

	key, err := required(lookup, "METEOSIX_API_KEY")
	if err != nil {
		return Provider{}, err
	}

	return Provider{Database: database, APIKey: APIKey(key)}, nil
}
