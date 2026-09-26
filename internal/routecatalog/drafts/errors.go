package drafts

import "errors"

// ErrBlankSource indicates that the provided route source description was empty
// or contained only whitespace.
var ErrBlankSource = errors.New("source cannot be blank")

// ErrInvalidRevisionNumber indicates that the requested revision number is not
// greater than zero.
var ErrInvalidRevisionNumber = errors.New("revision number must be greater than zero")

// ErrNotFound indicates that no draft revision exists for the requested route
// and revision number.
var ErrNotFound = errors.New("route draft not found")
