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
// IEEE 754 doubles. It carries only public traversal state and grants
// nothing: the eligibility predicate always comes from the request.
const (
	cursorVersion       = 1
	maxCursorLength     = 1024
	cursorHeaderLength  = 1 + 16 + 1 + 1
	cursorAreaLength    = 4 * 8
	cursorWithoutArea   = 0
	cursorWithArea      = 1
	cursorLimitOffset   = 17
	cursorAreaFlagIndex = 18
)

var cursorEncoding = base64.RawURLEncoding.Strict()

// cursor is the traversal state a continuation token records.
type cursor struct {
	after uuid.UUID
	limit int
	area  *Area
}

func encodeCursor(c cursor) string {
	raw := make([]byte, cursorHeaderLength, cursorHeaderLength+cursorAreaLength)
	raw[0] = cursorVersion
	copy(raw[1:cursorLimitOffset], c.after[:])
	raw[cursorLimitOffset] = byte(c.limit)
	if c.area != nil {
		raw[cursorAreaFlagIndex] = cursorWithArea
		for _, v := range []float64{c.area.West, c.area.South, c.area.East, c.area.North} {
			raw = binary.BigEndian.AppendUint64(raw, math.Float64bits(v))
		}
	}
	return cursorEncoding.EncodeToString(raw)
}

// decodeCursor parses token and validates its structure and values; every
// failure is ErrInvalidRequest without the decoding detail.
func decodeCursor(token string) (cursor, error) {
	if len(token) == 0 || len(token) > maxCursorLength {
		return cursor{}, fmt.Errorf("%w: cursor length", ErrInvalidRequest)
	}
	raw, err := cursorEncoding.DecodeString(token)
	if err != nil || len(raw) < cursorHeaderLength || raw[0] != cursorVersion {
		return cursor{}, fmt.Errorf("%w: cursor encoding", ErrInvalidRequest)
	}
	c := cursor{limit: int(raw[cursorLimitOffset])}
	copy(c.after[:], raw[1:cursorLimitOffset])
	if c.limit < 1 || c.limit > maxPageSize {
		return cursor{}, fmt.Errorf("%w: cursor page size", ErrInvalidRequest)
	}
	area, err := decodeCursorArea(raw)
	if err != nil {
		return cursor{}, err
	}
	c.area = area
	return c, nil
}

// decodeCursorArea reads the optional area that follows the header, requiring
// the length its flag implies and a valid box.
func decodeCursorArea(raw []byte) (*Area, error) {
	switch {
	case raw[cursorAreaFlagIndex] == cursorWithoutArea && len(raw) == cursorHeaderLength:
		return nil, nil
	case raw[cursorAreaFlagIndex] == cursorWithArea && len(raw) == cursorHeaderLength+cursorAreaLength:
		area := Area{
			West:  getFloat(raw[19:27]),
			South: getFloat(raw[27:35]),
			East:  getFloat(raw[35:43]),
			North: getFloat(raw[43:51]),
		}
		if !area.valid() {
			return nil, fmt.Errorf("%w: cursor area", ErrInvalidRequest)
		}
		return &area, nil
	default:
		return nil, fmt.Errorf("%w: cursor layout", ErrInvalidRequest)
	}
}

func getFloat(b []byte) float64 {
	return math.Float64frombits(binary.BigEndian.Uint64(b))
}
