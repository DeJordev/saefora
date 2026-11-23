package routecatalog

import "fmt"

// Origin is the path by which a route revision entered the catalogue. The
// zero Origin is the manual path.
type Origin int

const (
	// OriginManual is the editorial GPX workflow with human approval.
	OriginManual Origin = iota
	// OriginSynced is the automatic path from an admitted open source.
	OriginSynced
)

// ParseOrigin returns the origin that route_revisions.origin stores as value.
func ParseOrigin(value string) (Origin, error) {
	switch value {
	case "manual":
		return OriginManual, nil
	case "synced":
		return OriginSynced, nil
	}
	return 0, fmt.Errorf("unknown route revision origin %q", value)
}

// PublishableState is the editorial state in which a revision of this origin
// may be staged and published. Automatic validation is enough for a synced
// revision, which never carries an editorial approval.
func (o Origin) PublishableState() EditorialState {
	if o == OriginSynced {
		return StateValidated
	}
	return StateApproved
}
