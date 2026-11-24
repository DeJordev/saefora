package publicroute

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
)

// ErrInvalidRequest indicates a list request whose page size, area or
// continuation token does not satisfy the public contract.
var ErrInvalidRequest = errors.New("invalid public route list request")

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// Area is an axis-aligned WGS 84 box in longitude/latitude degrees.
type Area struct {
	West, South, East, North float64
}

// valid reports whether a is finite, inside the coordinate ranges and has
// positive extent on both axes. A box crossing the antimeridian is invalid.
func (a Area) valid() bool {
	for _, v := range []float64{a.West, a.South, a.East, a.North} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return a.West >= -180 && a.East <= 180 && a.South >= -90 && a.North <= 90 &&
		a.West < a.East && a.South < a.North
}

// ListRequest is an untrusted request for one page of public routes. A nil
// Limit means the default page size; a nil Area means no spatial filter; a
// nil MaxDurationMinutes means no duration filter. A present maximum is the
// largest editorial intended duration, in minutes, to include, from 1 to
// math.MaxInt32; it is never rounded to evaluation hours.
type ListRequest struct {
	Limit              *int
	Area               *Area
	MaxDurationMinutes *int
	Cursor             *string
}

// ListQuery is what a Lister reads: at most Limit eligible summaries whose
// route id is greater than After, when set, whose stored track intersects
// Area, boundary included, when set, and whose current revision's intended
// duration is at most MaxDurationMinutes, when set. Every predicate applies
// before Limit.
type ListQuery struct {
	After              *uuid.UUID
	Area               *Area
	MaxDurationMinutes *int
	Limit              int
}

// Lister reads summaries of eligible public revisions.
type Lister interface {
	// ListPublicRoutes returns the summaries matching query that are eligible
	// at instant at, in ascending route-id order, from one consistent snapshot.
	ListPublicRoutes(ctx context.Context, query ListQuery, at time.Time) ([]SummaryRecord, error)
}

// SummaryRecord is a stored public revision summary a Lister returns, before
// the public presentation rules apply. A synced revision has Synced and none
// of the manual names and descriptions.
type SummaryRecord struct {
	RouteID                 uuid.UUID
	NameGL                  string
	ShortDescriptionGL      string
	NameES                  *string
	ShortDescriptionES      *string
	SpanishReviewStatus     *string
	DistanceMeters          float64
	CalculatedAscentMeters  *float64
	EditorialAscentMeters   *float64
	IntendedDurationMinutes int
	// Synced is nil for a manual revision.
	Synced *SyncedText
	// Extent is the bounding box of the stored track.
	Extent Area
}

// Summary is the public list view of a route. A synced route has Synced, and
// its Name and ShortDescription are zero.
type Summary struct {
	ID                      uuid.UUID
	Name                    Text
	ShortDescription        Text
	DistanceMeters          float64
	AscentMeters            float64
	IntendedDurationMinutes int
	// Synced is nil for a manual route.
	Synced *SyncedText
	// Extent is the bounding box of the whole track; it may extend beyond
	// the requested area and is degenerate on one axis for a straight track.
	Extent Area
}

// Page is one page of public route summaries. NextCursor is nil when no
// further eligible match existed when the page was read.
type Page struct {
	Items      []Summary
	NextCursor *string
}

// ListUseCase lists public route summaries.
type ListUseCase struct {
	lister Lister
	now    func() time.Time
}

// NewListUseCase returns a ListUseCase that judges eligibility at the instant
// now returns once per request.
func NewListUseCase(lister Lister, now func() time.Time) *ListUseCase {
	return &ListUseCase{lister: lister, now: now}
}

