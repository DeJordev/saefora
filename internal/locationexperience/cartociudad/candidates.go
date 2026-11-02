package cartociudad

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
)

const (
	// sourceLimit is the documented default candidate maximum.
	sourceLimit = 35
	// excludedTypes leaves only poblacion and ngbe. The community filter is
	// not sent: it was observed to be unreliable.
	excludedTypes = "municipio,callejero,carretera,portal,toponimo,expendeduria," +
		"punto_recarga_electrica,provincia,comunidad autonoma,codpost,refcatastral"

	populationType = "poblacion"
	ngbeType       = "ngbe"
	ngbeIDPrefix   = "ngbe_"
	maxIDLength    = 20
)

// typeMaximum is the documented number of entries the source returns per
// type. Reaching it means more matches may exist.
var typeMaximum = map[string]int{populationType: 2, ngbeType: 3}

// provinceFilter maps each searched province to its source label.
var provinceFilter = map[locationexperience.SearchProvince]string{
	locationexperience.ProvinceACoruna:    "A Coruña",
	locationexperience.ProvinceLugo:       "Lugo",
	locationexperience.ProvinceOurense:    "Ourense",
	locationexperience.ProvincePontevedra: "Pontevedra",
}

// candidateEntry holds the wire fields read from one candidate. address and
// tip_via are deliberately ignored: they never classify or name a result.
type candidateEntry struct {
	ID         string   `json:"id"`
	Type       string   `json:"type"`
	Population *string  `json:"poblacion"`
	Muni       *string  `json:"muni"`
	Province   *string  `json:"province"`
	Latitude   *float64 `json:"lat"`
	Longitude  *float64 `json:"lng"`
}

// Candidates reads the population and NGBE candidates of one province in
// source order. Other types are dropped. An unusable entry, or a type that
// reaches its documented maximum, marks the batch as possibly incomplete;
// entries beyond a maximum are left out. Population placeholder points are
// never returned, and NGBE names stay empty for the official item to supply.
func (c *Client) Candidates(ctx context.Context, text locationexperience.SearchText, province locationexperience.SearchProvince) (locationexperience.CandidateBatch, error) {
	filter, known := provinceFilter[province]
	if !known {
		return locationexperience.CandidateBatch{}, fmt.Errorf("%w: unknown province", ErrUnavailable)
	}
	body, err := c.get(ctx, url.Values{
		"q":                {text.Value()},
		"limit":            {strconv.Itoa(sourceLimit)},
		"provincia_filter": {filter},
		"no_process":       {excludedTypes},
	})
	if err != nil {
		return locationexperience.CandidateBatch{}, err
	}
	return decodeCandidates(body)
}

// decodeCandidates validates the whole document before decoding only the
// requested maximum. A truncated tail cannot hide malformed or trailing JSON,
// and an oversized array never allocates a slice for every source entry.
func decodeCandidates(body []byte) (locationexperience.CandidateBatch, error) {
	if !json.Valid(body) {
		return locationexperience.CandidateBatch{}, fmt.Errorf("%w: invalid response", ErrUnavailable)
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('[') {
		return locationexperience.CandidateBatch{}, fmt.Errorf("%w: invalid response", ErrUnavailable)
	}
	entries := make([]candidateEntry, 0, sourceLimit)
	for decoder.More() && len(entries) < sourceLimit {
		var entry candidateEntry
		if err := decoder.Decode(&entry); err != nil {
			return locationexperience.CandidateBatch{}, fmt.Errorf("%w: invalid response", ErrUnavailable)
		}
		entries = append(entries, entry)
	}
	batch := batchOf(entries)
	batch.MayBeIncomplete = batch.MayBeIncomplete || decoder.More()
	return batch, nil
}

func batchOf(entries []candidateEntry) locationexperience.CandidateBatch {
	batch := locationexperience.CandidateBatch{Candidates: []locationexperience.SourceCandidate{}}
	seen := map[string]int{}
	for _, entry := range entries {
		maximum, permitted := typeMaximum[entry.Type]
		if !permitted {
			if !slices.Contains(strings.Split(excludedTypes, ","), entry.Type) {
				batch.MayBeIncomplete = true
			}
			continue
		}
		seen[entry.Type]++
		if seen[entry.Type] >= maximum {
			batch.MayBeIncomplete = true
		}
		if seen[entry.Type] > maximum {
			continue
		}
		candidate, usable := candidateOf(entry)
		if !usable {
			batch.MayBeIncomplete = true
			continue
		}
		batch.Candidates = append(batch.Candidates, candidate)
	}
	return batch
}

func candidateOf(entry candidateEntry) (locationexperience.SourceCandidate, bool) {
	if entry.Type == populationType {
		return populationOf(entry)
	}
	return ngbeOf(entry)
}

// populationOf keeps the source name and drops the 0,0 placeholder point.
func populationOf(entry candidateEntry) (locationexperience.SourceCandidate, bool) {
	name := label(entry.Population)
	if !isNumericID(entry.ID) || name == "" {
		return locationexperience.SourceCandidate{}, false
	}
	return locationexperience.SourceCandidate{
		Source:       locationexperience.SourceCartoCiudadPopulation,
		ID:           entry.ID,
		Name:         name,
		Municipality: label(entry.Muni),
		Province:     label(entry.Province),
	}, true
}

// ngbeOf keeps the numeric NGBE identifier and the source point, which the
// official item must later confirm.
func ngbeOf(entry candidateEntry) (locationexperience.SourceCandidate, bool) {
	id, prefixed := strings.CutPrefix(entry.ID, ngbeIDPrefix)
	if !prefixed || !isNumericID(id) || !isPoint(entry.Latitude, entry.Longitude) {
		return locationexperience.SourceCandidate{}, false
	}
	return locationexperience.SourceCandidate{
		Source:       locationexperience.SourceNGBE,
		ID:           id,
		Municipality: label(entry.Muni),
		Province:     label(entry.Province),
		Point:        &hiking.Coordinate{Latitude: *entry.Latitude, Longitude: *entry.Longitude},
	}, true
}

func isNumericID(id string) bool {
	if id == "" || len(id) > maxIDLength {
		return false
	}
	return !strings.ContainsFunc(id, func(r rune) bool { return r < '0' || r > '9' })
}

func isPoint(latitude, longitude *float64) bool {
	if latitude == nil || longitude == nil {
		return false
	}
	return math.Abs(*latitude) <= 90 && math.Abs(*longitude) <= 180
}

func label(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
