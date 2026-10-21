// Package galiciaboundary owns the pinned official Galicia boundary: the
// lossless CNIG/IGN WKB extract, its edition, its attribution and the
// checksum-verified load. It does not decide what being inside Galicia means;
// each consumer defines its own eligibility rule over this artifact.
package galiciaboundary

import (
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
)

//go:embed data/galicia-2026-07-28.wkb
var boundaryFiles embed.FS

const expectedSHA256 = "a9345ff06b3ebcbfc9cad1dbcb712042fac58d55766f21fe1499fa6f8ad86af3"

// Edition identifies the official CNIG/IGN boundary edition that Load returns.
const Edition = "cnig-2026-07-28"

// Attribution is the notice the CNIG/IGN licence requires for products derived
// from the boundary.
const Attribution = "Obra derivada de BDLJE CC-BY 4.0 ign.es"

// ErrUnavailable reports that the pinned boundary is missing or fails its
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

func verify(data []byte) error {
	if len(data) == 0 || fmt.Sprintf("%x", sha256.Sum256(data)) != expectedSHA256 {
		return ErrUnavailable
	}
	return nil
}
