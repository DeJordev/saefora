package main

import (
	"context"
	"strings"
	"testing"
)

// contractPath locates the source contract relative to this command's directory.
const contractPath = "../../openapi.yaml"

func TestValidateAcceptsTheSourceContract(t *testing.T) {
	if err := validate(context.Background(), contractPath); err != nil {
		t.Fatalf("expected the source contract to validate, got %v", err)
	}
}

func TestValidateRejectsInvalidDocuments(t *testing.T) {
	tests := []struct {
		name     string
		document string
		want     string
	}{
		{
			name:     "missing info version",
			document: "testdata/missing-info-version.yaml",
			want:     "version",
		},
		{
			name:     "missing response description",
			document: "testdata/missing-response-description.yaml",
			want:     "description",
		},
		{
			name:     "dangling schema reference",
			document: "testdata/dangling-reference.yaml",
			want:     "AbsentSchema",
		},
		{
			name:     "absent document",
			document: "testdata/absent.yaml",
			want:     "load",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validate(context.Background(), test.document)
			if err == nil {
				t.Fatal("expected a validation error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected an error naming %q, got %v", test.want, err)
			}
		})
	}
}
