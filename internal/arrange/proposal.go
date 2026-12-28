package arrange

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/preview"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

const (
	lifetime = 60 * time.Second // Of a preview.
	lateWait = 10 * time.Second // For windows that open after a restore.
	// A tile that gets pinned floats in this corner. It can be moved after.
	pinW, pinH = 0.36, 0.42
)

// proposal is one change that was previewed and not applied yet.
type proposal struct {
	id       string
	req      request
	meant    []workspace.OpenWindow // Whose places it changes.
	digest   string                 // Of everything the preview depends on.
	roles    map[string]string      // Restore: role ID to window.
	resolved preview.ResolvedProposal

	change workspace.Change
	layout workspace.LayoutSnapshot
	frame  previewFrame
}

// resolve works out what a request would do now, without doing it. It is run
// for the preview and again right before the change.
func resolve(s Session, eng *workspace.Engine, layouts Layouts, d desktop, req request, seen map[string]string) (proposal, error) {
	p := proposal{req: req, frame: previewFrame{
		Protocol: ProtocolVersion, Kind: kindPreview, Seconds: int(lifetime.Seconds()), Change: req.Change,
		After: []afterWindow{}, Leaving: []string{}, Missing: []string{}, Several: []string{},
		Brings: []fetched{}, Stays: []string{}, Twins: []string{}, ByHand: []string{},
	}}
	switch req.Change {
	case changeRestore:
		return p, p.restore(s, layouts, d)
	case changeUndo:
		return p, p.undo(eng, d)
	}
	return p, p.window(s, d, seen)
}

// same returns the window that was seen under id, if it is still there.
func same(d desktop, id string, seen map[string]string) (workspace.OpenWindow, error) {
	ref, known := seen[id]
	w, open := d.find(id)
	switch {
	case !known:
		return w, refuse(reasonUnknown)
	case !open:
		return w, refuse(reasonClosed)
	case w.Ref() != ref:
		return w, refuse(reasonReplaced)
	case w.Fullscreen:
		return w, refuse(reasonFullscreen)
	case w.Grouped:
		return w, refuse(reasonGrouped)
	}
	return w, nil
}

func (p *proposal) window(s Session, d desktop, seen map[string]string) error {
	w, err := same(d, p.req.Window, seen)
	if err != nil {
		return err
	}
	mode, err := s.WorkspaceMode(w.WorkspaceID)
	if err != nil {
		return err
	}
	m := d.monitorOf(w.WorkspaceID)
	p.meant = []workspace.OpenWindow{w}
	p.frame.Window = d.name(w)
	p.change = workspace.Change{Kind: workspace.ChangeKind(p.req.Change), WindowID: w.WindowID}
	after := afterWindow{ID: w.WindowID, Place: toPlace(w.Rect, m.WorkArea), Floating: w.Floating, Pinned: w.Pinned}

	switch p.change.Kind {
	case workspace.ChangeSwap:
		o, err := same(d, p.req.Other, seen)
		if err != nil {
			return err
		}
		if w.Floating || o.Floating || o.WorkspaceID != w.WorkspaceID || o.WindowID == w.WindowID {
			return refuse(reasonNotTiled)
		}
		if mode == workspace.ModeScrolling {
			return refuse(reasonScrolling)
		}
		p.meant = append(p.meant, o)
		p.change.OtherID = o.WindowID
		p.frame.Other = d.name(o)
		p.frame.After = append(p.frame.After, afterWindow{ID: o.WindowID, Place: after.Place})
		after.Place = toPlace(o.Rect, m.WorkArea)
	case workspace.ChangePlace:
		if p.req.Place == nil {
			return refuse(reasonUnknown)
		}
		p.change.MonitorID, p.change.Rect = m.ID, p.req.Place.pixels(m.WorkArea)
		after.Place, after.Floating = toPlace(p.change.Rect, m.WorkArea), true
	case workspace.ChangeTile:
		if !w.Floating {
			return refuse(reasonAlready)
		}
		if mode == workspace.ModeFreeform {
			return refuse(reasonNotTiled) // This space has no tiles.
		}
		after.Floating, after.Pinned = false, false
	case workspace.ChangeSpace:
		if w.Pinned {
			return refuse(reasonPinned)
		}
		if p.req.Space < 1 || p.req.Space > 99 {
			return refuse(reasonUnknown)
		}
		if p.req.Space == w.WorkspaceID {
			return refuse(reasonAlready)
		}
		p.change.WorkspaceID, p.frame.Space = p.req.Space, p.req.Space
		p.frame.Leaving = append(p.frame.Leaving, w.WindowID)
	case workspace.ChangePin:
		if w.Pinned {
			return refuse(reasonAlready)
		}
		if !w.Floating {
			corner := place{X: 1 - pinW - 0.02, Y: 1 - pinH - 0.03, W: pinW, H: pinH}
			p.change.MonitorID, p.change.Rect = m.ID, corner.pixels(m.WorkArea)
			after.Place = toPlace(p.change.Rect, m.WorkArea)
		}
		after.Floating, after.Pinned = true, true
	case workspace.ChangeUnpin:
		if !w.Pinned {
			return refuse(reasonAlready)
		}
		after.Pinned = false
	default:
		return refuse(reasonUnknown)
	}
	if len(p.frame.Leaving) == 0 {
		p.frame.After = append(p.frame.After, after)
	}
	p.bind(d, mode)
	return nil
}

