// Command api runs the Sae Fora HTTP API.
package main

import (
	"os"

	"github.com/DeJordev/saefora/internal/platform/app"
)

func main() {
	os.Exit(app.Run())
}
