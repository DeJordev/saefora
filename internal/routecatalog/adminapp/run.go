package adminapp

import (
	"context"
	"fmt"
	"io"
)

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

	switch args[0] {
	case "import":
		return runImport(ctx, args[1:], stdout, stderr, connect)
	case "inspect":
		return runInspect(ctx, args[1:], stdout, stderr, connect)
	case "edit":
		return runEdit(ctx, args[1:], stdout, stderr, connect)
	case "duplicates":
		return runDuplicates(ctx, args[1:], stdout, stderr, connect)
	case "resolve-duplicate":
		return runResolveDuplicate(ctx, args[1:], stdout, stderr, connect)
	case "readiness":
		return runReadiness(ctx, args[1:], stdout, stderr, connect)
	default:
		fmt.Fprintln(stderr, "error: unsupported route command")
		printRouteHelp(stderr)
		return 2
	}
}
