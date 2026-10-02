// Package publicationtoken derives the public token that names one published
// revision of a route without revealing its server-side revision identity.
//
// A token is the HMAC-SHA256, under a process-wide key, of
//
//	"saefora:route-publication:v1" || 0x00 || 16 route UUID bytes ||
//	8 big-endian bytes of the positive revision identity
//
// encoded with unpadded URL-safe base64 (43 characters). It changes only when
// the route, its published revision or the key changes; it carries no
// consultation instant, forecast run, editorial text or key fingerprint, so
// rotating the key changes every token even without a new publication. Every
// API instance must share the same key. A token is not an authorization
// credential.
package publicationtoken

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// KeySize is the exact length in bytes of a signing key.
const KeySize = 32

// ErrInvalidRevision reports a revision identity that is not positive and so
// cannot name a stored revision.
var ErrInvalidRevision = errors.New("publication token: revision identity must be positive")

const domain = "saefora:route-publication:v1\x00"

// Signer derives publication tokens. Its zero value is not usable; build one
// with NewSigner. A Signer is immutable and safe for concurrent use, and its
// formatted value never exposes the key.
type Signer struct {
	key [KeySize]byte
}

// NewSigner returns a Signer holding its own copy of key, so later changes to
// the caller's array do not affect it.
func NewSigner(key [KeySize]byte) Signer {
	return Signer{key: key}
}

// Token returns the publication token of revision of routeID, or
// ErrInvalidRevision and no token when revision is not positive.
func (s Signer) Token(routeID uuid.UUID, revision publicroute.RevisionID) (string, error) {
	if revision <= 0 {
		return "", ErrInvalidRevision
	}
	message := make([]byte, 0, len(domain)+len(routeID)+8)
	message = append(message, domain...)
	message = append(message, routeID[:]...)
	message = binary.BigEndian.AppendUint64(message, uint64(revision))

	mac := hmac.New(sha256.New, s.key[:])
	mac.Write(message)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// String redacts the key from every fmt verb that uses Stringer.
func (Signer) String() string { return "publicationtoken.Signer{key:redacted}" }

// GoString redacts the key from the %#v verb.
func (s Signer) GoString() string { return s.String() }
