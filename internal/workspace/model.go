package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Mode represents the three AETHER workspace continuity modes mapped onto
// Omarchy's workspace layout helpers (dwindle, scrolling, floating).
type Mode string

const (
	ModeTiling    Mode = "tiling"
	ModeScrolling Mode = "scrolling"
	ModeFreeform  Mode = "freeform"
)

// OmarchyLayout maps an AETHER mode to Omarchy's workspace-layout-toggle token.
func (m Mode) OmarchyLayout() string {
	switch m {
	case ModeTiling:
		return "dwindle"
	case ModeScrolling:
		return "scrolling"
	case ModeFreeform:
		return "floating"
	default:
		return ""
	}
}

// ParseMode accepts either AETHER mode names (tiling, scrolling, freeform) or
// Omarchy layout names (dwindle, scrolling, floating).
func ParseMode(raw string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "tiling", "dwindle":
		return ModeTiling, nil
	case "scrolling":
		return ModeScrolling, nil
	case "freeform", "floating":
		return ModeFreeform, nil
	default:
		return "", fmt.Errorf("unsupported workspace mode %q", raw)
	}
}

// NormRect describes a floating window position and size normalized to [0, 1]
// within a monitor's usable work area.
type NormRect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Clamp bounds a normalized rectangle cleanly inside [0, 1] with a minimum size.
func (r NormRect) Clamp() NormRect {
	const minSpan = 0.05
	w := clampFloat(r.W, minSpan, 1.0)
	h := clampFloat(r.H, minSpan, 1.0)
	x := clampFloat(r.X, 0.0, 1.0-w)
	y := clampFloat(r.Y, 0.0, 1.0-h)
	return NormRect{X: x, Y: y, W: w, H: h}
}

// PixelRect describes concrete screen pixels inside a monitor work area.
type PixelRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// ToPixels projects a normalized rectangle into a monitor's usable work area
// and guarantees the result stays clamped inside that monitor.
func (r NormRect) ToPixels(workArea PixelRect) PixelRect {
	if workArea.W <= 0 || workArea.H <= 0 {
		return PixelRect{}
	}
	c := r.Clamp()
	w := int(math.Round(c.W * float64(workArea.W)))
	h := int(math.Round(c.H * float64(workArea.H)))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w > workArea.W {
		w = workArea.W
	}
	if h > workArea.H {
		h = workArea.H
	}
	x := workArea.X + int(math.Round(c.X*float64(workArea.W)))
	y := workArea.Y + int(math.Round(c.Y*float64(workArea.H)))
	if x < workArea.X {
		x = workArea.X
	}
	if y < workArea.Y {
		y = workArea.Y
	}
	if x+w > workArea.X+workArea.W {
		x = workArea.X + workArea.W - w
	}
	if y+h > workArea.Y+workArea.H {
		y = workArea.Y + workArea.H - h
	}
	return PixelRect{X: x, Y: y, W: w, H: h}
}

// FitsInside reports whether rect lies completely within bounds.
func (p PixelRect) FitsInside(bounds PixelRect) bool {
	return p.W > 0 && p.H > 0 &&
		p.X >= bounds.X &&
		p.Y >= bounds.Y &&
		p.X+p.W <= bounds.X+bounds.W &&
		p.Y+p.H <= bounds.Y+bounds.H
}

// Monitor describes one available output's usable work area.
type Monitor struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	WorkArea PixelRect `json:"work_area"`
	Primary  bool      `json:"primary"`
	Scale    float64   `json:"scale"`
}

// RoleSpec defines one approved application role inside a saved layout snapshot.
// Stable ProjectID + RoleID + AppID are kept separate from ephemeral WindowIDs.
type RoleSpec struct {
	RoleID      string    `json:"role_id"`
	ProjectID   string    `json:"project_id"`
	AppID       string    `json:"app_id"`
	MonitorID   string    `json:"monitor_id,omitempty"`
	NormRect    *NormRect `json:"norm_rect,omitempty"`
	TileRatio   float64   `json:"tile_ratio,omitempty"`
	ScrollOrder int       `json:"scroll_order,omitempty"`
	Optional    bool      `json:"optional,omitempty"`
	Floating    bool      `json:"floating,omitempty"` // Floats, also on a tiling workspace.
	Pinned      bool      `json:"pinned,omitempty"`   // Floats on every workspace.
	WindowRef   string    `json:"window_ref,omitempty"`
	RepairHint  string    `json:"repair_hint,omitempty"`
}