func (p *proposal) restore(s Session, layouts Layouts, d desktop) error {
	snap, digest, err := layouts.load(p.req.Layout)
	if err != nil {
		return err
	}
	m := d.monitorOf(snap.WorkspaceID)
	screens := map[string]bool{}
	for _, mon := range d.monitors {
		screens[mon.ID] = true
	}
	for i, r := range snap.Roles {
		p.frame.ScreenGone = p.frame.ScreenGone || (r.MonitorID != "" && !screens[r.MonitorID])
		// A space is on one screen, and that is where its windows go.
		snap.Roles[i].MonitorID = m.ID
	}
	p.layout = snap
	p.frame.Space = snap.WorkspaceID
	if mode, err := s.WorkspaceMode(snap.WorkspaceID); err != nil {
		return err
	} else if mode != snap.Mode {
		p.frame.Layout = string(snap.Mode)
	}

	matched, several := workspace.MatchSnapshot(snap, d.monitors, d.windows)
	p.roles = map[string]string{}
	inLayout := map[string]bool{}
	guesses := map[string]int{}
	for _, r := range snap.Roles {
		w, ok := matched[r.RoleID]
		if !ok {
			if several[r.RoleID] {
				p.frame.Several = append(p.frame.Several, appName(r.AppID))
			} else {
				p.frame.Missing = append(p.frame.Missing, appName(r.AppID))
			}
			continue
		}
		p.meant = append(p.meant, w)
		p.roles[r.RoleID] = w.Ref()
		inLayout[w.WindowID] = true
		if r.WindowRef != "" && r.WindowRef != w.Ref() {
			guesses[appName(r.AppID)]++
		}
		if w.WorkspaceID != snap.WorkspaceID {
			p.frame.Brings = append(p.frame.Brings, fetched{appName(w.AppID), w.WorkspaceID})
		}
		if r.NormRect != nil {
			p.frame.After = append(p.frame.After, afterWindow{
				ID: w.WindowID, Place: toPlace(r.NormRect.ToPixels(m.WorkArea), m.WorkArea),
				Floating: r.Floating || snap.Mode == workspace.ModeFreeform, Pinned: r.Pinned,
			})
		}
	}
	if len(p.meant) == 0 {
		return refuse(reasonNoneOpen)
	}
	if err := p.movable(d); err != nil {
		return err
	}
	for _, r := range snap.Roles {
		if n := appName(r.AppID); guesses[n] > 1 {
			p.frame.Twins = append(p.frame.Twins, n)
			delete(guesses, n)
		}
	}
	for _, w := range d.on(snap.WorkspaceID) {
		if !inLayout[w.WindowID] {
			p.frame.Stays = append(p.frame.Stays, d.name(w))
		}
	}
	if len(p.frame.Missing) > 0 {
		p.frame.WaitFor = int(lateWait.Seconds())
	}
	p.digest = digestOf(digest, screenKey(d))
	return nil
}

