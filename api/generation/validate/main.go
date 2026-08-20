// Command validate reports whether the source OpenAPI contract is a valid
// OpenAPI document.
//
// The code generators only reject documents they cannot load, so they accept
// contracts that violate the specification. Contract validity therefore needs
// its own gate ahead of generation.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/getkin/kin-openapi/openapi3"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: validate <openapi-document>")
		os.Exit(2)
	}

	if err := validate(context.Background(), os.Args[1]); err != nil {
		fmt.Fprintf(os.Stderr, "invalid OpenAPI contract: %v\n", err)
		os.Exit(1)
	}
}

// validate loads the document at path and reports the first way it violates
// the OpenAPI specification. External references are rejected so the contract
// stays self-contained and generation stays reproducible.
func validate(ctx context.Context, path string) error {
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false

	document, err := loader.LoadFromFile(path)
	if err != nil {
		return fmt.Errorf("load %s: %w", path, err)
	}
	if err := document.Validate(ctx); err != nil {
		return fmt.Errorf("validate %s: %w", path, err)
	}
	return nil
}
