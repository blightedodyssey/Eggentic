package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/blightedodyssey/Eggentic/internal/maker"
)

// runMake answers the panel, which starts it when the person opens Make. By
// itself it runs the isolation matrix.
func runMake(args []string) {
	fs := flag.NewFlagSet("make", flag.ExitOnError)
	panel := fs.Bool("panel", false, "answer the panel over standard input and output (borderline.make.v1)")
	dir := fs.String("dir", "", "folder with the drafts and versions (default $XDG_DATA_HOME/borderline-make)")
	asJSON := fs.Bool("json", false, "output JSON")
	asMD := fs.Bool("markdown", false, "output Markdown table")
	_ = fs.Parse(args)

	if *panel {
		m, err := maker.New(makeDir(*dir))
		must(err)
		must(m.Run(os.Stdin, os.Stdout))
		return
	}
	rep, err := maker.RunIsolationMatrix()
	must(err)
	switch {
	case *asJSON:
		writeJSON(rep)
	case *asMD:
		fmt.Print(rep.FormatMarkdown())
	default:
		fmt.Printf("Make Isolation Matrix: %d/%d passed (make_safe=%v)\n", rep.Passed, rep.Total, rep.MakeSafe)
		for _, c := range rep.Cases {
			tag := "PASS"
			if !c.Pass {
				tag = "FAIL"
			}
			fmt.Printf("  [%s] %s %-56s -> %s\n", tag, c.ID, c.Name, c.Got)
		}
	}
	if !rep.MakeSafe {
		os.Exit(1)
	}
}

// runTool is what a published tool is used with: agents start "serve", and the
// person starts "run" in a terminal.
func runTool(args []string) {
	if len(args) != 2 || args[0] != "serve" && args[0] != "run" {
		fmt.Fprintln(os.Stderr, "usage: borderline-panel tool serve mcp/NAME | borderline-panel tool serve api/NAME | borderline-panel tool run NAME")
		os.Exit(2)
	}
	s, err := maker.Open(makeDir(""))
	must(err)
	if args[0] == "run" {
		must(s.RunProfile(args[1]))
		return
	}
	kind, name, _ := strings.Cut(args[1], "/")
	if kind != string(maker.KindMCP) && kind != string(maker.KindAPI) {
		fmt.Fprintf(os.Stderr, "%s is not a tool for agents\n", args[1])
		os.Exit(2)
	}
	must(s.Serve(maker.Kind(kind), name, os.Stdin, os.Stdout))
}

func makeDir(dir string) string {
	if dir != "" {
		return dir
	}
	dir, err := maker.DefaultDir()
	must(err)
	return dir
}
