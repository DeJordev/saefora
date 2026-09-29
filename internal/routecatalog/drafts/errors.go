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

// ErrNotEditable indicates a route revision whose state allows neither an
// in-place edit nor a derived draft, such as a rejected revision or public
// content that is not approved.
var ErrNotEditable = errors.New("route revision is not editable")

// ErrInvalidPointCount indicates that more than 5 evaluation points were selected.
var ErrInvalidPointCount = errors.New("draft may hold at most 5 evaluation points")

// ErrInvalidPointOrder indicates that evaluation point indices are not strictly
// increasing or contain duplicates.
var ErrInvalidPointOrder = errors.New("point indices must be strictly increasing without duplicates")

// ErrPointIndexOutOfRange indicates that a point index is outside the bounds of
// the route's GPX track.
var ErrPointIndexOutOfRange = errors.New("point index out of range for GPX track")

// ErrInvalidAltitude indicates that an editorial altitude is negative, non-finite,
// or lacks a non-blank source description.
var ErrInvalidAltitude = errors.New("editorial altitude must be finite, non-negative, and have a non-blank source")

// ErrInvalidAscent indicates that an editorial ascent is negative, non-finite,
// or lacks a non-blank source description.
var ErrInvalidAscent = errors.New("editorial ascent must be finite, non-negative, and have a non-blank source")

// ErrInvalidDuration indicates that an intended duration is not a positive integer.
var ErrInvalidDuration = errors.New("intended duration must be positive")

// ErrInvalidStatus indicates that an enumerated review status or rights basis is not recognized.
var ErrInvalidStatus = errors.New("invalid status value")

// ErrBlankField indicates that a text field was supplied as empty or whitespace only.
var ErrBlankField = errors.New("supplied text field cannot be empty or whitespace only")
