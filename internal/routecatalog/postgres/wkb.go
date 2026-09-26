package postgres

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/DeJordev/saefora/internal/routecatalog"
)

// CoordinatesToWKB encodes a slice of coordinates into WGS 84 LineString
// standard Well-Known Binary (WKB) format (little-endian, 2D).
func CoordinatesToWKB(points []routecatalog.Coordinate) []byte {
	if len(points) == 0 {
		return nil
	}
	data := make([]byte, 9+16*len(points))
	data[0] = 1 // LittleEndian
	binary.LittleEndian.PutUint32(data[1:5], 2)
	binary.LittleEndian.PutUint32(data[5:9], uint32(len(points)))
	for i, pt := range points {
		start := 9 + i*16
		binary.LittleEndian.PutUint64(data[start:start+8], math.Float64bits(pt.Longitude))
		binary.LittleEndian.PutUint64(data[start+8:start+16], math.Float64bits(pt.Latitude))
	}
	return data
}

// WKBToCoordinates decodes standard 2D LineString Well-Known Binary (WKB)
// bytes into a slice of coordinates.
func WKBToCoordinates(data []byte) ([]routecatalog.Coordinate, error) {
	if len(data) < 9 {
		return nil, fmt.Errorf("wkb too short: %d bytes", len(data))
	}

	var order binary.ByteOrder
	switch data[0] {
	case 1:
		order = binary.LittleEndian
	case 0:
		order = binary.BigEndian
	default:
		return nil, fmt.Errorf("invalid wkb byte order: %d", data[0])
	}

	geomType := order.Uint32(data[1:5])
	if geomType != 2 {
		return nil, fmt.Errorf("unsupported wkb geometry type %d, expected LineString (2)", geomType)
	}

	numPoints := int(order.Uint32(data[5:9]))
	if numPoints < 0 || len(data) < 9+numPoints*16 {
		return nil, fmt.Errorf("truncated wkb data for %d points", numPoints)
	}

	coords := make([]routecatalog.Coordinate, numPoints)
	for i := range numPoints {
		offset := 9 + i*16
		lonBits := order.Uint64(data[offset : offset+8])
		latBits := order.Uint64(data[offset+8 : offset+16])
		coords[i] = routecatalog.Coordinate{
			Longitude: math.Float64frombits(lonBits),
			Latitude:  math.Float64frombits(latBits),
		}
	}

	return coords, nil
}
