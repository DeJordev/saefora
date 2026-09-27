package adminapp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
)

var errMissingDecisionFile = errors.New("--decision is required")

var detectFailures = []safeFailure{
	{duplicates.ErrNotFound, 2, "route revision not found"},
	{duplicates.ErrInvalidInput, 2, "invalid duplicate search request"},
	{duplicates.ErrSearchIncomplete, 1, "duplicate search is incomplete; no candidate list is available"},
	{duplicates.ErrCorruptData, 1, "stored route track data is corrupt"},
}

var resolveFailures = []safeFailure{
	{duplicates.ErrInvalidInput, 2, "invalid duplicate resolution"},
	{duplicates.ErrNotFound, 2, "route revision not found"},
	{duplicates.ErrSourceAlreadyPublished, 2, "source revision is already published"},
	{duplicates.ErrSourceAlreadyConsumed, 2, "source revision was already resolved into an existing route"},
	{duplicates.ErrInvalidTargetRoute, 2, "chosen target route is not among the matching candidates"},
	{duplicates.ErrStaleCandidates, 2, "candidate set is stale; rerun 'admin route duplicates' and submit the complete current set"},
	{duplicates.ErrConflict, 2, "a conflicting duplicate resolution is already recorded"},
	{duplicates.ErrCorruptData, 1, "stored route track data is corrupt"},
}

// runDuplicates prints the complete exact and likely candidate set of one
// revision. Titles, geometry and evidence are never printed, and a failed or
// incomplete search is an error rather than an empty list.
func runDuplicates(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	target, err := newRevisionFlagSet("duplicates").parse(args)
	if err != nil {
		return reportArgError(stdout, stderr, err, printDuplicatesHelp)
	}

	svc, closeDB, err := connect(ctx)
	if err != nil {
		return handleConnectError(stderr, err)
	}
	defer closeDB()

	report, err := svc.duplicates.Detect(ctx, target.routeID, target.revision)
	if err != nil {
		return reportFailure(stderr, err, detectFailures, "duplicate search failed")
	}
	writeDuplicateReport(stdout, report)
	return 0
}

func writeDuplicateReport(w io.Writer, report duplicates.DetectionReport) {
	fmt.Fprintf(w, "route_id: %s\nrevision_number: %d\n", report.SubjectRouteID, report.SubjectRevisionNumber)
	if len(report.Candidates) == 0 {
		fmt.Fprintln(w, "candidates: none")
		return
	}
	candidates := slices.Clone(report.Candidates)
	slices.SortFunc(candidates, func(a, b duplicates.Candidate) int {
		return strings.Compare(a.RouteID.String(), b.RouteID.String())
	})
	for _, c := range candidates {
		ids, numbers := sortedRevisions(c)
		fmt.Fprintf(w, "candidate: route_id=%s kind=%s published=%t revision_ids=%s revision_numbers=%s\n",
			c.RouteID, escapeControlCharacters(string(c.MatchKind)), c.IsPublished, ids, numbers)
	}
}

// sortedRevisions lists a candidate's paired revision ids and numbers ordered
// by revision id.
func sortedRevisions(c duplicates.Candidate) (ids, numbers string) {
	order := make([]int, len(c.MatchedRevisionIDs))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		return cmp.Compare(c.MatchedRevisionIDs[a], c.MatchedRevisionIDs[b])
	})
	idText := make([]string, 0, len(order))
	numberText := make([]string, 0, len(order))
	for _, i := range order {
		idText = append(idText, strconv.FormatInt(c.MatchedRevisionIDs[i], 10))
		if i < len(c.MatchedRevisionNumbers) {
			numberText = append(numberText, strconv.Itoa(c.MatchedRevisionNumbers[i]))
		}
	}
	return strings.Join(idText, ","), strings.Join(numberText, ",")
}

// runResolveDuplicate records the operator's choice for a revision's
// complete candidate set at the current UTC instant.
func runResolveDuplicate(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int {
	fs := newDecisionFlagSet("resolve-duplicate")
	var path string
	fs.set.StringVar(&path, "decision", "", "local JSON duplicate decision")
	target, err := fs.parse(args)
	if err == nil && path == "" {
		err = errMissingDecisionFile
	}
	if err != nil {
		return reportArgError(stdout, stderr, err, printResolveDuplicateHelp)
	}

	input, err := readDuplicateDecision(path)
	if err != nil {
		fmt.Fprintf(stderr, "error: --decision: %v\n", err)
		return 2
	}
	input.SourceRouteID, input.SourceRevisionNumber, input.Actor = target.routeID, target.revision, fs.actor

	svc, closeDB, err := connect(ctx)
	if err != nil {
		return handleConnectError(stderr, err)
	}
	defer closeDB()

	input.DecidedAt = svc.now().UTC()
	result, err := svc.duplicates.Resolve(ctx, input)
	if err != nil {
		return reportFailure(stderr, err, resolveFailures, "could not record duplicate resolution")
	}
	writeResolution(stdout, result)
	return 0
}

func writeResolution(w io.Writer, result duplicates.ResolutionResult) {
	fmt.Fprintf(w, "decision_id: %d\ndecision: %s\n", result.DecisionID, escapeControlCharacters(string(result.DecisionKind)))
	if result.DecisionKind != duplicates.DecisionKindExistingRoute {
		fmt.Fprintf(w, "route_id: %s\nrevision_number: %d\n", result.SourceRouteID, result.SourceRevisionNumber)
		return
	}
	writeOptionalLabel(w, "route_id", optionalValue(result.NewRouteID))
	writeOptionalLabel(w, "revision_id", optionalValue(result.NewRevisionID))
	writeOptionalLabel(w, "revision_number", optionalValue(result.NewRevisionNumber))
	fmt.Fprintf(w, "source_route_id: %s\nsource_revision_number: %d\n", result.SourceRouteID, result.SourceRevisionNumber)
}

// optionalValue formats a present value, or returns "" for an absent one.
func optionalValue[T any](v *T) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(*v)
}
