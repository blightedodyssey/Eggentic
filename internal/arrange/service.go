package arrange

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/preview"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

// Config is what a Service needs. Changed is optional: it returns a channel
// that gets a value after each change of the desktop, until ctx ends.
type Config struct {
	Session  Session
	Layouts  Layouts
	UndoPath string
	Changed  func(ctx context.Context) <-chan struct{}
	// SessionID names the desktop session, so that no consent outlives it.
	SessionID func() string
	Log       func(format string, args ...any)
	Now       func() time.Time
}

// Service does the arranging. One change at a time, whoever asks.
type Service struct {
	cfg  Config
	mu   sync.Mutex
	stop context.CancelFunc // Of the wait for windows that open late.
	late sync.WaitGroup     // That wait.

	uid      int           // Whose programs may connect.
	patience time.Duration // With one that is silent, or doesn't read.
}

// NewService returns a service over a running desktop.
func NewService(cfg Config) *Service {
	if cfg.Now == nil {
		// Without the clock that stands still while the laptop sleeps.
		cfg.Now = func() time.Time { return time.Now().Round(0) }
	}
	if cfg.Log == nil {
		cfg.Log = func(string, ...any) {}
	}
	if cfg.SessionID == nil {
		cfg.SessionID = func() string { return "desktop" }
	}
	return &Service{cfg: cfg, stop: func() {}, uid: os.Getuid(), patience: peerTimeout}
}

// engine works on the one saved Undo, which `borderline-panel restore --undo` shares, so
// it is read anew each time.
func (s *Service) engine(d workspace.Desk) *workspace.Engine {
	eng := workspace.NewEngine(d)
	eng.SetUndoPath(s.cfg.UndoPath)
	return eng
}

// scene describes a space, 0 for the one the person is on, and which windows
// that shows.
func (s *Service) scene(space int) (sceneFrame, map[string]string, error) {
	d, err := readDesktop(s.cfg.Session)
	if err != nil {
		return sceneFrame{}, nil, err
	}
	if space == 0 {
		space = d.shown()
	}
	undo := false
	if plan, err := s.engine(frozen{s.cfg.Session, d}).PlanUndo(); err == nil {
		undo = len(plan.PutBack) > 0
	}
	f, err := sceneOf(s.cfg.Session, d, space, s.cfg.Layouts.list(space), undo)
	if err != nil {
		return sceneFrame{}, nil, err
	}
	seen := make(map[string]string, len(f.Windows))
	for _, shown := range f.Windows {
		if w, ok := d.find(shown.ID); ok {
			seen[w.WindowID] = w.Ref()
		}
	}
	return f, seen, nil
}

func (s *Service) unlocked() error {
	if locked, err := s.cfg.Session.Locked(); err != nil {
		return errors.Join(refuse(reasonNoDesktop), err)
	} else if locked {
		return refuse(reasonLocked)
	}
	return nil
}

func (s *Service) resolve(req request, seen map[string]string) (proposal, error) {
	d, err := readDesktop(s.cfg.Session)
	if err != nil {
		return proposal{req: req}, err
	}
	now := frozen{s.cfg.Session, d}
	return resolve(now, s.engine(now), s.cfg.Layouts, d, req, seen)
}

// propose previews a change. seen are the windows on the person's screen.
func (s *Service) propose(req request, seen map[string]string) (proposal, error) {
	if err := s.unlocked(); err != nil {
		return proposal{req: req}, err
	}
	p, err := s.resolve(req, seen)
	if err != nil {
		return p, err
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return p, err
	}
	p.id = hex.EncodeToString(raw[:])
	p.frame.Proposal = p.id
	p.resolved, err = preview.Resolve(p.typed(), s.cfg.Now())
	return p, err
}

// recheck reports why a proposal can't be applied any more, or nil.
func (s *Service) recheck(p proposal) (proposal, error) {
	seen := make(map[string]string, len(p.meant))
	for _, w := range p.meant {
		seen[w.WindowID] = w.Ref()
	}
	now, err := s.resolve(p.req, seen)
	if err != nil {
		return now, err
	}
	if !p.stillHolds(now) {
		d, err := readDesktop(s.cfg.Session)
		if err != nil {
			return now, err
		}
		for id, ref := range seen {
			if w, open := d.find(id); !open {
				return now, refuse(reasonClosed)
			} else if w.Ref() != ref {
				return now, refuse(reasonReplaced)
			}
		}
		return now, refuse(reasonChanged)
	}
	return now, nil
}

