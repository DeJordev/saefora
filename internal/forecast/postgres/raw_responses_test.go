package postgres

import (
	"bytes"
	"testing"
)

func TestCompressRawResponseRoundTripsExactBytes(t *testing.T) {
	tests := map[string][]byte{
		"typical JSON body": []byte(`{"type":"FeatureCollection","features":[]}`),
		"single byte":       {0x01},
		"binary content":    {0x00, 0xff, 0x10, 0x00, 0xff},
	}

	gzipMagic := []byte{0x1f, 0x8b}

	for name, original := range tests {
		t.Run(name, func(t *testing.T) {
			compressed, err := compressRawResponse(original)
			if err != nil {
				t.Fatalf("compress: %v", err)
			}
			if !bytes.HasPrefix(compressed, gzipMagic) {
				t.Fatalf("expected gzip-compressed output, got %v", compressed)
			}

			decompressed, err := decompressRawResponse(compressed)
			if err != nil {
				t.Fatalf("decompress: %v", err)
			}
			if !bytes.Equal(decompressed, original) {
				t.Fatalf("expected round-trip to return the exact original bytes, got %v want %v", decompressed, original)
			}
		})
	}
}

func TestDecompressRawResponseRejectsCorruptInput(t *testing.T) {
	tests := map[string][]byte{
		"empty input":      {},
		"truncated header": {0x1f},
		"not gzip at all":  []byte("not gzip data"),
	}

	for name, corrupt := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := decompressRawResponse(corrupt); err == nil {
				t.Fatalf("expected corrupt input to be rejected")
			}
		})
	}
}
