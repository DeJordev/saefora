package publicationtoken_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

// vectorKey is synthetic public test material: bytes 0x00 through 0x1f.
func vectorKey() [publicationtoken.KeySize]byte {
	var key [publicationtoken.KeySize]byte
	for i := range key {
		key[i] = byte(i)
	}
	return key
}

var vectorRoute = uuid.MustParse("6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10")

func mustToken(t *testing.T, s publicationtoken.Signer, route uuid.UUID, revision publicroute.RevisionID) string {
	t.Helper()
	token, err := s.Token(route, revision)
	if err != nil {
		t.Fatalf("Token(%s, %d): %v", route, revision, err)
	}
	return token
}

func TestTokenMatchesIndependentVector(t *testing.T) {
	// Calculated independently with Python's hmac and hashlib.
	const want = "P5aKjvKlT1sjHvduj6S9giabpB2jNz3CSRKf2lfnAGY"
	got := mustToken(t, publicationtoken.NewSigner(vectorKey()), vectorRoute, 1)
	if got != want {
		t.Fatalf("token = %q, want %q", got, want)
	}
}

func TestTokenUsesExactFraming(t *testing.T) {
	key := vectorKey()
	revision := publicroute.RevisionID(math.MaxInt64)

	message := []byte("saefora:route-publication:v1\x00")
	message = append(message, vectorRoute[:]...)
	message = binary.BigEndian.AppendUint64(message, uint64(revision))
	mac := hmac.New(sha256.New, key[:])
	mac.Write(message)
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	got := mustToken(t, publicationtoken.NewSigner(key), vectorRoute, revision)
	if got != want {
		t.Fatalf("token = %q, want %q", got, want)
	}
	if len(got) != 43 || strings.ContainsAny(got, "+/=") {
		t.Fatalf("token %q is not 43 unpadded URL-safe characters", got)
	}
}

func TestTokenIsStableAcrossSignerReconstruction(t *testing.T) {
	first := mustToken(t, publicationtoken.NewSigner(vectorKey()), vectorRoute, 7)
	second := mustToken(t, publicationtoken.NewSigner(vectorKey()), vectorRoute, 7)
	if first != second {
		t.Fatalf("reconstructed signer token %q differs from %q", second, first)
	}
}

func TestTokenChangesWithRouteRevisionAndKey(t *testing.T) {
	signer := publicationtoken.NewSigner(vectorKey())
	base := mustToken(t, signer, vectorRoute, 1)

	otherKey := vectorKey()
	otherKey[publicationtoken.KeySize-1] ^= 0x01
	otherRoute := vectorRoute
	otherRoute[15] ^= 0x01

	tests := []struct {
		name  string
		token string
	}{
		{"route", mustToken(t, signer, otherRoute, 1)},
		{"revision", mustToken(t, signer, vectorRoute, 2)},
		{"key", mustToken(t, publicationtoken.NewSigner(otherKey), vectorRoute, 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.token == base {
				t.Fatalf("token unchanged after changing %s: %q", tt.name, base)
			}
		})
	}
}

func TestTokenRejectsNonPositiveRevision(t *testing.T) {
	signer := publicationtoken.NewSigner(vectorKey())
	for _, revision := range []publicroute.RevisionID{0, -1, math.MinInt64} {
		t.Run(fmt.Sprint(revision), func(t *testing.T) {
			token, err := signer.Token(vectorRoute, revision)
			if !errors.Is(err, publicationtoken.ErrInvalidRevision) {
				t.Fatalf("error = %v, want ErrInvalidRevision", err)
			}
			if token != "" {
				t.Fatalf("token = %q, want none", token)
			}
		})
	}
}

func TestSignerIgnoresLaterChangesToCallerKey(t *testing.T) {
	key := vectorKey()
	signer := publicationtoken.NewSigner(key)
	want := mustToken(t, signer, vectorRoute, 1)

	key[0] ^= 0xff
	if got := mustToken(t, signer, vectorRoute, 1); got != want {
		t.Fatalf("token after mutating caller key = %q, want %q", got, want)
	}
}

func TestSignerNeverFormatsKey(t *testing.T) {
	key := vectorKey()
	signer := publicationtoken.NewSigner(key)
	keyBytes := fmt.Sprint(key[:])
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x"} {
		got := fmt.Sprintf(verb, signer)
		if strings.Contains(got, keyBytes) || strings.Contains(got, "1c1d1e1f") || strings.Contains(got, "28 29 30 31") {
			t.Fatalf("%s formatted signer exposes key: %q", verb, got)
		}
	}
}

func TestSignerIsSafeForConcurrentReuse(t *testing.T) {
	signer := publicationtoken.NewSigner(vectorKey())
	want := mustToken(t, signer, vectorRoute, 1)

	const workers = 16
	tokens := make(chan string, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			token, err := signer.Token(vectorRoute, 1)
			if err != nil {
				token = err.Error()
			}
			tokens <- token
		}()
	}
	wg.Wait()
	close(tokens)

	for got := range tokens {
		if got != want {
			t.Fatalf("concurrent token = %q, want %q", got, want)
		}
	}
}
