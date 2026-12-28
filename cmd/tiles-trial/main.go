// Command tiles-trial runs the 20 tile cases of package pilot on the real
// desktop, with the real agent app in disposable windows. It is for a person
// who watches, and is not installed. The service itself has no code that opens
// a window or presses a key.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/blightedodyssey/Eggentic/internal/live"
	"github.com/blightedodyssey/Eggentic/internal/pilot"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

func main() {
	if name := filepath.Base(os.Args[0]); slices.Contains(toolNames, name) {
		exitOn(standIn(name, os.Args[1:]))
		return
	}
	if len(os.Args) > 3 && os.Args[1] == "relay" {
		_ = relay(os.Args[2], os.Args[3:])
		return
	}
	app := flag.String("app", "", "the agent app, by name or path (default borderline, or potluck, its name before)")
	elsewhere := flag.Int("workspace", 9, "an empty workspace for the case with a window elsewhere")
	only := flag.String("only", "", "run just these cases, such as T-01,T-16")
	keep := flag.Bool("keep", false, "keep the folder with the logs")
	asJSON := flag.Bool("json", false, "print the results as JSON")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, `tiles-trial goes to agents in disposable windows and back, in 20 cases, and once
more as a click in the panel does. It opens and closes its own windows for a few
minutes. Leave the keyboard and the mouse alone meanwhile. The agents are
stand-ins: no account and no model takes part, and your own windows, settings
and sessions are not touched. Don't start it from a fullscreen window: the first
window that opens ends that.`)
		flag.PrintDefaults()
	}
	flag.Parse()
	rep, err := trial(*app, *elsewhere, *keep, strings.FieldsFunc(*only, func(r rune) bool { return r == ',' }))
	if rep.Total == 0 || errors.Is(err, errStopped) {
		exitOn(err)
	}
	if *asJSON {
		exitOn(json.NewEncoder(os.Stdout).Encode(rep))
	} else {
		fmt.Print("\n", rep.FormatMarkdown())
	}
	fmt.Fprintf(os.Stderr, "\n%d of %d passed\n", rep.Passed, rep.Total)
	exitOn(err)
	if !rep.FocusSafe {
		os.Exit(1)
	}
}

func exitOn(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "tiles-trial:", err)
		os.Exit(1)
	}
}

// find returns the app's path, and the name that its folders have.
func find(app string) (path, name string, err error) {
	if app != "" {
		path, err = exec.LookPath(app)
	} else if path, err = exec.LookPath("borderline"); err != nil {
		path, err = exec.LookPath("potluck")
	}
	if err != nil {
		return "", "", fmt.Errorf("the agent app is not installed (say where it is with -app): %w", err)
	}
	if path, err = filepath.Abs(path); err != nil {
		return "", "", err
	}
	said, err := exec.Command(path, "version").Output()
	name, _, _ = strings.Cut(string(said), " ")
	if err != nil || name == "" || strings.ContainsFunc(name, func(r rune) bool { return r < 'a' || r > 'z' }) {
		return "", "", fmt.Errorf("%s is not the agent app: its version is %.60q (%v)", path, said, err)
	}
	return path, name, nil
}

func trial(app string, elsewhere int, keep bool, only []string) (rep pilot.MatrixReport, err error) {
	app, name, err := find(app)
	if err != nil {
		return rep, err
	}
	self, err := os.Executable()
	if err != nil {
		return rep, err
	}
	if err := ready(elsewhere); err != nil {
		return rep, err
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	// Not in the runtime folder: the path to Hyprland's socket would get too
	// long there.
	top, err := os.MkdirTemp("/tmp", "tt")
	if err != nil {
		return rep, err
	}
	d := &desktop{Hyprland: live.NewHyprland(nil, 0), place: workspace.NewLiveAdapter(nil), app: app, name: name, self: self, top: top, elsewhere: elsewhere}
	if keep {
		fmt.Fprintln(os.Stderr, "the logs are in", top)
	} else {
		defer func() { _ = os.RemoveAll(top) }()
	}
	for _, dir := range []string{filepath.Join(top, "bin"), d.runtime()} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			return rep, err
		}
	}
	for _, name := range toolNames {
		if err := os.Symlink(self, filepath.Join(top, "bin", name)); err != nil {
			return rep, err
		}
	}
	// The app asks Hyprland which window it is in. What it starts for its tiles
	// are the stand-ins, because their folder comes first in its PATH.
	hyprctl, err := exec.LookPath("hyprctl")
	if err != nil {
		return rep, err
	}
	if err := errors.Join(os.Symlink(hyprctl, filepath.Join(top, "bin", "hyprctl")),
		os.Symlink(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "hypr"), filepath.Join(d.runtime(), "hypr"))); err != nil {
		return rep, err
	}
	home, err := d.ActiveWindow()
	if err != nil {
		return rep, err
	}
	go func() {
		<-stop
		d.stopped.Store(true) // What is open closes, and nothing opens any more.
	}()
	rep = pilot.RunTileMatrix(d, func(c pilot.CaseResult) {
		how := "pass"
		if !c.Pass {
			how = "FAIL: " + c.Failure
		}
		if !d.stopped.Load() {
			fmt.Fprintf(os.Stderr, "%s %s: %s\n", c.ID, c.Name, how)
		}
	}, only...)
	if rep.FocusSafe && !d.stopped.Load() { // Otherwise something can still be open.
		if err = d.click(); err == nil {
			fmt.Fprintln(os.Stderr, "A click on a card, and one on Back: pass")
		}
	}
	if d.stopped.Load() {
		err = errStopped
	}
	if home != "" {
		_ = d.FocusWindow(home)
	}
	return rep, err
}
