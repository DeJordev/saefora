package cartociudad

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
)

var _ locationexperience.PopulationSource = (*FindClient)(nil)

// findEntry holds the wire fields read from one find reply. The area geometry
// and address text are never decoded: the representative point and the
// population name come from their own fields.
type findEntry struct {
	ID         string   `json:"id"`
	Type       string   `json:"type"`
	Population *string  `json:"poblacion"`
	Muni       *string  `json:"muni"`
	Province   *string  `json:"province"`
	Latitude   *float64 `json:"lat"`
	Longitude  *float64 `json:"lng"`
}

// Population reads the population with exactly id through one find request
// of the fixed population type. A reply for another identifier or type, or
// one without a name or a usable representative point, is
// ErrInvalidSourceItem; a point outside Galicia is still returned, because
// eligibility is checked later. Missing municipality and province stay empty.
func (c *FindClient) Population(ctx context.Context, id string) (locationexperience.Population, error) {
	body, err := c.get(ctx, url.Values{"id": {id}, "type": {populationType}})
	if err != nil {
		return locationexperience.Population{}, err
	}
	return decodePopulation(body, id)
}

// decodePopulation rejects malformed, trailing or mistyped JSON as an
// operational failure before judging the population itself.
func decodePopulation(body []byte, id string) (locationexperience.Population, error) {
	var entry findEntry
	if err := json.Unmarshal(body, &entry); err != nil {
		return locationexperience.Population{}, fmt.Errorf("%w: invalid response", ErrFindUnavailable)
	}
	name := label(entry.Population)
	switch {
	case entry.ID != id || entry.Type != populationType:
		return locationexperience.Population{}, fmt.Errorf("%w: identity", locationexperience.ErrInvalidSourceItem)
	case name == "":
		return locationexperience.Population{}, fmt.Errorf("%w: name", locationexperience.ErrInvalidSourceItem)
	case !isPoint(entry.Latitude, entry.Longitude) || (*entry.Latitude == 0 && *entry.Longitude == 0):
		return locationexperience.Population{}, fmt.Errorf("%w: point", locationexperience.ErrInvalidSourceItem)
	}
	return locationexperience.Population{
		ID:           entry.ID,
		Name:         name,
		Municipality: label(entry.Muni),
		Province:     label(entry.Province),
		Point:        hiking.Coordinate{Latitude: *entry.Latitude, Longitude: *entry.Longitude},
	}, nil
}
