package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/live"
	"github.com/blightedodyssey/Eggentic/internal/pilot"
	"github.com/blightedodyssey/Eggentic/internal/queue"
	"github.com/blightedodyssey/Eggentic/internal/tiles"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

// desktop is a stage on the real desktop. Everything in it is disposable: the
// windows, the projects, the settings, and the agents, which are stand-ins. The
// app gets a runtime folder of its own, so the panel in the bar never hears of
// these windows, and the trial never sees the person's own.
type desktop struct {
	*live.Hyprland
	place     *workspace.LiveAdapter
	app, self string
	top       string // the folder with everything
	elsewhere int    // the other workspace
	count     int
	stopped   atomic.Bool
	open      []*window
}

// window is a terminal window that the trial opened, or a relay without one.
type window struct {
	*desktop
	id      string // the compositor's name
	keys    string // the relay's socket
	home    string
	session string
	project string
	term    string // the socket of its terminal process
	process *os.Process
	cards   [2]queue.HerdrPane // what its tiles were at the start
}

const patience = 15 * time.Second

var errStopped = errors.New("stopped")

// until waits for something that another program does. It gives up at once when
// the person has stopped the trial.
func (d *desktop) until(what string, ok func() (bool, error)) error {
	err := until(what, func() (bool, error) {
		if d.stopped.Load() {
			return true, nil
		}
		return ok()
	})
	if d.stopped.Load() {
		return errStopped
	}
	return err
}

func until(what string, ok func() (bool, error)) error {
	var last error
	for limit := time.Now().Add(patience); time.Now().Before(limit); time.Sleep(20 * time.Millisecond) {
		done, err := ok()
		if done && err == nil {
			return nil
		}
		last = err
	}
	return errors.Join(fmt.Errorf("waited too long: %s", what), last)
}

func (d *desktop) Compositor() tiles.Compositor { return d.Hyprland }
func (d *desktop) runtime() string              { return filepath.Join(d.top, "run") }
func (d *desktop) Dir() string                  { return filepath.Join(d.runtime(), "borderline") }

// launch opens a terminal window with a program in it, or runs the program
// without any window. A window beside another belongs to its terminal process.
func (d *desktop) launch(beside *window, hidden bool, argv ...string) (*window, error) {
	if d.stopped.Load() {
		return nil, errStopped
	}
	d.count++
	w := &window{desktop: d, home: filepath.Join(d.top, "home"+strconv.Itoa(d.count))}
	w.keys, w.term = filepath.Join(w.home, "keys.sock"), filepath.Join(w.home, "term.sock")
	if err := os.MkdirAll(w.home, 0o700); err != nil {
		return nil, err
	}
	d.open = append(d.open, w)
	class := fmt.Sprintf("tiles-trial-%d", d.count)
	inside := append([]string{d.self, "relay", w.keys}, argv...)
	var cmd *exec.Cmd
	switch {
	case hidden: // setsid lets go of it, so no window is among its parents.
		cmd = exec.Command("setsid", append([]string{"--fork"}, inside...)...)
	case beside != nil:
		w.term = beside.term
		cmd = exec.Command("alacritty", append([]string{"msg", "--socket", w.term, "create-window", "--class", class, "-e"}, inside...)...)
	default:
		cmd = exec.Command("alacritty", append([]string{"--socket", w.term, "--class", class, "-e"}, inside...)...)
		cmd.Env = append(os.Environ(), "HOME="+w.home, "XDG_CONFIG_HOME="+w.home) // the person's own settings can say anything
	}
	if hidden || beside != nil {
		// Without its output: the program in it would hold that open.
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("%s: %w", cmd.Args[0], err)
		}
	} else {
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		w.process = cmd.Process
		go func() { _ = cmd.Wait() }()
	}
	if hidden {
		return w, d.until("the program without a window starts", func() (bool, error) { _, err := os.Stat(w.keys); return err == nil, nil })
	}
	if err := d.until("a terminal window opens", func() (bool, error) {
		all, err := d.ListWindows()
		for _, x := range all {
			if x.AppID == class {
				w.id = x.WindowID
			}
		}
		return w.id != "", err
	}); err != nil {
		return nil, err
	}
	// Beside the person's own windows there may be little room for a tile.
	step := 40 * (len(d.open) - 1)
	return w, d.place.PlaceFloating(w.id, "", workspace.PixelRect{X: 60 + step, Y: 60 + step, W: 960, H: 640})
}

