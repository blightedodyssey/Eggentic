package workspace

import (
	"fmt"
	"sort"
	"strings"
)

func buildPlan(snap LayoutSnapshot, monitors []Monitor, windows []OpenWindow, timedOut map[string]bool) RestorePlan {
	primary := pickPrimaryMonitor(monitors)
	monByID := make(map[string]Monitor, len(monitors))
	for _, m := range monitors {
		monByID[m.ID] = m
	}

	plan := RestorePlan{
		SnapshotName:     snap.Name,
		WorkspaceID:      snap.WorkspaceID,
		TargetMode:       snap.Mode,
		OmarchyLayout:    snap.Mode.OmarchyLayout(),
		PrimaryMonitorID: primary.ID,
	}

	plan.Actions = append(plan.Actions, PlannedAction{
		Kind:   ActionSetMode,
		Mode:   snap.Mode,
		Detail: fmt.Sprintf("apply mode %s via Omarchy layout %q on workspace %d", snap.Mode, snap.Mode.OmarchyLayout(), snap.WorkspaceID),
	})

	matched := matchSnapshot(snap, monitors, windows)
	matchedWinIDs := make(map[string]bool, len(matched))
	clampedSet := make(map[string]bool)

	type scrollPair struct {
		order int
		winID string
	}
	var scrollPairs []scrollPair
	var tiles []TileSlot
	var pins []PlannedAction

	for _, role := range snap.Roles {
		win, ok := matched[role.RoleID]
		if !ok {
			plan.MissingRoles++
			kind := ActionSkipMissing
			reason := "role window not open"
			if timedOut != nil && timedOut[role.RoleID] {
				kind = ActionWaitTimeout
				reason = "role window did not appear before wait deadline"
			}
			if severalElsewhere(role, windows, matched) {
				reason = ReasonSeveral
			}
			hint := strings.TrimSpace(role.RepairHint)
			if hint == "" {
				hint = fmt.Sprintf("open %s (%s) manually and re-run restore", role.RoleID, role.AppID)
			}
			plan.Actions = append(plan.Actions, PlannedAction{
				Kind:   kind,
				RoleID: role.RoleID,
				Detail: fmt.Sprintf("%s: %s (skipped; repair offered)", role.RoleID, reason),
			})
			plan.Repairs = append(plan.Repairs, RepairItem{
				RoleID:     role.RoleID,
				ProjectID:  role.ProjectID,
				AppID:      role.AppID,
				Reason:     reason,
				Suggestion: hint,
			})
			continue
		}

		plan.MatchedRoles++
		matchedWinIDs[win.WindowID] = true

		// Resolve target monitor; clamp to primary laptop monitor if unplugged.
		targetMon := primary
		if role.MonitorID != "" {
			if m, exists := monByID[role.MonitorID]; exists {
				targetMon = m
			} else {
				if !clampedSet[role.MonitorID] {
					clampedSet[role.MonitorID] = true
					plan.ClampedMonitors = append(plan.ClampedMonitors, role.MonitorID)
				}
				plan.Actions = append(plan.Actions, PlannedAction{
					Kind:      ActionClampMonitor,
					RoleID:    role.RoleID,
					WindowID:  win.WindowID,
					MonitorID: primary.ID,
					Detail:    fmt.Sprintf("monitor %q unavailable: clamping %s to primary monitor %q", role.MonitorID, role.RoleID, primary.ID),
				})
			}
		}

		plan.Actions = append(plan.Actions, PlannedAction{
			Kind:      ActionReuse,
			RoleID:    role.RoleID,
			WindowID:  win.WindowID,
			MonitorID: targetMon.ID,
			Detail:    fmt.Sprintf("reuse already-open window %s for role %s (no duplicate launch)", win.WindowID, role.RoleID),
		})

		switch snap.Mode {
		case ModeFreeform:
			nr := NormRect{X: 0.05, Y: 0.05, W: 0.45, H: 0.85}
			if role.NormRect != nil {
				nr = *role.NormRect
			}
			px := nr.ToPixels(targetMon.WorkArea)
			plan.Actions = append(plan.Actions, PlannedAction{
				Kind:       ActionPlaceFloat,
				RoleID:     role.RoleID,
				WindowID:   win.WindowID,
				MonitorID:  targetMon.ID,
				TargetRect: &px,
				Detail:     fmt.Sprintf("place floating %s on %s at %dx%d+%d+%d", role.RoleID, targetMon.ID, px.W, px.H, px.X, px.Y),
			})
		case ModeTiling:
			if role.NormRect != nil && !role.Floating && !role.Pinned {
				// ArrangeTiles gives it back its place once all are tiled.
				tiles = append(tiles, TileSlot{WindowID: win.WindowID, Rect: role.NormRect.ToPixels(targetMon.WorkArea)})
				plan.Actions = append(plan.Actions, PlannedAction{
					Kind: ActionTile, RoleID: role.RoleID, WindowID: win.WindowID,
					Detail: fmt.Sprintf("put %s into the tiles", role.RoleID),
				})
			} else if role.NormRect != nil {
				px := role.NormRect.ToPixels(targetMon.WorkArea)
				plan.Actions = append(plan.Actions, PlannedAction{
					Kind: ActionPlaceFloat, RoleID: role.RoleID, WindowID: win.WindowID,
					MonitorID: targetMon.ID, TargetRect: &px,
					Detail: fmt.Sprintf("place floating %s above the tiles", role.RoleID),
				})
			}
			if role.TileRatio > 0 {
				ratio := clampFloat(role.TileRatio, 0.15, 0.85)
				plan.Actions = append(plan.Actions, PlannedAction{
					Kind:      ActionResizeTile,
					RoleID:    role.RoleID,
					WindowID:  win.WindowID,
					MonitorID: targetMon.ID,
					TileRatio: ratio,
					Detail:    fmt.Sprintf("apply best-effort tile ratio %.2f to %s", ratio, role.RoleID),
				})
			}
		case ModeScrolling:
			scrollPairs = append(scrollPairs, scrollPair{order: role.ScrollOrder, winID: win.WindowID})
		}
		if role.Pinned {
			pins = append(pins, PlannedAction{
				Kind: ActionPin, RoleID: role.RoleID, WindowID: win.WindowID,
				Detail: fmt.Sprintf("keep %s on every workspace", role.RoleID),
			})
		}
	}

	if len(tiles) > 0 {
		plan.Actions = append(plan.Actions, PlannedAction{
			Kind: ActionArrangeTiles, Tiles: tiles,
			Detail: fmt.Sprintf("give %d tiles their places and best-effort sizes", len(tiles)),
		})
	}
	plan.Actions = append(plan.Actions, pins...)

	if snap.Mode == ModeScrolling && len(scrollPairs) > 0 {
		sort.SliceStable(scrollPairs, func(i, j int) bool {
			if scrollPairs[i].order != scrollPairs[j].order {
				return scrollPairs[i].order < scrollPairs[j].order
			}
			return scrollPairs[i].winID < scrollPairs[j].winID
		})
		ordered := make([]string, len(scrollPairs))
		for i, sp := range scrollPairs {
			ordered[i] = sp.winID
		}
		plan.Actions = append(plan.Actions, PlannedAction{
			Kind:        ActionOrderScroll,
			ScrollOrder: ordered,
			Detail:      fmt.Sprintf("preserve scrolling order (%d windows)", len(ordered)),
		})
	}

	// Never close unexpected apps on the workspace; explicitly record preservation.
	for _, w := range windows {
		if w.WorkspaceID == snap.WorkspaceID && !matchedWinIDs[w.WindowID] {
			plan.PreservedApps++
			plan.Actions = append(plan.Actions, PlannedAction{
				Kind:     ActionPreserveUnexpected,
				WindowID: w.WindowID,
				Detail:   fmt.Sprintf("preserve unexpected window %s (%s) untouched", w.WindowID, w.AppID),
			})
		}
	}

	sort.Strings(plan.ClampedMonitors)
	return plan
}

func allRolesMatched(snap LayoutSnapshot, monitors []Monitor, windows []OpenWindow) bool {
	return len(matchSnapshot(snap, monitors, windows)) == len(snap.Roles)
}

func findBestWindow(role RoleSpec, windows []OpenWindow, used map[string]bool) (OpenWindow, bool) {
	// Pass 1: exact (AppID + ProjectID + RoleID) match.
	for _, w := range windows {
		if used[w.WindowID] || w.AppID != role.AppID {
			continue
		}
		if role.ProjectID != "" && w.ProjectID != "" && w.ProjectID != role.ProjectID {
			continue
		}
		if w.RoleID != "" && w.RoleID == role.RoleID {
			return w, true
		}
	}
	// Pass 2: deterministic AppID (+ ProjectID when present).
	for _, w := range windows {
		if used[w.WindowID] || w.AppID != role.AppID {
			continue
		}
		if role.ProjectID != "" && w.ProjectID != "" && w.ProjectID != role.ProjectID {
			continue
		}
		return w, true
	}
	return OpenWindow{}, false
}

func pickPrimaryMonitor(monitors []Monitor) Monitor {
	for _, m := range monitors {
		if m.Primary {
			return m
		}
	}
	return monitors[0]
}
