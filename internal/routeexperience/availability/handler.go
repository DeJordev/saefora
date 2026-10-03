// Package availability answers the loopback-only check that the static route
// guard asks before serving a route detail artifact.
//
// GET Path?route=<canonical lowercase UUID> answers 204 with TokenHeader set to
// the route's current publication token when the route is eligible at the
// instant of a fresh provider read, a generic 404 for any unavailable route or
// malformed request, and a generic 503 when eligibility cannot be verified.
// Every answer is empty and carries Cache-Control: no-store; none discloses
// route state, revision or cause. The answer holds only at its read instant:
// no positive result is cached and no lock outlives the read.
//
// Requests from a nonloopback socket peer are answered like an unknown path,
// whatever forwarded headers claim. The endpoint is not part of the public
// OpenAPI contract; public ingress denies /internal paths.
package availability

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

// Path is the exact request path the check serves.
const Path = "/internal/route-availability"

// TokenHeader carries the publication token of an available route.
const TokenHeader = "X-Saefora-Publication-Token"

// checkBudget bounds the read and signing of one check, from handler entry.
const checkBudget = 5 * time.Second

// Reader reads a route's current public revision; the route-catalog store
// implements it with one fresh committed statement.
type Reader interface {
	// ReadPublicRevisionID returns routeID's revision eligible at instant at,
	// or publicroute.ErrNotFound when none is.
	ReadPublicRevisionID(ctx context.Context, routeID uuid.UUID, at time.Time) (publicroute.RevisionID, error)
}

// Handler serves the availability check. Build it with NewHandler.
type Handler struct {
	reader Reader
	signer publicationtoken.Signer
	now    func() time.Time
	logger *slog.Logger
}

// NewHandler returns a Handler that reads eligibility through reader at the
// instant now returns, signs with the signer shared with the public API and
// logs verification failures through logger.
func NewHandler(reader Reader, signer publicationtoken.Signer, now func() time.Time, logger *slog.Logger) Handler {
	return Handler{reader: reader, signer: signer, now: now, logger: logger}
}

// ServeHTTP answers one check within five seconds of entry, or the caller's
// earlier deadline. It writes nothing to a caller that has cancelled, and
// logs a verification failure once without identifiers.
func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	routeID, ok := checkRequest(r)
	if !ok {
		answer(w, http.StatusNotFound)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), checkBudget)
	defer cancel()

	token, err := h.verify(ctx, routeID)
	if errors.Is(r.Context().Err(), context.Canceled) {
		return
	}
	switch {
	case errors.Is(err, publicroute.ErrNotFound):
		answer(w, http.StatusNotFound)
	case err != nil:
		h.logger.Error("route availability verification failed", "error", err)
		answer(w, http.StatusServiceUnavailable)
	default:
		w.Header().Set(TokenHeader, token)
		answer(w, http.StatusNoContent)
	}
}

// verify returns the token of routeID's eligible revision, provided the
// budget still holds once the token is ready for handoff.
func (h Handler) verify(ctx context.Context, routeID uuid.UUID) (string, error) {
	revision, err := h.reader.ReadPublicRevisionID(ctx, routeID, h.now())
	if err != nil {
		if errors.Is(err, publicroute.ErrNotFound) {
			return "", err
		}
		return "", fmt.Errorf("read public revision: %w", err)
	}
	token, err := h.signer.Token(routeID, revision)
	if err != nil {
		return "", fmt.Errorf("sign route publication: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("route availability interrupted: %w", err)
	}
	return token, nil
}

// checkRequest returns the route a well-formed GET from a loopback peer asks
// about. Anything else is indistinguishable from an unavailable route.
func checkRequest(r *http.Request) (uuid.UUID, bool) {
	if r.Method != http.MethodGet || !loopbackPeer(r.RemoteAddr) {
		return uuid.UUID{}, false
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(query) != 1 || len(query["route"]) != 1 {
		return uuid.UUID{}, false
	}
	raw := query["route"][0]
	id, err := uuid.Parse(raw)
	if err != nil || id.String() != raw {
		return uuid.UUID{}, false
	}
	return id, true
}

// loopbackPeer reports whether the socket peer address is a loopback IP.
// Forwarded headers are deliberately not consulted.
func loopbackPeer(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return false
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

func answer(w http.ResponseWriter, status int) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
}
