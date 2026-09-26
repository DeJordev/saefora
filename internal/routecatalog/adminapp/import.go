package adminapp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

const maxGPXSizeBytes = 10 * 1024 * 1024 // 10 MiB

var (
	errFileTooLarge         = errors.New("GPX file exceeds maximum size of 10 MiB")
	errFileRead             = errors.New("could not read GPX file")
	errPositionalArgs       = errors.New("unexpected positional arguments")
	errMissingRequiredFlags = errors.New("--gpx and --source are required")
	errBlankSourceDesc      = errors.New("source cannot be blank")
)

type importArgs struct {
	gpxPath string
	source  string
}

func runImport(
	ctx context.Context,
	args []string,
	stdout, stderr io.Writer,
	connect connectFunc,
) int {
	parsed, err := parseImportArgs(args)
	if err != nil {
		return reportImportArgError(stdout, stderr, err)
	}

	rawGPX, err := readGPXFile(parsed.gpxPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	return executeImport(ctx, stdout, stderr, connect, rawGPX, parsed.source)
}

func parseImportArgs(args []string) (importArgs, error) {
	fs := flag.NewFlagSet("admin route import", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var a importArgs
	fs.StringVar(&a.gpxPath, "gpx", "", "path to local GPX file")
	fs.StringVar(&a.source, "source", "", "editorial source description")

	if err := fs.Parse(args); err != nil {
		return importArgs{}, err
	}
	if fs.NArg() > 0 {
		return importArgs{}, errPositionalArgs
	}
	if a.gpxPath == "" || a.source == "" {
		return importArgs{}, errMissingRequiredFlags
	}
	if strings.TrimSpace(a.source) == "" {
		return importArgs{}, errBlankSourceDesc
	}
	return a, nil
}

func reportImportArgError(stdout, stderr io.Writer, err error) int {
	if errors.Is(err, flag.ErrHelp) {
		printImportHelp(stdout)
		return 0
	}
	if errors.Is(err, errBlankSourceDesc) {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	fmt.Fprintf(stderr, "error: %v\n", err)
	printImportHelp(stderr)
	return 2
}

func executeImport(
	ctx context.Context,
	stdout, stderr io.Writer,
	connect connectFunc,
	rawGPX []byte,
	source string,
) int {
	uc, closeDB, err := connect(ctx)
	if err != nil {
		return handleConnectError(stderr, err)
	}
	defer closeDB()

	result, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: rawGPX,
		Source: source,
	})
	if err != nil {
		return handleImportError(stderr, err)
	}

	fmt.Fprintf(stdout, "route_id: %s\nrevision_id: %d\nrevision_number: %d\n",
		result.RouteID, result.RevisionID, result.RevisionNumber)
	return 0
}

func readGPXFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errFileRead
	}
	defer f.Close()

	lr := io.LimitReader(f, int64(maxGPXSizeBytes+1))
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, errFileRead
	}
	if len(data) > maxGPXSizeBytes {
		return nil, errFileTooLarge
	}
	return data, nil
}

func handleConnectError(stderr io.Writer, err error) int {
	if errors.Is(err, errMissingDatabaseURL) || errors.Is(err, errInvalidDatabaseURL) {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	fmt.Fprintf(stderr, "error: could not connect to database\n")
	return 1
}

func handleImportError(stderr io.Writer, err error) int {
	if errors.Is(err, drafts.ErrBlankSource) {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	var valErr *gpx.ValidationError
	if errors.As(err, &valErr) {
		fmt.Fprintf(stderr, "error: %v\n", valErr)
		return 2
	}
	fmt.Fprintf(stderr, "error: could not save route draft\n")
	return 1
}
