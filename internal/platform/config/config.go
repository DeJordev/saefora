// Package config loads the explicit configuration required to start the API.
package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	forecastconfig "github.com/DeJordev/saefora/internal/forecast/config"
)

const (
	defaultHTTPAddr = "127.0.0.1:8080"
	routeKeyName    = "ROUTE_PUBLICATION_TOKEN_KEY"
	forecastKeyName = "METEOSIX_API_KEY"
)

// SigningKeySize is the exact decoded length of the route publication
// signing key.
const SigningKeySize = 32

// SigningKey is the decoded route publication signing key. Every API instance
// must share it, and changing it changes every publication token. Its
// formatted value is redacted so logging a configuration never reveals it.
type SigningKey [SigningKeySize]byte

// String redacts the key from every fmt verb that uses Stringer.
func (SigningKey) String() string { return "[redacted]" }

// GoString redacts the key from the %#v verb.
func (k SigningKey) GoString() string { return k.String() }

// Config contains the API configuration validated before runtime assembly.
type Config struct {
	DatabaseURL              string
	RoutePublicationTokenKey SigningKey
	// ForecastAPIKey is the operator's MeteoSIX credential. It is required at
	// startup but never probed, so provider availability stays outside
	// readiness.
	ForecastAPIKey forecastconfig.APIKey
	HTTPAddr       string
}

// Load reads the API's declared environment variables without loading .env files.
func Load() (Config, error) {
	return load(os.LookupEnv)
}

func load(lookup func(string) (string, bool)) (Config, error) {
	databaseURL, _ := lookup("DATABASE_URL")
	databaseURL = strings.TrimSpace(databaseURL)
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	routeKey, err := loadSigningKey(lookup)
	if err != nil {
		return Config{}, err
	}

	forecastKey, _ := lookup(forecastKeyName)
	forecastKey = strings.TrimSpace(forecastKey)
	if forecastKey == "" {
		return Config{}, fmt.Errorf("%s is required", forecastKeyName)
	}

	httpAddr, _ := lookup("HTTP_ADDR")
	httpAddr = strings.TrimSpace(httpAddr)
	if httpAddr == "" {
		httpAddr = defaultHTTPAddr
	}

	return Config{
		DatabaseURL:              databaseURL,
		RoutePublicationTokenKey: routeKey,
		ForecastAPIKey:           forecastconfig.APIKey(forecastKey),
		HTTPAddr:                 httpAddr,
	}, nil
}

// loadSigningKey accepts only the canonical padded standard base64 encoding of
// exactly SigningKeySize bytes. Its errors name the variable, never its value.
func loadSigningKey(lookup func(string) (string, bool)) (SigningKey, error) {
	encoded, _ := lookup(routeKeyName)
	if strings.TrimSpace(encoded) == "" {
		return SigningKey{}, fmt.Errorf("%s is required", routeKeyName)
	}

	decoded, err := base64.StdEncoding.Strict().DecodeString(encoded)
	// The decoder skips line breaks, so re-encoding also rejects them.
	if err != nil || len(decoded) != SigningKeySize || base64.StdEncoding.EncodeToString(decoded) != encoded {
		return SigningKey{}, fmt.Errorf("%s must be the padded standard base64 encoding of exactly %d bytes", routeKeyName, SigningKeySize)
	}
	return SigningKey(decoded), nil
}
