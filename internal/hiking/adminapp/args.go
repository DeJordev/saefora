package adminapp

import (
	"errors"
	"flag"
	"io"
	"strconv"
	"strings"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/hiking"
)

type singleFloatFlag struct {
	value float64
	seen  bool
}

func (f *singleFloatFlag) String() string { return "" }

func (f *singleFloatFlag) Set(raw string) error {
	if f.seen {
		return errors.New("duplicate_argument")
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return errors.New("invalid_argument")
	}
	f.value, f.seen = value, true
	return nil
}

type revisionFlags []hiking.PointRequest

func (r *revisionFlags) String() string { return "" }

func (r *revisionFlags) Set(raw string) error {
	idText, altitudeText, hasAltitude := strings.Cut(raw, "@")
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil || id <= 0 {
		return errors.New("invalid_target_revision")
	}
	point := hiking.PointRequest{Source: hiking.SourceTargetRevision, TargetRevision: hiking.TargetRevisionID(id)}
	if hasAltitude {
		altitude, err := strconv.ParseFloat(altitudeText, 64)
		if err != nil {
			return errors.New("invalid_altitude")
		}
		point.Altitude = &altitude
	}
	*r = append(*r, point)
	return nil
}

func parseEvaluateArgs(args []string) (hiking.Request, error) {
	fs := flag.NewFlagSet("hiking evaluate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var points revisionFlags
	var latitude, longitude, altitude singleFloatFlag
	fs.Var(&points, "target-revision", "revision ID with optional altitude")
	fs.Var(&latitude, "latitude", "WGS 84 latitude")
	fs.Var(&longitude, "longitude", "WGS 84 longitude")
	fs.Var(&altitude, "altitude", "metres")
	duration := fs.Int("duration", 0, "whole hours")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return hiking.Request{}, err
	}
	if err != nil || fs.NArg() != 0 {
		return hiking.Request{}, errors.New("invalid_arguments")
	}
	request := hiking.Request{Duration: hiking.Hours(*duration)}
	if latitude.seen || longitude.seen || altitude.seen {
		if !latitude.seen || !longitude.seen || len(points) != 0 {
			return hiking.Request{}, errors.New("invalid_arguments")
		}
		point := hiking.PointRequest{Source: hiking.SourceCoordinate,
			Coordinate: hiking.Coordinate{Latitude: latitude.value, Longitude: longitude.value}}
		if altitude.seen {
			point.Altitude = &altitude.value
		}
		request.Points = []hiking.PointRequest{point}
		if err := forecast.ValidatePointInput(forecast.Point{Latitude: latitude.value, Longitude: longitude.value}); err != nil {
			return hiking.Request{}, hiking.ValidationError{Field: hiking.FieldPoint, Index: 0, Reason: hiking.ReasonOutOfRange}
		}
	} else {
		request.Points = []hiking.PointRequest(points)
	}
	if err := request.Validate(); err != nil {
		return hiking.Request{}, err
	}
	return request, nil
}