func (p *proposal) undo(eng *workspace.Engine, d desktop) error {
	plan, err := eng.PlanUndo()
	if err != nil {
		return err
	}
	if !plan.Available {
		return refuse(reasonNoUndo)
	}
	p.frame.Space, p.frame.Layout, p.frame.Closed = plan.WorkspaceID, string(plan.Mode), plan.Closed
	refs := []string{plan.Digest, string(plan.Mode), fmt.Sprint(plan.Closed)}
	for _, back := range plan.PutBack {
		p.meant = append(p.meant, back)
		refs = append(refs, back.Ref())
		area := d.monitorOf(back.WorkspaceID).WorkArea
		p.frame.After = append(p.frame.After, afterWindow{
			ID: back.WindowID, Place: toPlace(back.Rect, area), Floating: back.Floating, Pinned: back.Pinned,
		})
		if now, ok := d.find(back.WindowID); ok && now.WorkspaceID != back.WorkspaceID {
			p.frame.Brings = append(p.frame.Brings, fetched{appName(back.AppID), now.WorkspaceID})
		}
	}
	for _, w := range plan.ByHand {
		p.frame.ByHand = append(p.frame.ByHand, d.name(w))
		refs = append(refs, "by hand", w.Ref())
	}
	if len(plan.PutBack) == 0 {
		return refuse(reasonNoUndo)
	}
	if err := p.movable(d); err != nil {
		return err
	}
	p.digest = digestOf(refs, screenKey(d))
	return nil
}

// movable: Hyprland neither moves nor pins a window in fullscreen, and takes
// the whole group along with a window that is in one.
func (p *proposal) movable(d desktop) error {
	for _, w := range p.meant {
		if !w.Fullscreen && !w.Grouped {
			continue
		}
		p.frame.Window = d.name(w)
		if w.Fullscreen {
			return refuse(reasonFullscreen)
		}
		return refuse(reasonGrouped)
	}
	return nil
}

// bind ties a change to what the person sees: these windows, in this state,
// on these screens.
func (p *proposal) bind(d desktop, mode workspace.Mode) {
	key := []any{p.req, string(mode), screenKey(d)}
	for _, w := range p.meant {
		key = append(key, w.Ref(), w.WorkspaceID, w.MonitorID, w.Floating, w.Pinned)
	}
	p.digest = digestOf(key...)
}

func screenKey(d desktop) string { return fmt.Sprint(d.monitors) }

func digestOf(parts ...any) string {
	raw, _ := json.Marshal(parts)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// stillHolds compares a proposal with what the same request means now. For a
// restore, windows that were missing may have come, and none may be gone.
func (p proposal) stillHolds(now proposal) bool {
	if p.digest != now.digest {
		return false
	}
	for role, ref := range p.roles {
		if now.roles[role] != ref {
			return false
		}
	}
	return true
}

// target and source are what the consent is tied to, see internal/preview.
func (p proposal) target() preview.TargetRef {
	return preview.TargetRef{Kind: "windows", ID: p.req.Change, WindowID: p.req.Window, Revision: p.digest}
}

func (p proposal) source() preview.ProposalSource {
	return preview.ProposalSource{Kind: preview.SourceLocalProcess, Origin: "arrange socket", ContentDigest: p.id}
}

var sideEffects = []string{"move windows"}

func (p proposal) typed() preview.Proposal {
	return preview.Proposal{
		Kind: preview.KindWindowLayout, Source: p.source(), ProjectID: "desktop", Target: p.target(),
		Operation: "arrange " + p.req.Change, RequiredPermission: "move windows",
		ContentRevision: p.digest, ToolRevision: ProtocolVersion, SideEffects: sideEffects,
		TTLSeconds: int(lifetime.Seconds()),
	}
}

// exact is the layout with the windows that the preview named, and no others.
func (p proposal) exact() workspace.LayoutSnapshot {
	l := p.layout
	l.OnlyNamed, l.Roles = true, nil
	for _, r := range p.layout.Roles {
		if ref := p.roles[r.RoleID]; ref != "" {
			r.WindowRef = ref
			l.Roles = append(l.Roles, r)
		}
	}
	return l
}
