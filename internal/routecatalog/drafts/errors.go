package drafts

import "errors"

// ErrBlankSource indicates that the provided route source description was empty
// or contained only whitespace.
var ErrBlankSource = errors.New("source cannot be blank")

// ErrInvalidRevisionNumber indicates that the requested revision number is not
// a positive value within the stored INTEGER range.
var ErrInvalidRevisionNumber = errors.New("revision number must be between 1 and 2147483647")

// ErrNotFound indicates that no draft revision exists for the requested route
// and revision number.
var ErrNotFound = errors.New("route draft not found")
