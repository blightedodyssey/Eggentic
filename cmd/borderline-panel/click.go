package main

import (
	"os"
	"path/filepath"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
	"github.com/blightedodyssey/Eggentic/internal/live"
	"github.com/blightedodyssey/Eggentic/internal/tiles"
)

// runClick is what the panel runs for a click on "Focus pane" or "Back". It is
// a command of its own, so that the service's socket stays read-only.
func runClick(args []string) {
	socket, err := ipc.DefaultSocketPath()
	must(err)
	dir, desk := filepath.Dir(socket), live.NewHyprland(nil, 0)
	var res tiles.Result
	switch {
	case len(args) == 2 && args[0] == "show":
		res = tiles.Show(dir, desk, args[1])
	case len(args) == 1 && args[0] == "back":
		res = tiles.Back(dir, desk)
	default:
		printUsage()
		os.Exit(2)
	}
	writeJSON(res)
	if !res.Went {
		os.Exit(1)
	}
}
