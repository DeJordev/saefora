// Package httpserver assembles the bounded HTTP transport for the API.
package httpserver

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
)

const (
	cacheControlNoStore = "no-store"
	readHeaderTimeout   = 5 * time.Second
	writeTimeout        = 10 * time.Second
	idleTimeout         = 60 * time.Second
)

// New creates an HTTP server with the API's required transport limits.
func New(addr string, handler api.StrictServerInterface, logger *slog.Logger) *http.Server {
	if logger == nil {
		logger = slog.Default()
	}

	strictHandler := api.NewStrictHandlerWithOptions(handler, nil, api.StrictHTTPServerOptions{
		ResponseErrorHandlerFunc: strictErrorHandler(logger),
	})

	return &http.Server{
		Addr:              addr,
		Handler:           api.Handler(strictHandler),
		ReadHeaderTimeout: readHeaderTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

func strictErrorHandler(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, _ *http.Request, _ error) {
		logger.Error("strict handler failure")
		writeGenericError(w)
	}
}

// writeGenericError writes the contract's generic error response. A failing
// handler and a request the contract rejects answer with exactly these bytes,
// so neither reveals which of the two occurred or why.
func writeGenericError(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", cacheControlNoStore)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(api.ErrorHealth{Status: api.Error})
}
