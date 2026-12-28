package main

import (
	"errors"
	"fmt"
	"io"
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
	name      string // what the app calls itself, and its folders
	top       string // the folder with everything
	elsewhere int    // the other workspace
	count     int
	stopped   atomic.Bool
	open      []*window
}

// window is a terminal window that the trial opened, or a relay without one.
type window struct {
	*desktop
	id      string        // the compositor's name
	line    *net.UnixConn // to the relay: what goes in is typed, and the program ends with it
	log     string        // what the program drew
	home    string
	session string
	project string
	term    string // the socket of its terminal process
	process *os.Process
	cards   [2]queue.HerdrPane // what its tiles were at the start
}

var patience = 15 * time.Second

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
	keys := filepath.Join(w.home, "keys.sock")
	w.log, w.term = keys+".log", filepath.Join(w.home, "term.sock")
	if err := os.MkdirAll(w.home, 0o700); err != nil {
		return nil, err
	}
	d.open = append(d.open, w)
	// Another trial may have left a window behind.
	class := fmt.Sprintf("tiles-trial-%s-%d", filepath.Base(d.top), d.count)
	inside := append([]string{d.self, "relay", keys}, argv...)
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
	if err := d.until("a program starts in "+class, func() (bool, error) {
		c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: keys, Net: "unix"})
		w.line = c
		return err == nil, err
	}); err != nil || hidden {
		return w, err
	}
	if err := d.until("the window "+class+" opens", func() (bool, error) {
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
	at, err := d.room(len(d.open) - 1)
	if err != nil {
		return nil, err
	}
	return w, d.until(fmt.Sprintf("the window %s goes to %+v", class, at), func() (bool, error) {
		all, err := d.place.Windows()
		for _, x := range all {
			if x.WindowID != w.id {
				continue
			}
			if x.Floating && near(x.Rect, at) {
				return true, nil
			}
			err = fmt.Errorf("it is at %+v, floating: %t", x.Rect, x.Floating)
		}
		// Again when it didn't work, because a window that just opened may still
		// ask for a size of its own.
		if err := d.place.PlaceFloating(w.id, "", at); err != nil {
			return false, err
		}
		time.Sleep(100 * time.Millisecond)
		return false, err
	})
}

// near leaves room for borders and for whole lines of text.
func near(a, b workspace.PixelRect) bool {
	for _, d := range []int{a.X - b.X, a.Y - b.Y, a.W - b.W, a.H - b.H} {
		if d < -40 || d > 40 {
			return false
		}
	}
	return true
}

// room is the place of the nth window: a small one in the lower left corner to
// come from, and two big ones from the upper left to the lower right. Beside the
// person's own windows there may be little room for a tile, so they float. The
// middle of each stays free, because Hyprland takes the mouse there and lifts no
// window that floats.
func (d *desktop) room(n int) (workspace.PixelRect, error) {
	screens, err := d.place.Monitors()
	if err != nil || len(screens) == 0 {
		return workspace.PixelRect{}, errors.Join(errors.New("can't find a screen"), err)
	}
	const gap, small = 20, 150
	s := screens[max(0, slices.IndexFunc(screens, func(m workspace.Monitor) bool { return m.Primary }))].WorkArea
	if n == 0 {
		return workspace.PixelRect{X: s.X + gap, Y: s.Y + s.H - gap - small, W: 2 * small, H: small}, nil
	}
	w, h := min(960, (s.W-3*gap)*2/3), min(640, (s.H-3*gap)*2/3)
	r := workspace.PixelRect{X: s.X + gap, Y: s.Y + gap, W: w, H: h}
	if n > 1 {
		r.X, r.Y = r.X+w/2+gap, r.Y+h/2+gap
	}
	return r, nil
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
	w.desktop.open = slices.DeleteFunc(w.open, func(x *window) bool { return x == w })
	if w.line != nil {
		defer w.line.Close()
		_ = w.line.CloseWrite()
		_ = w.line.SetReadDeadline(time.Now().Add(patience))
		if _, err := io.Copy(io.Discard, w.line); err != nil { // The relay hangs up when the program has ended.
			return fmt.Errorf("the program of window %q (%s) does not end: %w", w.id, w.project, err)
		}
	} else if w.process != nil {
		_ = w.process.Signal(syscall.SIGTERM) // The relay never started.
	}
	if w.id == "" {
		return nil
	}
	return until("window "+w.id+" closes", func() (bool, error) {
		all, err := w.ListWindows()
		return !slices.ContainsFunc(all, func(x queue.CompositorWindow) bool { return x.WindowID == w.id }), err
	})
}

// say sends something to a stand-in.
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
	config := filepath.Join(home, ".config", d.name)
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
		here, err := d.workspace(w.id)
		if err != nil {
			return nil, err
		}
		if err := d.place.MoveWindowToWorkspace(w.id, d.elsewhere); err != nil {
			return nil, err
		}
		if err := d.until(fmt.Sprintf("the window goes to workspace %d", d.elsewhere), func() (bool, error) {
			now, err := d.workspace(w.id)
			return now != here, err
		}); err != nil {
			return nil, err
		}
	}
	// The app asks whether the folder can be trusted. The first answer is no.
	if err := d.until("the app asks about the folder", func() (bool, error) {
		b, err := os.ReadFile(w.log)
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

func (d *desktop) workspace(id string) (string, error) {
	all, err := d.ListWindows()
	for _, x := range all {
		if x.WindowID == id {
			return x.Workspace, err
		}
	}
	return "", errors.Join(errors.New("window "+id+" is gone"), err)
}

func (d *desktop) sessions() ([]string, error) {
	all, err := filepath.Glob(filepath.Join(d.Dir(), "sources", "*.sock"))
	for i := range all {
		all[i] = strings.TrimSuffix(filepath.Base(all[i]), ".sock")
	}
	return all, err
}

// press does that and goes back, as somebody who has long done something else.
func (w *window) press(ok func() (bool, error), keys ...string) error {
	if err := w.hit(ok, keys...); err != nil {
		return err
	}
	time.Sleep(time.Second) // For so long the app takes nobody away from a tile they typed in.
	return nil
}

// hit goes to the window, presses these keys one after the other until ok says
// that they did what they should, and goes back.
func (w *window) hit(ok func() (bool, error), keys ...string) error {
	was, err := w.ActiveWindow()
	if err != nil {
		return err
	}
	if err := w.to(w.id); err != nil {
		return err
	}
	for _, k := range keys {
		time.Sleep(700 * time.Millisecond) // A box takes no answer in its first moment.
		if _, err := w.line.Write([]byte(k)); err != nil {
			return err
		}
	}
	return errors.Join(w.until(fmt.Sprintf("%q does something", keys), ok), w.to(was))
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

// Key presses a letter. The stand-ins write down what they get.
func (w *window) Key() (int, error) {
	tile := -1
	err := w.hit(func() (bool, error) {
		for i := range toolNames {
			b, err := os.ReadFile(toolLog(w.home, i))
			if err != nil {
				return false, err
			}
			if len(b) > 0 {
				tile = i
			}
		}
		return tile >= 0, nil
	}, "x")
	return tile, err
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
