// Package galiciaboundary owns the pinned official Galicia boundaries: the
// lossless CNIG/IGN extracts of the region and of its concellos, their edition,
// their attribution and the checksum-verified load. It does not decide what being inside Galicia means;
// each consumer defines its own eligibility rule over this artifact.
package galiciaboundary

import (
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
)

//go:embed data/galicia-2026-07-28.wkb data/concellos-2026-07-28.json.gz
var boundaryFiles embed.FS

const expectedSHA256 = "a9345ff06b3ebcbfc9cad1dbcb712042fac58d55766f21fe1499fa6f8ad86af3"

// Edition identifies the official CNIG/IGN boundary edition that Load and
// Municipalities return.
const Edition = "cnig-2026-07-28"

// Attribution is the notice the CNIG/IGN licence requires for products derived
// from the boundary.
const Attribution = "Obra derivada de BDLJE CC-BY 4.0 ign.es"

// ErrUnavailable reports that a pinned boundary is missing or fails its
// checksum.
var ErrUnavailable = errors.New("pinned Galicia boundary is unavailable or corrupt")

// Load returns a fresh copy of the verified little-endian 2D MultiPolygon WKB
// in EPSG:4258 source coordinates, or ErrUnavailable.
func Load() ([]byte, error) {
	data, err := boundaryFiles.ReadFile("data/galicia-2026-07-28.wkb")
	if err != nil {
		return nil, ErrUnavailable
	}
	if err := verify(data); err != nil {
		return nil, err
	}
	return data, nil
}

func verify(data []byte) error { return verifyChecksum(data, expectedSHA256) }

func verifyChecksum(data []byte, want string) error {
	if fmt.Sprintf("%x", sha256.Sum256(data)) != want {
		return ErrUnavailable
	}
	return nil
}
