package ngbe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
)

const maxIDLength = 20

var (
	// ErrInvalidIdentifier means the identifier is not 1–20 ASCII digits, so
	// no request is made: nothing but a plain item number reaches the path.
	ErrInvalidIdentifier = errors.New("invalid ngbe identifier")
	// ErrInvalidItem means a well-formed reply lacks a usable feature: another
	// identifier, a blank code or name, or anything but one finite WGS 84
	// point. Whether the code is a permitted class is decided by the caller.
	// It matches locationexperience.ErrInvalidSourceItem.
	ErrInvalidItem error = &sourceItemError{"invalid ngbe item", locationexperience.ErrInvalidSourceItem}
)

// sourceItemError is a semantic item outcome that keeps its ngbe message
// while matching the shared source-item port error it unwraps to.
type sourceItemError struct {
	message string
	outcome error
}

func (e *sourceItemError) Error() string { return e.message }

func (e *sourceItemError) Unwrap() error { return e.outcome }

// itemFeature holds the wire fields read from one item, as recorded for
// NGBE 55117 on 2026-11-02. Links and other properties are ignored, so no
// URL from the reply is ever followed.
type itemFeature struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	Properties struct {
		Code string `json:"codigo_ngbe"`
		Name string `json:"etiqueta"`
	} `json:"properties"`
	Geometry *struct {
		Type string `json:"type"`
		// Coordinates are GeoJSON longitude, latitude.
		Coordinates []*float64 `json:"coordinates"`
	} `json:"geometry"`
}

// Item reads the official item id. An absent item is ErrItemNotFound, so the
// caller counts it as a failed lookup rather than as an exclusion.
func (c *Client) Item(ctx context.Context, id string) (locationexperience.NGBEItem, error) {
	if !isNumericID(id) {
		return locationexperience.NGBEItem{}, ErrInvalidIdentifier
	}
	body, err := c.get(ctx, id)
	if err != nil {
		return locationexperience.NGBEItem{}, err
	}
	var feature itemFeature
	if err := json.Unmarshal(body, &feature); err != nil {
		return locationexperience.NGBEItem{}, fmt.Errorf("%w: invalid response", ErrUnavailable)
	}
	return itemOf(id, feature)
}

func itemOf(id string, feature itemFeature) (locationexperience.NGBEItem, error) {
	code := strings.TrimSpace(feature.Properties.Code)
	name := strings.TrimSpace(feature.Properties.Name)
	point, usable := pointOf(feature)
	if feature.Type != "Feature" || feature.ID != id || code == "" || name == "" || !usable {
		return locationexperience.NGBEItem{}, ErrInvalidItem
	}
	return locationexperience.NGBEItem{ID: id, Code: code, Name: name, Point: point}, nil
}

func pointOf(feature itemFeature) (hiking.Coordinate, bool) {
	geometry := feature.Geometry
	if geometry == nil || geometry.Type != "Point" || len(geometry.Coordinates) != 2 {
		return hiking.Coordinate{}, false
	}
	longitude, latitude := geometry.Coordinates[0], geometry.Coordinates[1]
	if longitude == nil || latitude == nil || math.Abs(*latitude) > 90 || math.Abs(*longitude) > 180 {
		return hiking.Coordinate{}, false
	}
	return hiking.Coordinate{Latitude: *latitude, Longitude: *longitude}, true
}

func isNumericID(id string) bool {
	if id == "" || len(id) > maxIDLength {
		return false
	}
	return !strings.ContainsFunc(id, func(r rune) bool { return r < '0' || r > '9' })
}
