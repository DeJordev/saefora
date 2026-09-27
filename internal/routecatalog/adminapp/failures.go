package adminapp

import (
	"errors"
	"fmt"
	"io"
)

// safeFailure maps one domain error category to the fixed message and exit
// status a command reports. Messages never include the error's text, so no
// wrapped cause, SQL detail, path or private value can reach the operator.
type safeFailure struct {
	category error
	status   int
	message  string
}

// reportFailure prints the first matching failure's message, or fallback as
// an operational failure with status 1 when no category matches.
func reportFailure(stderr io.Writer, err error, failures []safeFailure, fallback string) int {
	for _, f := range failures {
		if errors.Is(err, f.category) {
			fmt.Fprintf(stderr, "error: %s\n", f.message)
			return f.status
		}
	}
	fmt.Fprintf(stderr, "error: %s\n", fallback)
	return 1
}