// go to a window, as a person does.
func (d *desktop) to(id string) error {
	if id == "" {
		return nil
	}
	if err := d.FocusWindow(id); err != nil {
		return err
	}
	return d.until("the window comes to the front", func() (bool, error) { at, err := d.ActiveWindow(); return at == id, err })
}

func (d *desktop) Before() (string, error) {
	w, err := d.launch(nil, false, "cat")
	if err != nil {
		return "", err
	}
	return w.id, d.to(w.id)
}

func (d *desktop) CloseWindow(id string) error {
	for _, w := range d.open {
		if w.id == id {
			return w.Close()
		}
	}
	return errors.New("the trial did not open that window")
}

func (d *desktop) Clear() error {
	var errs []error
	for _, w := range slices.Backward(slices.Clone(d.open)) {
		errs = append(errs, w.Close())
	}
	return errors.Join(errs...)
}

// Close ends the program in a window, and the window closes with it.
func (w *window) Close() error {
	if !slices.Contains(w.open, w) {
		return nil
	}
	if b, err := os.ReadFile(w.keys + ".pid"); err == nil {
		if pid, err := strconv.Atoi(string(b)); err == nil && pid > 1 {
			_ = syscall.Kill(pid, syscall.SIGTERM) // the relay, which ends the program
		}
	} else if w.process != nil {
		_ = w.process.Signal(syscall.SIGTERM) // The relay never started.
	}
	w.desktop.open = slices.DeleteFunc(w.open, func(x *window) bool { return x == w })
	return until("a window closes", func() (bool, error) {
		if w.id == "" {
			_, err := os.Stat(w.keys)
			return err != nil, nil
		}
		all, err := w.ListWindows()
		return !slices.ContainsFunc(all, func(x queue.CompositorWindow) bool { return x.WindowID == w.id }), err
	})
}

// say sends something to a socket of the trial's own programs.
func (*window) say(path, text string) error {
	c, err := net.DialTimeout("unix", path, patience)
	if err != nil {
		return err
	}
	defer c.Close()
	_, err = c.Write([]byte(text))
	return err
}

const settings = `tiles = ["claude", "antigravity"]
notify = "off"
worktrees = false
[tools.claude]
view = "cli"
`

func (d *desktop) Open(o pilot.TileWindow) (pilot.TileApp, error) {
	was, err := d.ActiveWindow()
	if err != nil {
		return nil, err
	}
	var beside *window
	if o.Beside != nil {
		beside = o.Beside.(*window)
	}
	home := filepath.Join(d.top, "home"+strconv.Itoa(d.count+1)) // the one that launch makes
	project := filepath.Join(home, o.Project)
	config := filepath.Join(home, ".config", filepath.Base(d.app))
	for _, dir := range []string{project, config} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(filepath.Join(config, "config.toml"), []byte(settings), 0o600); err != nil {
		return nil, err
	}
	old, err := d.sessions()
	if err != nil {
		return nil, err
	}
	w, err := d.launch(beside, o.Hidden, "env", "-u", "XDG_CONFIG_HOME", "-u", "XDG_DATA_HOME", "-u", "XDG_STATE_HOME", "HOME="+home, "XDG_RUNTIME_DIR="+d.runtime(),
		"PATH="+filepath.Join(d.top, "bin")+":/usr/bin:/bin", d.app, project)
	if err != nil {
		return nil, err
	}
	w.project = o.Project
	if o.Elsewhere {
		if err := d.place.MoveWindowToWorkspace(w.id, d.elsewhere); err != nil {
			return nil, err
		}
	}
	// The app asks whether the folder can be trusted. The first answer is no.
	if err := d.until("the app asks about the folder", func() (bool, error) {
		b, err := os.ReadFile(w.keys + ".log")
		return strings.Contains(string(b), "trust"), err
	}); err != nil {
		return nil, err
	}
	if err := w.press(func() (bool, error) {
		now, err := d.sessions()
		for _, s := range now {
			if !slices.Contains(old, s) {
				w.session = s
			}
		}
		return w.session != "", err
	}, "\x1b[B", "\r"); err != nil {
		return nil, fmt.Errorf("the app does not start: %w", err)
	}
	for i := range toolNames {
		if err := d.until("both agents start", func() (bool, error) {
			_, err := os.Stat(toolSocket(w.home, i))
			w.cards[i] = w.card(i)
			return err == nil && w.cards[i].Target.PaneID != "", nil
		}); err != nil {
			return nil, err
		}
	}
	return w, d.to(was)
}

