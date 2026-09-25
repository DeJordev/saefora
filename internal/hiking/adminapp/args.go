package adminapp

import (
	"errors"
	"flag"
	"io"
	"strconv"
	"strings"

	"github.com/DeJordev/saefora/internal/hiking"
)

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
	fs.Var(&points, "target-revision", "revision ID with optional altitude")
	duration := fs.Int("duration", 0, "whole hours")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return hiking.Request{}, err
	}
	if err != nil || fs.NArg() != 0 {
		return hiking.Request{}, errors.New("invalid_arguments")
	}
	request := hiking.Request{Duration: hiking.Hours(*duration), Points: []hiking.PointRequest(points)}
	if err := request.Validate(); err != nil {
		return hiking.Request{}, err
	}
	return request, nil
}
