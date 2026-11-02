// Package ngbeclassification decides whether an official NGBE class code
// belongs to a family that may name a place for location consultation. It
// judges only the exact code, never a name, label, address or province, and
// is pure: it performs no I/O and keeps no state.
package ngbeclassification

import (
	"slices"
	"strings"
)

// Class is the classification of one NGBE class code. The zero value is
// Unknown, so an unclassified code is never treated as permitted.
type Class int

const (
	// Unknown is a code outside the documented families or not of their
	// dotted decimal shape.
	Unknown Class = iota
	// Permitted is a code in a family whose names may be offered.
	Permitted
	// Excluded is a code in a documented family whose names are never
	// offered: a known answer, not a lost one.
	Excluded
)

// maxCodeLevels is the deepest documented NGBE class code, as in 2.1.8.
const maxCodeLevels = 3

// Code family prefixes from Annex II of the official NGBE memoria. A
// well-formed code belongs to a family when it starts with its prefix, so it
// extends the family by at least one level.
var (
	permittedFamilies = []string{"2.1.", "4.", "5.", "6."}
	excludedFamilies  = []string{"1.", "2.2.", "2.3.", "3."}
)

// Classify returns the class of an exact code: one to maxCodeLevels
// dot-separated ASCII decimal levels without leading zeros, matched against
// the documented families. Any other code is Unknown.
func Classify(code string) Class {
	levels := strings.Split(code, ".")
	if len(levels) > maxCodeLevels || !allDecimal(levels) {
		return Unknown
	}
	switch {
	case inFamily(code, permittedFamilies):
		return Permitted
	case inFamily(code, excludedFamilies):
		return Excluded
	default:
		return Unknown
	}
}

func inFamily(code string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(code, prefix) })
}

func allDecimal(levels []string) bool {
	for _, level := range levels {
		if level == "" || level[0] == '0' || strings.ContainsFunc(level, func(r rune) bool { return r < '0' || r > '9' }) {
			return false
		}
	}
	return true
}
