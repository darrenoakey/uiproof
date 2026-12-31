// Command proof checks the feature files next to it against the session
// components. `uiproof build` runs it before it builds the application.
package main

import (
	"embed"
	"os"

	"github.com/darrenoakey/uiproof/spec"
)

//go:embed features/*.feature
var features embed.FS

func main() {
	rows, panels := rowSuite(), panelSuite()
	rows.Load(features, "features/hierarchy_row.feature")
	panels.Load(features, "features/progress_panel.feature")
	os.Exit(spec.Main(os.Args[1:], os.Stdout, os.Stderr, rows, panels))
}