// List returns one page of eligible routes in ascending id order, or
// ErrInvalidRequest before any read when the request is invalid.
//
// Each page reflects the catalogue at its own request instant: a cursor
// resumes after its last route id, so routes changed between pages appear
// as they are now rather than as a frozen snapshot of the first page.
func (u *ListUseCase) List(ctx context.Context, request ListRequest) (Page, error) {
	position, err := positionOf(request)
	if err != nil {
		return Page{}, err
	}
	query := ListQuery{
		After:              position.after,
		Area:               position.area,
		MaxDurationMinutes: position.maxDuration,
		Limit:              position.limit + 1,
	}
	records, err := u.lister.ListPublicRoutes(ctx, query, u.now())
	if err != nil {
		return Page{}, fmt.Errorf("%w: %w", ErrStorageFailure, err)
	}
	return pageOf(records, position)
}

// listPosition is a validated request: its page size, optional area and
// maximum duration, and the route id it continues after, if any.
type listPosition struct {
	limit       int
	area        *Area
	maxDuration *int
	after       *uuid.UUID
}

func positionOf(request ListRequest) (listPosition, error) {
	position, err := filtersOf(request)
	if err != nil {
		return listPosition{}, err
	}
	if request.Cursor == nil {
		return position, nil
	}
	continued, err := decodeCursor(*request.Cursor)
	if err != nil {
		return listPosition{}, err
	}
	if continued.limit != position.limit || !sameArea(continued.area, position.area) ||
		!sameMaximum(continued.maxDuration, position.maxDuration) {
		return listPosition{}, fmt.Errorf("%w: cursor belongs to another request", ErrInvalidRequest)
	}
	position.after = &continued.after
	return position, nil
}

// filtersOf validates the page size, area and maximum duration of request.
func filtersOf(request ListRequest) (listPosition, error) {
	position := listPosition{limit: defaultPageSize, area: request.Area, maxDuration: request.MaxDurationMinutes}
	if request.Limit != nil {
		position.limit = *request.Limit
	}
	if position.limit < 1 || position.limit > maxPageSize {
		return listPosition{}, fmt.Errorf("%w: page size %d", ErrInvalidRequest, position.limit)
	}
	if position.area != nil && !position.area.valid() {
		return listPosition{}, fmt.Errorf("%w: area", ErrInvalidRequest)
	}
	if m := position.maxDuration; m != nil && (*m < 1 || *m > math.MaxInt32) {
		return listPosition{}, fmt.Errorf("%w: maximum duration %d", ErrInvalidRequest, *m)
	}
	return position, nil
}

func pageOf(records []SummaryRecord, position listPosition) (Page, error) {
	served := records[:min(len(records), position.limit)]
	page := Page{Items: make([]Summary, 0, len(served))}
	for _, record := range served {
		summary, err := summaryOf(record)
		if err != nil {
			return Page{}, err
		}
		page.Items = append(page.Items, summary)
	}
	if len(records) > position.limit {
		last := page.Items[len(page.Items)-1].ID
		next := encodeCursor(cursor{after: last, limit: position.limit, area: position.area, maxDuration: position.maxDuration})
		page.NextCursor = &next
	}
	return page, nil
}

func summaryOf(r SummaryRecord) (Summary, error) {
	ascent, err := ascentOf(r.CalculatedAscentMeters, r.EditorialAscentMeters)
	if err != nil {
		return Summary{}, err
	}
	summary := Summary{
		ID:                      r.RouteID,
		DistanceMeters:          r.DistanceMeters,
		AscentMeters:            ascent,
		IntendedDurationMinutes: r.IntendedDurationMinutes,
		Synced:                  r.Synced,
		Extent:                  r.Extent,
	}
	if r.Synced != nil {
		return summary, nil
	}
	name, description := spanishOf(r.NameES, r.ShortDescriptionES, r.SpanishReviewStatus)
	summary.Name = Text{GL: r.NameGL, ES: name}
	summary.ShortDescription = Text{GL: r.ShortDescriptionGL, ES: description}
	return summary, nil
}

// sameArea compares areas numerically, so -0 and 0 are the same boundary.
func sameArea(a, b *Area) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// sameMaximum reports whether two optional maximum durations are both absent
// or both present with the same value.
func sameMaximum(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
