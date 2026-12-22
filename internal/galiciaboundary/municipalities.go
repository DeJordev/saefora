package galiciaboundary

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"sync"
)

const municipalitiesSHA256 = "67b2727d5c39775e88d2ee3fa69bd267001d47958aef7f5068044a4aba6458d1"

// Municipality is one Galician concello of the pinned edition.
type Municipality struct {
	// Code is the official five-digit INE code; its first two digits identify
	// the province.
	Code string `json:"code"`
	// Name and Province are the official toponyms, never translated.
	Name     string `json:"name"`
	Province string `json:"province"`
	// WKB is a little-endian 2D MultiPolygon in EPSG:4258 source coordinates.
	WKB []byte `json:"wkb"`
}

// Municipalities returns a fresh copy of the 313 verified concellos ordered by
// code, or ErrUnavailable. It decodes several megabytes on every call, so load
// it only when there is work that needs it.
func Municipalities() ([]Municipality, error) {
	data, err := boundaryFiles.ReadFile("data/concellos-2026-07-28.json.gz")
	if err != nil {
		return nil, ErrUnavailable
	}
	if err := verifyChecksum(data, municipalitiesSHA256); err != nil {
		return nil, err
	}
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, ErrUnavailable
	}
	text, err := io.ReadAll(reader)
	closeErr := reader.Close()
	if err != nil || closeErr != nil {
		return nil, ErrUnavailable
	}
	var municipalities []Municipality
	if err := json.Unmarshal(text, &municipalities); err != nil {
		return nil, ErrUnavailable
	}
	return municipalities, nil
}

var concellos = sync.OnceValues(func() (map[string]Municipality, error) {
	municipalities, err := Municipalities()
	if err != nil {
		return nil, err
	}
	byCode := make(map[string]Municipality, len(municipalities))
	for _, m := range municipalities {
		m.WKB = nil
		byCode[m.Code] = m
	}
	return byCode, nil
})

// Concello returns the code and toponyms of one concello, without its geometry,
// and whether the pinned edition has it. The names are decoded once and kept.
func Concello(code string) (Municipality, bool, error) {
	byCode, err := concellos()
	if err != nil {
		return Municipality{}, false, err
	}
	municipality, found := byCode[code]
	return municipality, found, nil
}