// apply does what a preview said, if the panel on the screen asks for it and
// nothing it depends on has changed.
func (s *Service) apply(p proposal, pid int, late func(window string)) (resultFrame, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	res := resultFrame{
		Protocol: ProtocolVersion, Kind: kindResult, Outcome: outcomeDone, Change: p.req.Change,
		Window: p.frame.Window, Space: p.frame.Space, Missing: []string{},
	}
	locked, err := s.cfg.Session.Locked()
	if err != nil {
		return res, errors.Join(refuse(reasonNoDesktop), err)
	}
	session := preview.SessionState{SessionID: s.cfg.SessionID(), Unlocked: !locked}
	surface := preview.SurfaceLocalSocket
	if open, err := s.cfg.Session.PanelOpen(pid); err != nil {
		return res, errors.Join(refuse(reasonNoDesktop), err)
	} else if open {
		surface = preview.SurfaceTrustedReview
	}
	// The contract of internal/preview: consent comes from the open panel of an
	// unlocked session, for this preview, and is used up by the check below.
	auth := preview.NewAuthorizer(s.cfg.Now)
	grant, decision := auth.Approve(preview.ApprovalRequest{
		Surface: surface, Session: session, Proposal: p.resolved, ExpectedDigest: p.resolved.Digest,
	})
	if !decision.Allowed {
		return res, refuse(reasonFor(decision.Reason))
	}
	now, err := s.recheck(p)
	if err != nil {
		return res, err
	}
	decision = auth.Consume(preview.ExecutionCheck{
		Token: grant.Token, Session: session, CurrentTarget: now.target(), CurrentSource: p.source(),
		CurrentContentRevision: now.digest, CurrentToolRevision: ProtocolVersion, RequestedSideEffects: sideEffects,
	})
	if !decision.Allowed {
		return res, refuse(reasonFor(decision.Reason))
	}

	s.stop() // Whatever an earlier restore still waits for.
	guard := workspace.NewGuard(s.cfg.Session, s.unlocked, now.meant)
	eng := s.engine(guard)
	switch p.req.Change {
	case changeRestore:
		res.Missing = append(res.Missing, now.frame.Missing...)
		// None of the windows that are open now can open late.
		d, readErr := readDesktop(s.cfg.Session)
		if readErr != nil {
			return res, readErr
		}
		known := map[string]bool{}
		for _, w := range d.all {
			known[w.Ref()] = true
		}
		_, err = eng.Apply(now.exact(), workspace.ApplyOptions{})
		if d, readErr := readDesktop(s.cfg.Session); readErr == nil {
			for _, w := range now.meant { // One can have closed on the way.
				if left, open := d.find(w.WindowID); !open || left.Ref() != w.Ref() {
					res.Missing = append(res.Missing, appName(w.AppID))
				}
			}
		}
		if err == nil && len(now.frame.Missing) > 0 {
			ctx, cancel := context.WithTimeout(context.Background(), lateWait)
			s.stop = cancel
			guard.KeepFocus() // By then the person may be typing elsewhere.
			s.late.Add(1)
			go func() {
				defer s.late.Done()
				s.waitForLate(ctx, cancel, eng, guard, now, known, late)
			}()
		}
	case changeUndo:
		_, err = eng.Undo()
	default:
		err = eng.Change(now.change)
	}
	if errors.Is(err, workspace.ErrUndoNotKept) {
		s.cfg.Log("arrange: it is done, but: %v", err)
		err = nil
	}
	if errors.Is(err, workspace.ErrModeRefused) {
		return res, errors.Join(refuse(reasonLayout), err)
	}
	if err != nil && guard.Started() {
		err = halfway{err}
	}
	return res, err
}

// halfway is an error that came when something had been changed already.
type halfway struct{ error }

func (h halfway) Unwrap() error { return h.error }

func reasonFor(r preview.RejectReason) string {
	switch r {
	case preview.ReasonUntrustedSurface:
		return reasonNoPanel
	case preview.ReasonSessionLocked:
		return reasonLocked
	case preview.ReasonExpired:
		return reasonExpired
	case preview.ReasonReplayed:
		return reasonUsed
	}
	return reasonChanged
}

// finish ends the wait for late windows. A step that is running still gets to
// its end, because halfway tiles can be floating.
func (s *Service) finish() {
	s.mu.Lock()
	s.stop()
	s.mu.Unlock()
	s.late.Wait()
}

