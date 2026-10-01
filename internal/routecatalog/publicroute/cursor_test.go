package publicroute

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/google/uuid"
)

var cursorArea = Area{West: -9.3, South: 41.8, East: -6.7, North: 43.8}

func TestCursorRoundTripsItsTraversalState(t *testing.T) {
	after := uuid.MustParse("6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10")
	for _, area := range []*Area{nil, &cursorArea} {
		want := cursor{after: after, limit: 37, area: area}
		token := encodeCursor(want)
		if len(token) > maxCursorLength {
			t.Fatalf("token has %d characters, over the %d bound", len(token), maxCursorLength)
		}
		got, err := decodeCursor(token)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got.after != want.after || got.limit != want.limit || !sameArea(got.area, want.area) {
			t.Fatalf("decoded %+v, want %+v", got, want)
		}
	}
}

func TestCursorRejectsMalformedOrInvalidTokens(t *testing.T) {
	valid := encodeCursor(cursor{after: uuid.New(), limit: 20, area: &cursorArea})
	raw, _ := base64.RawURLEncoding.DecodeString(valid)
	mutated := func(mutate func([]byte) []byte) string {
		return base64.RawURLEncoding.EncodeToString(mutate(append([]byte(nil), raw...)))
	}
	cases := map[string]string{
		"empty":               "",
		"not base64url":       "!!!!",
		"padded":              valid + "=",
		"overlong":            strings.Repeat("A", maxCursorLength+1),
		"unsupported version": mutated(func(b []byte) []byte { b[0] = 2; return b }),
		"truncated":           mutated(func(b []byte) []byte { return b[:len(b)-1] }),
		"trailing data":       mutated(func(b []byte) []byte { return append(b, 0) }),
		"limit zero":          mutated(func(b []byte) []byte { b[17] = 0; return b }),
		"limit above maximum": mutated(func(b []byte) []byte { b[17] = 101; return b }),
		"unknown area flag":   mutated(func(b []byte) []byte { b[18] = 2; return b }),
		"reversed area": mutated(func(b []byte) []byte {
			copy(b[19:27], b[35:43])
			return b
		}),
		"area without flag": mutated(func(b []byte) []byte { b[18] = 0; return b }),
		"non-finite area": mutated(func(b []byte) []byte {
			putFloat(b[19:27], math.NaN())
			return b
		}),
	}
	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := decodeCursor(token); !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("err = %v, want ErrInvalidRequest", err)
			}
		})
	}
}

func TestCursorRejectsNonCanonicalEncoding(t *testing.T) {
	valid := encodeCursor(cursor{after: uuid.New(), limit: 20})
	// The last character carries unused low bits; setting them must not
	// produce a second accepted spelling of the same token.
	last := strings.IndexByte(base64URLAlphabet, valid[len(valid)-1])
	altered := valid[:len(valid)-1] + string(base64URLAlphabet[last|1])
	if altered == valid {
		altered = valid[:len(valid)-1] + string(base64URLAlphabet[last|2])
	}
	if _, err := decodeCursor(altered); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("err = %v, want ErrInvalidRequest", err)
	}
}

const base64URLAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

func putFloat(b []byte, v float64) {
	binary.BigEndian.PutUint64(b, math.Float64bits(v))
}
