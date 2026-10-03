package publicroute

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/google/uuid"
)

// A cursor token is the unpadded base64url encoding of a fixed binary layout:
// version byte, 16-byte last route id, page-size byte, area flag byte and,
// when the flag is 1, the area's west, south, east and north as big-endian
// IEEE 754 doubles. Version 2 appends a duration flag byte and, when that
// flag is 1, the maximum duration in minutes as a big-endian uint32 within
// 1..math.MaxInt32. Version 1, which predates the duration, still decodes
// as a cursor without one. A token carries only public traversal state and
// grants nothing: the eligibility predicate always comes from the request.
const (
	legacyCursorVersion  = 1
	cursorVersion        = 2
	maxCursorLength      = 1024
	cursorHeaderLength   = 1 + 16 + 1 + 1
	cursorAreaLength     = 4 * 8
	cursorDurationLength = 4
	cursorWithoutArea    = 0
	cursorWithArea       = 1
	cursorWithoutMax     = 0
	cursorWithMax        = 1
	cursorLimitOffset    = 17
	cursorAreaFlagIndex  = 18
)

var cursorEncoding = base64.RawURLEncoding.Strict()

// cursor is the traversal state a continuation token records.
type cursor struct {
	after       uuid.UUID
	limit       int
	area        *Area
	maxDuration *int
}

func encodeCursor(c cursor) string {
	raw := make([]byte, cursorHeaderLength, cursorHeaderLength+cursorAreaLength+1+cursorDurationLength)
	raw[0] = cursorVersion
	copy(raw[1:cursorLimitOffset], c.after[:])
	raw[cursorLimitOffset] = byte(c.limit)
	if c.area != nil {
		raw[cursorAreaFlagIndex] = cursorWithArea
		for _, v := range []float64{c.area.West, c.area.South, c.area.East, c.area.North} {
			raw = binary.BigEndian.AppendUint64(raw, math.Float64bits(v))
		}
	}
	if c.maxDuration == nil {
		raw = append(raw, cursorWithoutMax)
	} else {
		raw = append(raw, cursorWithMax)
		raw = binary.BigEndian.AppendUint32(raw, uint32(*c.maxDuration))
	}
	return cursorEncoding.EncodeToString(raw)
}

// decodeCursor parses token and validates its structure and values; every
// failure is ErrInvalidRequest without the decoding detail.
func decodeCursor(token string) (cursor, error) {
	raw, err := decodeCursorBytes(token)
	if err != nil {
		return cursor{}, err
	}
	c := cursor{limit: int(raw[cursorLimitOffset])}
	copy(c.after[:], raw[1:cursorLimitOffset])
	if c.limit < 1 || c.limit > maxPageSize {
		return cursor{}, fmt.Errorf("%w: cursor page size", ErrInvalidRequest)
	}
	area, rest, err := decodeCursorArea(raw)
	if err != nil {
		return cursor{}, err
	}
	c.area = area
	if raw[0] == legacyCursorVersion {
		if len(rest) != 0 {
			return cursor{}, fmt.Errorf("%w: cursor layout", ErrInvalidRequest)
		}
		return c, nil
	}
	c.maxDuration, err = decodeCursorDuration(rest)
	if err != nil {
		return cursor{}, err
	}
	return c, nil
}

// decodeCursorBytes decodes the bounded, canonical token text and requires a
// complete header of a supported version.
func decodeCursorBytes(token string) ([]byte, error) {
	if len(token) == 0 || len(token) > maxCursorLength {
		return nil, fmt.Errorf("%w: cursor length", ErrInvalidRequest)
	}
	raw, err := cursorEncoding.DecodeString(token)
	if err != nil || len(raw) < cursorHeaderLength ||
		(raw[0] != legacyCursorVersion && raw[0] != cursorVersion) {
		return nil, fmt.Errorf("%w: cursor encoding", ErrInvalidRequest)
	}
	return raw, nil
}

// decodeCursorArea reads the optional area that follows the header, requiring
// the length its flag implies and a valid box, and returns the bytes after it.
func decodeCursorArea(raw []byte) (*Area, []byte, error) {
	switch {
	case raw[cursorAreaFlagIndex] == cursorWithoutArea:
		return nil, raw[cursorHeaderLength:], nil
	case raw[cursorAreaFlagIndex] == cursorWithArea && len(raw) >= cursorHeaderLength+cursorAreaLength:
		var v [4]float64
		for i := range v {
			v[i] = math.Float64frombits(binary.BigEndian.Uint64(raw[cursorHeaderLength+8*i:]))
		}
		area := Area{West: v[0], South: v[1], East: v[2], North: v[3]}
		if !area.valid() {
			return nil, nil, fmt.Errorf("%w: cursor area", ErrInvalidRequest)
		}
		return &area, raw[cursorHeaderLength+cursorAreaLength:], nil
	default:
		return nil, nil, fmt.Errorf("%w: cursor layout", ErrInvalidRequest)
	}
}

// decodeCursorDuration reads the version-2 duration flag and optional maximum,
// which must be exactly the remaining bytes.
func decodeCursorDuration(rest []byte) (*int, error) {
	switch {
	case len(rest) == 1 && rest[0] == cursorWithoutMax:
		return nil, nil
	case len(rest) == 1+cursorDurationLength && rest[0] == cursorWithMax:
		minutes := binary.BigEndian.Uint32(rest[1:])
		if minutes < 1 || minutes > math.MaxInt32 {
			return nil, fmt.Errorf("%w: cursor duration", ErrInvalidRequest)
		}
		maxDuration := int(minutes)
		return &maxDuration, nil
	default:
		return nil, fmt.Errorf("%w: cursor layout", ErrInvalidRequest)
	}
}
