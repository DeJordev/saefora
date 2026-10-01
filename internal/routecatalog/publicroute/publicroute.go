package publicroute

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
)

// Safe error categories. Wrapped causes stay available through errors.Unwrap
// but never reach Error().
var (
	// ErrNotFound indicates that no eligible public revision exists for the
	// route at the request instant, whatever the reason.
	ErrNotFound = errors.New("public route not found")
	// ErrCorruptData indicates a public revision that breaks a publication
	// invariant, such as a missing ascent or an evaluation point off its track.
	ErrCorruptData = errors.New("corrupt public route data")
	// ErrStorageFailure indicates that the public revision could not be read.
	ErrStorageFailure = errors.New("public route storage failure")
)

const (
	minPoints       = 3
	maxPoints       = 5
	spanishReviewed = "reviewed"
)

// Reader reads the stored public revision of a route.
type Reader interface {
	// ReadPublicRoute returns routeID's current public revision when it is
	// eligible at instant at, read from one consistent snapshot, or
	// ErrNotFound.
	ReadPublicRoute(ctx context.Context, routeID uuid.UUID, at time.Time) (Record, error)
}

// Record is the stored public revision a Reader returns, before the public
// presentation rules apply.
type Record struct {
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
	Author                  string
	Source                  string
	RightsBasis             string
	PublicAttribution       string
	// AccessReviewedOn is the Europe/Madrid calendar day of the access
	// review, as midnight UTC of that day.
	AccessReviewedOn time.Time
	// Points are the evaluation points in editorial order.
	Points []RecordPoint
	Track  []routecatalog.Coordinate
}

// RecordPoint is a stored evaluation point: a vertex of the revision's track.
type RecordPoint struct {
	Ordinal                 int
	GPXIndex                int
	GPXElevationMeters      *float64
	EditorialAltitudeMeters *float64
}

// Route is the public detail of a route.
type Route struct {
	ID                      uuid.UUID
	Name                    Text
	ShortDescription        Text
	DistanceMeters          float64
	AscentMeters            float64
	IntendedDurationMinutes int
	Rights                  Rights
	// AccessReviewedOn is a calendar day, as midnight UTC of that day.
	AccessReviewedOn time.Time
	Points           []Point
	Track            []routecatalog.Coordinate
}

// Text is editorial text in Galician with an optional reviewed Spanish version.
type Text struct {
	GL string
	ES *string
}

// Rights is the public attribution of a route.
type Rights struct {
	Author            string
	Source            string
	Basis             string
	PublicAttribution string
}

// Point is a public evaluation point; Order counts from 1 in editorial order.
type Point struct {
	Order          int
	Coordinate     routecatalog.Coordinate
	AltitudeMeters *float64
}

// UseCase reads public route detail.
type UseCase struct {
	reader Reader
	now    func() time.Time
}

// NewUseCase returns a UseCase that judges eligibility at the instant now
// returns once per request.
func NewUseCase(reader Reader, now func() time.Time) *UseCase {
	return &UseCase{reader: reader, now: now}
}

// Get returns routeID's public detail, or ErrNotFound when the route has no
// eligible public revision now.
func (u *UseCase) Get(ctx context.Context, routeID uuid.UUID) (Route, error) {
	record, err := u.reader.ReadPublicRoute(ctx, routeID, u.now())
	if errors.Is(err, ErrNotFound) {
		return Route{}, ErrNotFound
	}
	if err != nil {
		return Route{}, fmt.Errorf("%w: %w", ErrStorageFailure, err)
	}
	return present(record)
}

func present(r Record) (Route, error) {
	ascent, err := ascentOf(r.CalculatedAscentMeters, r.EditorialAscentMeters)
	if err != nil {
		return Route{}, err
	}
	points, err := pointsOf(r)
	if err != nil {
		return Route{}, err
	}
	name, description := spanishOf(r.NameES, r.ShortDescriptionES, r.SpanishReviewStatus)
	return Route{
		ID:                      r.RouteID,
		Name:                    Text{GL: r.NameGL, ES: name},
		ShortDescription:        Text{GL: r.ShortDescriptionGL, ES: description},
		DistanceMeters:          r.DistanceMeters,
		AscentMeters:            ascent,
		IntendedDurationMinutes: r.IntendedDurationMinutes,
		Rights: Rights{
			Author:            r.Author,
			Source:            r.Source,
			Basis:             r.RightsBasis,
			PublicAttribution: r.PublicAttribution,
		},
		AccessReviewedOn: r.AccessReviewedOn,
		Points:           points,
		Track:            r.Track,
	}, nil
}

// spanishOf returns both Spanish texts only when both exist and were reviewed.
func spanishOf(nameES, descriptionES, reviewStatus *string) (name, description *string) {
	if nameES == nil || descriptionES == nil || reviewStatus == nil || *reviewStatus != spanishReviewed {
		return nil, nil
	}
	return nameES, descriptionES
}

// ascentOf applies readiness's preference: GPX-calculated ascent, otherwise
// the documented editorial ascent.
func ascentOf(calculated, editorial *float64) (float64, error) {
	if calculated != nil {
		return *calculated, nil
	}
	if editorial != nil {
		return *editorial, nil
	}
	return 0, fmt.Errorf("%w: public revision has no ascent", ErrCorruptData)
}

func pointsOf(r Record) ([]Point, error) {
	if len(r.Points) < minPoints || len(r.Points) > maxPoints {
		return nil, fmt.Errorf("%w: public revision has %d evaluation points", ErrCorruptData, len(r.Points))
	}
	points := make([]Point, len(r.Points))
	for i, p := range r.Points {
		if p.Ordinal != i {
			return nil, fmt.Errorf("%w: evaluation point %d has ordinal %d", ErrCorruptData, i, p.Ordinal)
		}
		if p.GPXIndex < 0 || p.GPXIndex >= len(r.Track) {
			return nil, fmt.Errorf("%w: evaluation point %d is off its track", ErrCorruptData, i)
		}
		altitude := p.EditorialAltitudeMeters
		if altitude == nil {
			altitude = p.GPXElevationMeters
		}
		points[i] = Point{Order: i + 1, Coordinate: r.Track[p.GPXIndex], AltitudeMeters: altitude}
	}
	return points, nil
}
