package forecast

import "errors"

// ErrInvalidPoint reports point-query coordinates that cannot be normalized.
var ErrInvalidPoint = errors.New("forecast: invalid point")

// PointGridCell identifies one cell in the global 500 m EPSG:25829 grid.
// Center is the cell centre transformed back to WGS 84 for provider requests.
type PointGridCell struct {
	EastingIndex  int64
	NorthingIndex int64
	Center        Point
}

// ValidatePointInput rejects non-finite or out-of-range WGS 84 coordinates
// before any database I/O. The returned error does not include the input.
func ValidatePointInput(point Point) error {
	if !(point.Latitude >= -90 && point.Latitude <= 90) {
		return ErrInvalidPoint
	}
	if !(point.Longitude >= -180 && point.Longitude <= 180) {
		return ErrInvalidPoint
	}
	return nil
}
