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
		for _, maxDuration := range []*int{nil, intPtr(1), intPtr(240), intPtr(math.MaxInt32)} {
			want := cursor{after: after, limit: 37, area: area, maxDuration: maxDuration}
			token := encodeCursor(want)
			if len(token) > maxCursorLength {
				t.Fatalf("token has %d characters, over the %d bound", len(token), maxCursorLength)
			}
			got, err := decodeCursor(token)
			if err != nil {
				t.Fatalf("decode %+v: %v", want, err)
			}
			if !sameCursor(got, want) {
				t.Fatalf("decoded %+v, want %+v", got, want)
			}
		}
	}
}

func TestCursorEmitsVersionTwo(t *testing.T) {
	raw, err := base64.RawURLEncoding.DecodeString(encodeCursor(cursor{after: uuid.New(), limit: 20}))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if raw[0] != 2 {
		t.Fatalf("version = %d, want 2", raw[0])
	}
}

// The legacy tokens are literal version-1 encodings, independent of the
// current encoder, so a codec regression cannot validate itself.
func TestCursorDecodesLegacyVersionOneWithoutDuration(t *testing.T) {
	after := uuid.MustParse("6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10")
	cases := map[string]struct {
		token string
		want  cursor
	}{
		"without area": {"AW8dLB6KjExHn2FdHIwqaxAUAA", cursor{after: after, limit: 20}},
		"with area": {
			"AW8dLB6KjExHn2FdHIwqaxAUAcAimZmZmZmaQETmZmZmZmbAGszMzMzMzUBF5mZmZmZm",
			cursor{after: after, limit: 20, area: &cursorArea},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := decodeCursor(c.token)
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !sameCursor(got, c.want) {
				t.Fatalf("decoded %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestCursorDecodesNumericallyEqualAreasAsTheSameArea(t *testing.T) {
	zeroWest := Area{West: 0, South: 41.8, East: 1, North: 43.8}
	negativeZeroWest := zeroWest
	negativeZeroWest.West = math.Copysign(0, -1)
	got, err := decodeCursor(encodeCursor(cursor{after: uuid.New(), limit: 20, area: &negativeZeroWest}))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !sameArea(got.area, &zeroWest) {
		t.Fatalf("area %+v differs from %+v", got.area, zeroWest)
	}
}

func TestCursorRejectsMalformedOrInvalidTokens(t *testing.T) {
	valid := encodeCursor(cursor{after: uuid.New(), limit: 20, area: &cursorArea})
	raw, _ := base64.RawURLEncoding.DecodeString(valid)
	withDuration := encodeCursor(cursor{after: uuid.New(), limit: 20, maxDuration: intPtr(240)})
	rawWithDuration, _ := base64.RawURLEncoding.DecodeString(withDuration)
	mutate := func(raw []byte, change func([]byte) []byte) string {
		return base64.RawURLEncoding.EncodeToString(change(append([]byte(nil), raw...)))
	}
	mutated := func(change func([]byte) []byte) string { return mutate(raw, change) }
	mutatedDuration := func(change func([]byte) []byte) string { return mutate(rawWithDuration, change) }
	durationAt := len(rawWithDuration) - 4
	cases := map[string]string{
		"empty":               "",
		"not base64url":       "!!!!",
		"padded":              valid + "=",
		"overlong":            strings.Repeat("A", maxCursorLength+1),
		"version zero":        mutated(func(b []byte) []byte { b[0] = 0; return b }),
		"unsupported version": mutated(func(b []byte) []byte { b[0] = 3; return b }),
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
		"missing duration flag":     mutated(func(b []byte) []byte { return b[:len(b)-1] }),
		"unknown duration flag":     mutated(func(b []byte) []byte { b[len(b)-1] = 2; return b }),
		"duration after flag zero":  mutated(func(b []byte) []byte { return append(b, 0, 0, 0, 1) }),
		"truncated duration":        mutatedDuration(func(b []byte) []byte { return b[:len(b)-1] }),
		"trailing duration data":    mutatedDuration(func(b []byte) []byte { return append(b, 0) }),
		"duration zero":             mutatedDuration(func(b []byte) []byte { putDuration(b[durationAt:], 0); return b }),
		"duration above int32":      mutatedDuration(func(b []byte) []byte { putDuration(b[durationAt:], 1<<31); return b }),
		"maximum unsigned duration": mutatedDuration(func(b []byte) []byte { putDuration(b[durationAt:], math.MaxUint32); return b }),
		"version one with duration": mutatedDuration(func(b []byte) []byte { b[0] = 1; return b }),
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

func putDuration(b []byte, minutes uint32) {
	binary.BigEndian.PutUint32(b, minutes)
}

func sameCursor(a, b cursor) bool {
	if a.after != b.after || a.limit != b.limit || !sameArea(a.area, b.area) {
		return false
	}
	if a.maxDuration == nil || b.maxDuration == nil {
		return a.maxDuration == nil && b.maxDuration == nil
	}
	return *a.maxDuration == *b.maxDuration
}

func intPtr(v int) *int { return &v }
