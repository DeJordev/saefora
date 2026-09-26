package gpx

// Reason is a stable, safe code explaining why a GPX track was rejected.
type Reason string

const (
	// InputTooLarge means the byte limit was exceeded before XML parsing.
	InputTooLarge Reason = "input_too_large"
	// MalformedXML means the document is not complete GPX XML.
	MalformedXML Reason = "malformed_xml"
	// MissingTrack means the document has no track.
	MissingTrack Reason = "missing_track"
	// MultipleTracks means the document has more than one track.
	MultipleTracks Reason = "multiple_tracks"
	// EmptyTrack means the sole track has no segment or no points.
	EmptyTrack Reason = "empty_track"
	// DisconnectedSegments means the track has more than one segment.
	DisconnectedSegments Reason = "disconnected_segments"
	// TooManyPoints means the track point limit was exceeded.
	TooManyPoints Reason = "too_many_points"
	// InvalidCoordinate means a track point has an invalid latitude or longitude.
	InvalidCoordinate Reason = "invalid_coordinate"
	// InvalidElevation means a supplied elevation is invalid.
	InvalidElevation Reason = "invalid_elevation"
	// DegenerateTrack means the track has no positive horizontal length.
	DegenerateTrack Reason = "degenerate_track"
)

// ValidationError reports one rejection reason without echoing GPX content.
type ValidationError struct {
	Reason Reason
}

// Error returns a safe explanation suitable for administrative output.
func (e *ValidationError) Error() string {
	switch e.Reason {
	case InputTooLarge:
		return "GPX input exceeds 10 MiB"
	case MalformedXML:
		return "GPX XML is malformed or has an invalid root"
	case MissingTrack:
		return "GPX has no track"
	case MultipleTracks:
		return "GPX has more than one track"
	case EmptyTrack:
		return "GPX track has no points"
	default:
		return otherReasonMessage(e.Reason)
	}
}

func otherReasonMessage(reason Reason) string {
	switch reason {
	case DisconnectedSegments:
		return "GPX track has more than one segment"
	case TooManyPoints:
		return "GPX track exceeds 100,000 points"
	case InvalidCoordinate:
		return "GPX track point has an invalid coordinate"
	case InvalidElevation:
		return "GPX track point has an invalid elevation"
	case DegenerateTrack:
		return "GPX track has no positive length"
	default:
		return "GPX track is invalid"
	}
}
