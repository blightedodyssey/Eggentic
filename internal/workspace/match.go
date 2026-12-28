package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
)

// ReasonSeveral says why a role stays empty although its app is open: taking
// one of several windows from other workspaces would be a guess.
const ReasonSeveral = "several windows of this app are open on other workspaces"

// Ref names exactly this window for as long as it lives. The compositor can
// give the address of a closed window to a new one, so the address alone is
// not enough. A layout may keep it: it says nothing about the window.
func (w OpenWindow) Ref() string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%d\x00%s", w.WindowID, w.StableID, w.PID, w.AppID))
	return hex.EncodeToString(sum[:12])
}

// matchSnapshot finds the open window for each role. A role that was saved
// from the panel names its window. Once that window is gone, a window of the
// same app stands in, first one that is already on the workspace.
func matchSnapshot(snap LayoutSnapshot, monitors []Monitor, windows []OpenWindow) map[string]OpenWindow {
	used := make(map[string]bool, len(windows))
	matched := make(map[string]OpenWindow, len(snap.Roles))
	take := func(role RoleSpec, w OpenWindow) {
		used[w.WindowID] = true
		matched[role.RoleID] = w
	}
	for _, role := range snap.Roles {
		for _, w := range windows {
			if role.WindowRef != "" && !used[w.WindowID] && w.Ref() == role.WindowRef {
				take(role, w)
				break
			}
		}
	}
	if snap.OnlyNamed {
		return matched
	}
	for _, role := range snap.Roles {
		if _, done := matched[role.RoleID]; done {
			continue
		}
		if role.WindowRef == "" {
			if w, ok := findBestWindow(role, windows, used); ok {
				take(role, w)
			}
			continue
		}
		var here, elsewhere []OpenWindow
		for _, w := range windows {
			switch {
			case used[w.WindowID] || w.AppID != role.AppID || w.WorkspaceID < 1:
			case w.WorkspaceID == snap.WorkspaceID:
				here = append(here, w)
			default:
				elsewhere = append(elsewhere, w)
			}
		}
		if len(here) > 0 {
			take(role, nearest(role, monitors, here))
			continue
		}
		wanted := 0
		for _, r := range snap.Roles {
			if _, done := matched[r.RoleID]; !done && r.AppID == role.AppID {
				wanted++
			}
		}
		if len(elsewhere) > 0 && len(elsewhere) <= wanted {
			take(role, nearest(role, monitors, elsewhere))
		}
	}
	return matched
}

// severalElsewhere reports whether role is empty only because matchSnapshot
// would have had to guess.
func severalElsewhere(role RoleSpec, windows []OpenWindow, matched map[string]OpenWindow) bool {
	if role.WindowRef == "" {
		return false
	}
	taken := make(map[string]bool, len(matched))
	for _, w := range matched {
		taken[w.WindowID] = true
	}
	for _, w := range windows {
		if w.AppID == role.AppID && w.WorkspaceID >= 1 && !taken[w.WindowID] {
			return true
		}
	}
	return false
}

// nearest picks the window whose middle is closest to the place role wants.
func nearest(role RoleSpec, monitors []Monitor, windows []OpenWindow) OpenWindow {
	want := NormRect{X: 0, Y: 0, W: 1, H: 1}
	if role.NormRect != nil {
		want = *role.NormRect
	}
	best, bestAt := windows[0], math.Inf(1)
	for _, w := range windows {
		if d := distance(want, Normalize(w.Rect, monitorOf(w, monitors).WorkArea)); d < bestAt {
			best, bestAt = w, d
		}
	}
	return best
}

// monitorOf returns the monitor a window is on, or the primary one when that
// monitor is gone.
func monitorOf(w OpenWindow, monitors []Monitor) Monitor {
	for _, m := range monitors {
		if m.ID == w.MonitorID {
			return m
		}
	}
	return pickPrimaryMonitor(monitors)
}

// Normalize is the reverse of NormRect.ToPixels. It does not clamp, so a
// window that hangs over the edge of its monitor still says so.
func Normalize(r, workArea PixelRect) NormRect {
	if workArea.W <= 0 || workArea.H <= 0 {
		return NormRect{}
	}
	w, h := float64(workArea.W), float64(workArea.H)
	return NormRect{
		X: float64(r.X-workArea.X) / w, Y: float64(r.Y-workArea.Y) / h,
		W: float64(r.W) / w, H: float64(r.H) / h,
	}
}

// distance compares two places by their middles, and by size when those agree.
func distance(a, b NormRect) float64 {
	dx, dy := a.X+a.W/2-b.X-b.W/2, a.Y+a.H/2-b.Y-b.H/2
	return math.Hypot(dx, dy) + 0.01*(math.Abs(a.W-b.W)+math.Abs(a.H-b.H))
}

// MatchSnapshot returns the open window for each role of snap by role ID, and
// the roles that stay empty because of ReasonSeveral.
func MatchSnapshot(snap LayoutSnapshot, monitors []Monitor, windows []OpenWindow) (matched map[string]OpenWindow, several map[string]bool) {
	matched, several = matchSnapshot(snap, monitors, windows), map[string]bool{}
	for _, role := range snap.Roles {
		if _, ok := matched[role.RoleID]; !ok && severalElsewhere(role, windows, matched) {
			several[role.RoleID] = true
		}
	}
	return matched, several
}
