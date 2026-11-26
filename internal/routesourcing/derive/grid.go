// Package derive computes route elevation, duration and evaluation points
// from an ordered track and a captured IGN MDT25 elevation grid.
package derive

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"strconv"
	"strings"

	"github.com/DeJordev/saefora/internal/routecatalog"
)

const ascMediaType = "application/asc"

// ErrElevationUnavailable means the grid cannot supply reliable elevation for the track.
var ErrElevationUnavailable = errors.New("elevation_unavailable")

// Grid is an MDT25 raster indexed from the northwestern cell center.
type Grid struct {
	cols, rows  int
	west, north float64
	dx, dy      float64
	noData      float64
	values      []float64
}

// DecodeGrid reads the IGN WCS ASC coverage, either directly or as the
// single application/asc part of a multipart response. It does not close body.
func DecodeGrid(body io.Reader, contentType string) (*Grid, error) {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, fmt.Errorf("%w: parse content type: %w", ErrElevationUnavailable, err)
	}
	var grid *Grid
	switch {
	case mediaType == ascMediaType:
		grid, err = decodeASC(body)
	case strings.HasPrefix(mediaType, "multipart/"):
		grid, err = decodeMultipart(multipart.NewReader(body, params["boundary"]))
	default:
		err = fmt.Errorf("unexpected WCS content type %q", mediaType)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrElevationUnavailable, err)
	}
	return grid, nil
}

func decodeMultipart(body *multipart.Reader) (*Grid, error) {
	var grid *Grid
	for {
		part, err := body.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read WCS envelope: %w", err)
		}
		mediaType, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if mediaType != ascMediaType {
			continue
		}
		if grid != nil {
			return nil, errors.New("WCS response contains multiple ASC coverages")
		}
		grid, err = decodeASC(part)
		if err != nil {
			return nil, err
		}
	}
	if grid == nil {
		return nil, errors.New("WCS response lacks ASC coverage")
	}
	return grid, nil
}

func decodeASC(body io.Reader) (*Grid, error) {
	scanner := bufio.NewScanner(body)
	header := make(map[string]string)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 {
			continue
		}
		key := strings.ToLower(fields[0])
		switch key {
		case "ncols", "nrows", "xllcorner", "yllcorner", "dx", "dy", "cellsize", "nodata_value":
			if len(fields) != 2 || header[key] != "" {
				return nil, fmt.Errorf("invalid or duplicate ASC header %q", key)
			}
			header[key] = fields[1]
		default:
			grid, err := gridFromHeader(header)
			if err != nil {
				return nil, err
			}
			if err := grid.readRows(scanner, fields); err != nil {
				return nil, err
			}
			return grid, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("ASC response lacks grid data")
}

func gridFromHeader(header map[string]string) (*Grid, error) {
	cols, colErr := strconv.Atoi(header["ncols"])
	rows, rowErr := strconv.Atoi(header["nrows"])
	if colErr != nil || rowErr != nil || cols < 2 || rows < 2 {
		return nil, errors.New("invalid ASC dimensions")
	}
	dx, dy, err := cellSpacing(header)
	if err != nil {
		return nil, err
	}
	noData, err := noDataValue(header["nodata_value"])
	if err != nil {
		return nil, fmt.Errorf("invalid ASC no-data value: %w", err)
	}
	west, north, err := gridOrigin(header, float64(cols)*dx, float64(rows)*dy)
	if err != nil {
		return nil, err
	}
	return &Grid{cols: cols, rows: rows, west: west, north: north, dx: dx, dy: dy, noData: noData}, nil
}

func gridOrigin(header map[string]string, width, height float64) (float64, float64, error) {
	west, westErr := parseFinite(header["xllcorner"])
	south, southErr := parseFinite(header["yllcorner"])
	if westErr != nil || southErr != nil {
		return 0, 0, errors.New("invalid ASC origin")
	}
	north := south + height
	if !finite(north) || !finite(west+width) {
		return 0, 0, errors.New("ASC extent is not finite")
	}
	return west, north, nil
}

func noDataValue(value string) (float64, error) {
	if value == "" {
		return math.NaN(), nil
	}
	return parseFinite(value)
}

func cellSpacing(header map[string]string) (float64, float64, error) {
	x, y := header["dx"], header["dy"]
	if cell := header["cellsize"]; cell != "" {
		if x != "" || y != "" {
			return 0, 0, errors.New("conflicting ASC cell spacing")
		}
		x, y = cell, cell
	}
	dx, xErr := parseFinite(x)
	dy, yErr := parseFinite(y)
	if xErr != nil || yErr != nil || dx <= 0 || dy <= 0 {
		return 0, 0, errors.New("invalid ASC cell spacing")
	}
	return dx, dy, nil
}

func (g *Grid) readRows(scanner *bufio.Scanner, fields []string) error {
	rows := 0
	for {
		if len(fields) != 0 {
			if rows == g.rows || len(fields) != g.cols {
				return fmt.Errorf("ASC row %d does not match grid dimensions", rows+1)
			}
			for _, field := range fields {
				z, err := parseFinite(field)
				if err != nil {
					return fmt.Errorf("invalid ASC elevation in row %d: %w", rows+1, err)
				}
				g.values = append(g.values, z)
			}
			rows++
		}
		if !scanner.Scan() {
			break
		}
		fields = strings.Fields(scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if rows != g.rows {
		return fmt.Errorf("ASC has %d rows, expected %d", rows, g.rows)
	}
	return nil
}

// Elevation bilinearly interpolates the four neighboring cell centers.
// It requires all four cells, including at an exact cell center.
func (g *Grid) Elevation(point routecatalog.Coordinate) (float64, error) {
	if g == nil {
		return 0, ErrElevationUnavailable
	}
	x := (point.Longitude-g.west)/g.dx - 0.5
	y := (g.north-point.Latitude)/g.dy - 0.5
	if !(0 <= x && x < float64(g.cols-1) && 0 <= y && y < float64(g.rows-1)) {
		return 0, fmt.Errorf("%w: point outside grid interpolation window", ErrElevationUnavailable)
	}
	col, row := int(x), int(y)
	top, bottom := row*g.cols+col, (row+1)*g.cols+col
	for _, index := range [...]int{top, top + 1, bottom, bottom + 1} {
		if g.values[index] == g.noData {
			return 0, fmt.Errorf("%w: grid contains a no-data cell", ErrElevationUnavailable)
		}
	}
	xf, yf := x-float64(col), y-float64(row)
	north := g.values[top]*(1-xf) + g.values[top+1]*xf
	south := g.values[bottom]*(1-xf) + g.values[bottom+1]*xf
	return north*(1-yf) + south*yf, nil
}

func parseFinite(text string) (float64, error) {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, err
	}
	if !finite(value) {
		return 0, errors.New("value is not finite")
	}
	return value, nil
}

func finite(value float64) bool {
	return !math.IsInf(value, 0) && !math.IsNaN(value)
}