func (d *desktop) sessions() ([]string, error) {
	all, err := filepath.Glob(filepath.Join(d.Dir(), "sources", "*.sock"))
	for i := range all {
		all[i] = strings.TrimSuffix(filepath.Base(all[i]), ".sock")
	}
	return all, err
}

// press goes to the window and presses these keys, one after the other, until
// ok says that they did what they should. Then it goes back, as somebody who
// has long done something else.
func (w *window) press(ok func() (bool, error), keys ...string) error {
	was, err := w.ActiveWindow()
	if err != nil {
		return err
	}
	if err := w.to(w.id); err != nil {
		return err
	}
	for _, k := range keys {
		time.Sleep(700 * time.Millisecond) // A box takes no answer in its first moment.
		if err := w.say(w.keys, k); err != nil {
			return err
		}
	}
	if err := errors.Join(w.until(fmt.Sprintf("%q does something", keys), ok), w.to(was)); err != nil {
		return err
	}
	time.Sleep(time.Second) // For so long the app takes nobody away from a tile they typed in.
	return nil
}

const leader = "\x1d" // Ctrl+], the app's key before all others

func (w *window) Session() string       { return w.session }
func (w *window) Window() string        { return w.id }
func (w *window) Agent(i int) string    { return w.cards[i].Target.AgentName }
func (w *window) Pane(i int) string     { return w.cards[i].Target.PaneID }
func (w *window) tiles() *tiles.Adapter { return tiles.New(w.Dir(), w.Hyprland) }

// card is what the app says about a tile now.
func (w *window) card(tile int) queue.HerdrPane {
	snap, _ := w.tiles().Snapshot(1)
	for _, p := range snap.Panes {
		if strings.HasPrefix(p.Target.PaneID, fmt.Sprintf("%s/%d.", w.session, tile+1)) {
			return p
		}
	}
	return queue.HerdrPane{}
}

func (w *window) Report(tile int, state, kind string) error {
	if err := w.say(toolSocket(w.home, tile), state+" "+kind+"\n"); err != nil {
		return err
	}
	return w.until("the app says that an agent is "+state, func() (bool, error) { return string(w.card(tile).State) == state, nil })
}

func (w *window) Restart(tile int) error {
	was := w.card(tile).Target.ProcessGen
	// Go to the tile, start its tool again, and go back to the first one.
	return w.press(func() (bool, error) {
		now := w.card(tile).Target.ProcessGen
		return now != 0 && now != was, nil
	}, leader, strconv.Itoa(tile+1), leader, "r", leader, "1")
}

func (w *window) Box(open bool) error {
	keys := []string{leader, "?"}
	if !open {
		keys = []string{"\x1b"}
	}
	if err := w.press(func() (bool, error) { return true, nil }, keys...); err != nil {
		return err
	}
	return w.until("the box opens or closes", func() (bool, error) {
		p, err := w.tiles().ReadPane(w.Pane(0))
		return p.Busy == open, err
	})
}

func (w *window) Typed() (string, error) {
	all := ""
	for i := range toolNames {
		b, err := os.ReadFile(toolLog(w.home, i))
		if err != nil {
			return "", err
		}
		all += string(b)
	}
	return all, nil
}