// LayoutSnapshot is the offline-safe persisted snapshot format stored under
// $XDG_STATE_HOME/aether/. It stores zero raw audio, chat logs, or secrets.
type LayoutSnapshot struct {
	SchemaVersion int        `json:"schema_version"`
	Name          string     `json:"name"`
	ProjectID     string     `json:"project_id"`
	WorkspaceID   int        `json:"workspace_id"`
	Mode          Mode       `json:"mode"`
	Roles         []RoleSpec `json:"roles"`
	// OnlyNamed lets no other window stand in for the one that a role names. It
	// belongs to one restore and is never saved.
	OnlyNamed bool `json:"-"`
}

// Validate enforces structural safety invariants before planning or restoring.
func (s LayoutSnapshot) Validate() error {
	if s.SchemaVersion != 1 {
		return fmt.Errorf("unsupported layout snapshot schema_version %d (expected 1)", s.SchemaVersion)
	}
	if s.WorkspaceID < 1 {
		return fmt.Errorf("workspace_id must be >= 1 (got %d); negative/named IDs are unsafe", s.WorkspaceID)
	}
	if _, err := ParseMode(string(s.Mode)); err != nil {
		return err
	}
	seenRoles := make(map[string]bool, len(s.Roles))
	for _, r := range s.Roles {
		if strings.TrimSpace(r.RoleID) == "" {
			return errors.New("layout role missing role_id")
		}
		if strings.TrimSpace(r.AppID) == "" {
			return fmt.Errorf("layout role %q missing deterministic app_id", r.RoleID)
		}
		key := r.ProjectID + ":" + r.RoleID
		if seenRoles[key] {
			return fmt.Errorf("duplicate role %q in project %q", r.RoleID, r.ProjectID)
		}
		seenRoles[key] = true
	}
	return nil
}

// OpenWindow captures one live compositor window for matching and Undo.
type OpenWindow struct {
	WindowID    string    `json:"window_id"`
	AppID       string    `json:"app_id"`
	ProjectID   string    `json:"project_id,omitempty"`
	RoleID      string    `json:"role_id,omitempty"`
	WorkspaceID int       `json:"workspace_id"`
	MonitorID   string    `json:"monitor_id"`
	Floating    bool      `json:"floating"`
	Rect        PixelRect `json:"rect"`
	ScrollIndex int       `json:"scroll_index,omitempty"`
	StableID    string    `json:"stable_id,omitempty"`
	PID         int       `json:"pid,omitempty"`
	Title       string    `json:"-"` // Only ever shown, never written anywhere.
	Pinned      bool      `json:"pinned,omitempty"`
	Fullscreen  bool      `json:"fullscreen,omitempty"`
	Grouped     bool      `json:"grouped,omitempty"`
	Hidden      bool      `json:"hidden,omitempty"` // Behind another tab of its group.
	Focused     bool      `json:"focused,omitempty"`
}

// ActionKind enumerates auditable dry-run and applied workspace actions.
type ActionKind string

const (
	ActionSetMode            ActionKind = "set_mode"
	ActionReuse              ActionKind = "reuse"
	ActionPlaceFloat         ActionKind = "place_float"
	ActionResizeTile         ActionKind = "resize_tile"
	ActionOrderScroll        ActionKind = "order_scroll"
	ActionClampMonitor       ActionKind = "clamp_monitor"
	ActionSkipMissing        ActionKind = "skip_missing"
	ActionWaitTimeout        ActionKind = "wait_timeout"
	ActionPreserveUnexpected ActionKind = "preserve_unexpected"
	ActionTile               ActionKind = "tile"
	ActionPin                ActionKind = "pin"
	ActionArrangeTiles       ActionKind = "arrange_tiles"
)

