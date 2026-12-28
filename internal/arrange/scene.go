package arrange

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/blightedodyssey/Eggentic/internal/preview"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

const maxWindows = 40 // On one space. More would not be readable either.

// Session is the running desktop, as workspace.LiveDesk gives it.
type Session interface {
	workspace.Desk
	Spaces() ([]workspace.Space, error)
	// Locked has to say true or give an error when it isn't sure.
	Locked() (bool, error)
	// PanelOpen reports whether process pid has an open panel on the screen.
	PanelOpen(pid int) (bool, error)
}

// desktop is everything about the session at one moment.
type desktop struct {
	monitors []workspace.Monitor
	windows  []workspace.OpenWindow // On numbered spaces only, oldest first.
	spaces   []workspace.Space
	all      []workspace.OpenWindow
}

// frozen answers from one reading, so that everything worked out from it fits
// together, and the desktop isn't asked the same thing again.
type frozen struct {
	Session
	d desktop
}

func (f frozen) Monitors() ([]workspace.Monitor, error)   { return f.d.monitors, nil }
func (f frozen) Windows() ([]workspace.OpenWindow, error) { return f.d.all, nil }

func readDesktop(s Session) (desktop, error) {
	monitors, err := s.Monitors()
	if err == nil && len(monitors) == 0 {
		err = fmt.Errorf("no monitors")
	}
	if err != nil {
		return desktop{}, err
	}
	windows, err := s.Windows()
	if err != nil {
		return desktop{}, err
	}
	spaces, err := s.Spaces()
	if err != nil {
		return desktop{}, err
	}
	all := slices.Clone(windows)
	windows = slices.DeleteFunc(windows, func(w workspace.OpenWindow) bool { return w.WorkspaceID < 1 || w.Hidden })
	// The number behind a name goes by age, so moving a window never changes it.
	slices.SortStableFunc(windows, func(a, b workspace.OpenWindow) int {
		return cmp.Or(cmp.Compare(len(a.StableID), len(b.StableID)), strings.Compare(a.StableID, b.StableID))
	})
	return desktop{monitors, windows, spaces, all}, nil
}

// shown is the space the person is on.
func (d desktop) shown() int {
	for _, s := range d.spaces {
		if s.Focused {
			return s.ID
		}
	}
	for _, s := range d.spaces {
		if s.Shown {
			return s.ID
		}
	}
	return 1
}

// monitorOf returns the screen a space is on. One that isn't there yet opens on
// the screen that has the focus.
func (d desktop) monitorOf(space int) workspace.Monitor {
	for _, s := range d.spaces {
		for _, m := range d.monitors {
			if s.ID == space && s.MonitorID == m.ID {
				return m
			}
		}
	}
	if here := d.shown(); here != space {
		return d.monitorOf(here)
	}
	for _, m := range d.monitors {
		if m.Primary {
			return m
		}
	}
	return d.monitors[0]
}

func (d desktop) on(space int) []workspace.OpenWindow {
	var out []workspace.OpenWindow
	for _, w := range d.windows {
		if w.WorkspaceID == space {
			out = append(out, w)
		}
	}
	return out
}

func (d desktop) find(id string) (workspace.OpenWindow, bool) {
	for _, w := range d.windows {
		if w.WindowID == id {
			return w, true
		}
	}
	return workspace.OpenWindow{}, false
}

// name is what a window is called: its app, and a number when the space has
// more than one window of that app.
func (d desktop) name(w workspace.OpenWindow) string {
	name := appName(w.AppID)
	at, count := 0, 0
	for _, o := range d.on(w.WorkspaceID) {
		if appName(o.AppID) == name {
			count++
			if o.WindowID == w.WindowID {
				at = count
			}
		}
	}
	if count > 1 && at > 0 {
		return fmt.Sprintf("%s (%d)", name, at)
	}
	return name
}

// appName makes "org.mozilla.firefox" into "Firefox", and keeps the address of
// a web app, "chrome-app.example.com__-Default".
func appName(appID string) string {
	name := preview.SanitizePlainText(appID, 60)
	if site, ok := strings.CutPrefix(name, "chrome-"); ok && strings.Contains(site, "__") {
		name, _, _ = strings.Cut(site, "__")
	} else if i := strings.LastIndexByte(name, '.'); i >= 0 && i+1 < len(name) {
		name = name[i+1:]
	}
	if name == "" {
		return "?"
	}
	r := []rune(name)
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

func toPlace(r workspace.PixelRect, area workspace.PixelRect) place {
	n := workspace.Normalize(r, area)
	round := func(v float64) float64 { return math.Round(v*10000) / 10000 }
	return place{round(n.X), round(n.Y), round(n.W), round(n.H)}
}

func (p place) pixels(area workspace.PixelRect) workspace.PixelRect {
	return workspace.NormRect{X: p.X, Y: p.Y, W: p.W, H: p.H}.ToPixels(area)
}

// sceneOf describes one space. The windows it returns are the ones that a
// person sees in it, for telling later whether they are still the same.
func sceneOf(s Session, d desktop, space int, saved []savedLayout, undo bool) (sceneFrame, error) {
	mode, err := s.WorkspaceMode(space)
	if err != nil {
		return sceneFrame{}, err
	}
	area := d.monitorOf(space).WorkArea
	f := sceneFrame{
		Protocol: ProtocolVersion, Kind: kindScene, Space: space, Shown: d.shown(), Layout: string(mode),
		Width: area.W, Height: area.H, Spaces: []int{}, Windows: []sceneWindow{}, Saved: saved, Undo: undo,
	}
	for _, sp := range d.spaces {
		f.Spaces = append(f.Spaces, sp.ID)
	}
	if !slices.Contains(f.Spaces, space) {
		f.Spaces = append(f.Spaces, space)
		slices.Sort(f.Spaces)
	}
	for _, w := range d.on(space) {
		if len(f.Windows) == maxWindows {
			break
		}
		f.Windows = append(f.Windows, sceneWindow{
			ID: w.WindowID, Name: d.name(w), Title: preview.SanitizePlainText(w.Title, 100),
			Place: toPlace(w.Rect, area), Floating: w.Floating, Pinned: w.Pinned, Fullscreen: w.Fullscreen, Grouped: w.Grouped,
		})
	}
	return f, nil
}

// snapshotOf turns a space into a layout that can be restored.
func snapshotOf(s Session, d desktop, space int) (workspace.LayoutSnapshot, error) {
	mode, err := s.WorkspaceMode(space)
	if err != nil {
		return workspace.LayoutSnapshot{}, err
	}
	if mode == workspace.ModeScrolling {
		return workspace.LayoutSnapshot{}, refuse(reasonScrolling)
	}
	m := d.monitorOf(space)
	snap := workspace.LayoutSnapshot{
		SchemaVersion: 1, Name: fmt.Sprintf("Space %d", space), WorkspaceID: space, Mode: mode,
	}
	for _, w := range d.on(space) {
		if w.AppID == "" || w.Fullscreen || w.Grouped {
			continue
		}
		r := workspace.Normalize(w.Rect, m.WorkArea).Clamp()
		snap.Roles = append(snap.Roles, workspace.RoleSpec{
			RoleID: fmt.Sprintf("window-%d", len(snap.Roles)+1), AppID: w.AppID, MonitorID: m.ID,
			NormRect: &r, Floating: w.Floating, Pinned: w.Pinned, WindowRef: w.Ref(),
		})
	}
	if len(snap.Roles) == 0 {
		return workspace.LayoutSnapshot{}, refuse(reasonEmpty)
	}
	return snap, snap.Validate()
}
