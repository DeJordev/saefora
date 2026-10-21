package galiciaboundary

import (
	"errors"
	"testing"
)

func TestLoadReturnsTheVerifiedPinnedBoundary(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if err := verify(data); err != nil {
		t.Fatalf("Load() returned unverified data: %v", err)
	}
}

func TestVerifyRejectsMissingOrCorruptData(t *testing.T) {
	for name, data := range map[string][]byte{
		"missing": nil,
		"corrupt": []byte("not the pinned Galicia boundary"),
	} {
		t.Run(name, func(t *testing.T) {
			if err := verify(data); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("verify() error = %v, want ErrUnavailable", err)
			}
		})
	}
}
