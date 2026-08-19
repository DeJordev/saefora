// Package config loads the explicit configuration required to start the API.
package config

import (
	"fmt"
	"os"
	"strings"
)

const defaultHTTPAddr = "127.0.0.1:8080"

// Config contains the API configuration validated before runtime assembly.
type Config struct {
	DatabaseURL string
	HTTPAddr    string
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

	httpAddr, _ := lookup("HTTP_ADDR")
	httpAddr = strings.TrimSpace(httpAddr)
	if httpAddr == "" {
		httpAddr = defaultHTTPAddr
	}

	return Config{
		DatabaseURL: databaseURL,
		HTTPAddr:    httpAddr,
	}, nil
}
