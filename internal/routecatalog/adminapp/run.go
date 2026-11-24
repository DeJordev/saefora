package adminapp

import (
	"context"
	"fmt"
	"io"
)

// commandFunc runs one route subcommand and returns its exit status.
type commandFunc func(ctx context.Context, args []string, stdout, stderr io.Writer, connect connectFunc) int

var routeCommands = map[string]commandFunc{
	"import":            runImport,
	"inspect":           runInspect,
	"edit":              runEdit,
	"readiness":         runReadiness,
	"duplicates":        runDuplicates,
	"resolve-duplicate": runResolveDuplicate,
	"validate":          runValidate,
	"approve":           runApprove,
	"reject":            runReject,
	"correct":           runCorrect,
	"publish":           runPublish,
	"withdraw":          runWithdraw,
	"lift-sync-block":   runLiftSyncBlock,
	"reconcile":         runReconcile,
}

// Run executes the admin route command family.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return run(ctx, args, stdout, stderr, connectDatabase)
}

func run(
	ctx context.Context,
	args []string,
	stdout, stderr io.Writer,
	connect connectFunc,
) int {
	if len(args) == 0 || (len(args) == 1 && args[0] == "--help") {
		printRouteHelp(stdout)
		return 0
	}

	command, ok := routeCommands[args[0]]
	if !ok {
		fmt.Fprintln(stderr, "error: unsupported route command")
		printRouteHelp(stderr)
		return 2
	}
	return command(ctx, args[1:], stdout, stderr, connect)
}
