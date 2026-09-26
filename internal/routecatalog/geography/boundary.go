package geography

import (
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
)

//go:embed data/galicia-2026-07-28.wkb
var boundaryFiles embed.FS

const expectedBoundarySHA256 = "a9345ff06b3ebcbfc9cad1dbcb712042fac58d55766f21fe1499fa6f8ad86af3"

// BoundaryEdition identifies the official CNIG/IGN boundary used for route checks.
const BoundaryEdition = "cnig-2026-07-28"

var errBoundaryUnavailable = errors.New("pinned Galicia boundary is unavailable or corrupt")

func loadBoundary() ([]byte, error) {
	data, err := boundaryFiles.ReadFile("data/galicia-2026-07-28.wkb")
	if err != nil {
		return nil, errBoundaryUnavailable
	}
	if err := verifyBoundary(data); err != nil {
		return nil, errBoundaryUnavailable
	}
	return data, nil
}

func verifyBoundary(data []byte) error {
	if len(data) == 0 || fmt.Sprintf("%x", sha256.Sum256(data)) != expectedBoundarySHA256 {
		return errBoundaryUnavailable
	}
	return nil
}