// PlannedAction represents one dry-run or applied restore step.
type PlannedAction struct {
	Kind        ActionKind `json:"kind"`
	RoleID      string     `json:"role_id,omitempty"`
	WindowID    string     `json:"window_id,omitempty"`
	MonitorID   string     `json:"monitor_id,omitempty"`
	TargetRect  *PixelRect `json:"target_rect,omitempty"`
	TileRatio   float64    `json:"tile_ratio,omitempty"`
	ScrollOrder []string   `json:"scroll_order,omitempty"`
	Tiles       []TileSlot `json:"tiles,omitempty"`
	Mode        Mode       `json:"mode,omitempty"`
	Detail      string     `json:"detail"`
}

// RepairItem tells the user which missing role was skipped and how to repair it
// without automatically launching unapproved apps or resubmitting work.
type RepairItem struct {
	RoleID     string `json:"role_id"`
	ProjectID  string `json:"project_id"`
	AppID      string `json:"app_id"`
	Reason     string `json:"reason"`
	Suggestion string `json:"suggestion"`
}

// SideEffectCounts proves restore never closed unexpected apps, duplicated
// already-open projects, or resubmitted agent work.
type SideEffectCounts struct {
	ClosedUnexpected  int `json:"closed_unexpected"`
	ResubmittedWork   int `json:"resubmitted_work"`
	DuplicateLaunches int `json:"duplicate_launches"`
}

// RestorePlan is the zero-mutation dry-run output of Engine.Plan.
type RestorePlan struct {
	SnapshotName       string          `json:"snapshot_name"`
	WorkspaceID        int             `json:"workspace_id"`
	TargetMode         Mode            `json:"target_mode"`
	OmarchyLayout      string          `json:"omarchy_layout"`
	PrimaryMonitorID   string          `json:"primary_monitor_id"`
	ClampedMonitors    []string        `json:"clamped_monitors,omitempty"`
	Actions            []PlannedAction `json:"actions"`
	Repairs            []RepairItem    `json:"repairs,omitempty"`
	MatchedRoles       int             `json:"matched_roles"`
	MissingRoles       int             `json:"missing_roles"`
	PreservedApps      int             `json:"preserved_apps"`
}

// RestoreResult captures dry-run or applied execution results.
type RestoreResult struct {
	DryRun        bool             `json:"dry_run"`
	Applied       bool             `json:"applied"`
	UndoAvailable bool             `json:"undo_available"`
	Plan          RestorePlan      `json:"plan"`
	Warnings      []string         `json:"warnings,omitempty"`
	SideEffects   SideEffectCounts `json:"side_effects"`
}

// UndoResult captures the outcome of single-step layout Undo.
type UndoResult struct {
	Undone          bool             `json:"undone"`
	RestoredMode    Mode             `json:"restored_mode,omitempty"`
	RestoredWindows int              `json:"restored_windows"`
	SkippedClosed   int              `json:"skipped_closed"`
	KeptByHand      int              `json:"kept_by_hand,omitempty"`
	Reason          string           `json:"reason"`
	SideEffects     SideEffectCounts `json:"side_effects"`
}

// SaveSnapshot writes a layout snapshot atomically to disk (offline-safe).
func SaveSnapshot(path string, snap LayoutSnapshot) error {
	if err := snap.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create snapshot dir: %w", err)
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return fmt.Errorf("encode snapshot: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write snapshot temp: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename snapshot: %w", err)
	}
	return nil
}

// LoadSnapshot reads and validates an offline layout snapshot from disk.
func LoadSnapshot(path string) (LayoutSnapshot, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return LayoutSnapshot{}, fmt.Errorf("read snapshot: %w", err)
	}
	var snap LayoutSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return LayoutSnapshot{}, fmt.Errorf("parse snapshot: %w", err)
	}
	if err := snap.Validate(); err != nil {
		return LayoutSnapshot{}, err
	}
	return snap, nil
}

func clampFloat(v, minV, maxV float64) float64 {
	if math.IsNaN(v) || v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
