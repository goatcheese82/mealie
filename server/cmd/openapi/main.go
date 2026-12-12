// Command openapi writes the API description as JSON to stdout.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/goatcheese82/mealie/server/internal/server"
)

func main() {
	spec := server.OpenAPI("dev")
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(spec); err != nil {
		fmt.Fprintln(os.Stderr, "openapi:", err)
		os.Exit(1)
	}
}