// waitForLate gives windows that open shortly after a restore their place too.
// It belongs to the same consent, also when the panel has closed by then, and
// stops at the next change, at a lock, or when the time is up. What was moved
// by hand meanwhile stays. It never opens anything itself.
func (s *Service) waitForLate(ctx context.Context, cancel context.CancelFunc, eng *workspace.Engine, guard *workspace.Guard, p proposal, known map[string]bool, late func(string)) {
	defer cancel()
	var changed <-chan struct{}
	if s.cfg.Changed != nil {
		changed = s.cfg.Changed(ctx)
	}
	hand := map[string]bool{} // Moved by hand, as far as was seen on the way.
	missing := func(r workspace.RoleSpec) bool { return p.roles[r.RoleID] == "" }
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-changed:
			if !ok {
				changed = nil
			}
		case <-time.After(time.Second): // In case an event got lost.
		}
		if done := func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			if ctx.Err() != nil || s.unlocked() != nil {
				return true
			}
			d, err := readDesktop(s.cfg.Session)
			if err != nil {
				return true
			}
			byHand, otherMode, err := eng.SinceRestore()
			if err != nil || otherMode {
				return true
			}
			for ref := range byHand {
				hand[ref] = true
			}
			// Each role that has a window keeps that one.
			layout := p.layout
			layout.Roles = slices.Clone(layout.Roles)
			for i, r := range layout.Roles {
				if ref := p.roles[r.RoleID]; ref != "" {
					layout.Roles[i].WindowRef = ref
				}
			}
			// Nor does another window take the place of one that has closed.
			ours, open := map[string]bool{}, map[string]bool{}
			for _, ref := range p.roles {
				ours[ref] = true
			}
			var fit []workspace.OpenWindow
			for _, w := range d.windows {
				open[w.Ref()] = true
				if ours[w.Ref()] || !known[w.Ref()] {
					fit = append(fit, w)
				}
			}
			layout.Roles = slices.DeleteFunc(layout.Roles, func(r workspace.RoleSpec) bool { return !missing(r) && !open[p.roles[r.RoleID]] })
			matched, _ := workspace.MatchSnapshot(layout, d.monitors, fit)
			came := map[string]workspace.OpenWindow{}
			for i, r := range layout.Roles {
				if w, ok := matched[r.RoleID]; ok && missing(r) {
					came[r.RoleID] = w
					layout.Roles[i].WindowRef = w.Ref()
					p.roles[r.RoleID] = w.Ref()
					guard.Mean(w)
				}
			}
			if len(came) == 0 {
				return false
			}
			// Floating windows that have their place already are left alone.
			layout.Roles = slices.DeleteFunc(layout.Roles, func(r workspace.RoleSpec) bool {
				_, isNew := came[r.RoleID]
				return missing(r) || !isNew && (hand[p.roles[r.RoleID]] || r.Floating || r.Pinned || layout.Mode == workspace.ModeFreeform)
			})
			layout.OnlyNamed = true
			_, err = eng.Apply(layout, workspace.ApplyOptions{Continue: true})
			if err != nil {
				s.cfg.Log("arrange: a window that opened late: %v", err)
				return true
			}
			if d, err = readDesktop(s.cfg.Session); err != nil {
				return true
			}
			for _, r := range layout.Roles {
				w, isNew := came[r.RoleID]
				if now, open := d.find(w.WindowID); isNew && open && now.Ref() == w.Ref() && (now.WorkspaceID == layout.WorkspaceID || now.Pinned) {
					late(appName(r.AppID))
				}
			}
			return !slices.ContainsFunc(p.layout.Roles, missing)
		}(); done {
			return
		}
	}
}

// save remembers a space as it is.
func (s *Service) save(space, pid int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unlocked(); err != nil {
		return err
	}
	if open, err := s.cfg.Session.PanelOpen(pid); err != nil {
		return errors.Join(refuse(reasonNoDesktop), err)
	} else if !open {
		return refuse(reasonNoPanel)
	}
	d, err := readDesktop(s.cfg.Session)
	if err != nil {
		return err
	}
	snap, err := snapshotOf(s.cfg.Session, d, space)
	if err != nil {
		return err
	}
	if err := s.cfg.Layouts.save(snap); err != nil {
		return errors.Join(refuse(reasonDisk), err)
	}
	return nil
}
