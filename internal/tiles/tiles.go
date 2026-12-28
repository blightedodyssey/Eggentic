// Package tiles goes to an agent in a window of the agent app. It is what a
// click on a card needs: the reducer in package queue decides and checks, the
// compositor brings the window to the front, and the app's door shows the tile.
//
// It can't do more than that. There is no code here that starts a program,
// answers an agent or types, and the door has no words for any of it.
package tiles

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
	"github.com/blightedodyssey/Eggentic/internal/queue"
)

// Compositor finds and focuses windows. live.Hyprland is one.
type Compositor interface {
	ListWindows() ([]queue.CompositorWindow, error)
	ActiveWindow() (string, error)
	FocusWindow(windowID string) error
}

// Adapter is a queue.FocusAdapter for tiles. A pane is one tile, and its
// session is the name of the window's sockets. It is for one goroutine.
type Adapter struct {
	Compositor
	dir string

	tile    map[string]string // what the app calls a pane, as it was read last
	session string            // the window that was asked last
}

// New returns an adapter for the apps that have their sockets in dir: what
// their agents do in dir/sources, and their doors, with the same names, in
// dir/doors.
func New(dir string, c Compositor) *Adapter {
	return &Adapter{Compositor: c, dir: dir, tile: map[string]string{}}
}

const suffix = ".sock"

func (a *Adapter) source(session string) string {
	return filepath.Join(a.dir, "sources", session+suffix)
}

func (a *Adapter) door(session string) string { return filepath.Join(a.dir, "doors", session+suffix) }

// Snapshot is what all open windows say now.
func (a *Adapter) Snapshot(epoch uint64) (queue.Snapshot, error) {
	snap := queue.Snapshot{Epoch: epoch}
	all, err := filepath.Glob(a.source("*"))
	if err != nil {
		return snap, err
	}
	for _, path := range all {
		session := strings.TrimSuffix(filepath.Base(path), suffix)
		panes, err := a.read(session)
		if errors.Is(err, queue.ErrNotFound) {
			continue // It closed just now, or was killed.
		}
		if err != nil {
			return snap, fmt.Errorf("read %s: %w", session, err)
		}
		snap.Panes = append(snap.Panes, panes...)
	}
	return snap, nil
}

// ReadPane reads one tile, and where its window is.
func (a *Adapter) ReadPane(paneID string) (queue.HerdrPane, error) {
	session, _, _ := strings.Cut(paneID, "/") // so it never leaves the folder
	panes, err := a.read(session)
	if err != nil {
		return queue.HerdrPane{}, err
	}
	for _, p := range panes {
		if p.Target.PaneID != paneID {
			continue
		}
		at, err := ask(a.door(session), "")
		switch {
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ECONNREFUSED):
			// An app without a door: nothing can go there.
		case err != nil: // One that hangs, or speaks another language.
			return p, err
		case at.Window == "":
			// It runs in no window, or can't tell in which, as in tmux.
		default:
			p.Detached, p.Busy = false, at.Busy
			p.AttachedClients = []queue.HerdrClient{{ClientID: session, WindowID: at.Window}}
		}
		return p, nil
	}
	return queue.HerdrPane{}, queue.ErrNotFound
}

// FocusPane has the app show a tile, the very one that was read last. If its
// tool was started again since, the app refuses.
func (a *Adapter) FocusPane(session, paneID string) error {
	tile := a.tile[paneID]
	if tile == "" || !strings.HasPrefix(paneID, session+"/") {
		return queue.ErrNotFound
	}
	a.session = session
	at, err := ask(a.door(session), tile)
	if err == nil && at.Tile != tile {
		err = fmt.Errorf("the app went to %.40q instead", at.Tile)
	}
	return err
}

// ActivePane is the tile that has the keyboard in the window that was asked
// last.
func (a *Adapter) ActivePane() (string, error) {
	if a.session == "" {
		return "", nil
	}
	return a.Keyboard(a.session)
}

// Keyboard is the tile that has the keyboard in one window, or "" when all of
// them have it, or when its tool was started again since it was read.
func (a *Adapter) Keyboard(session string) (string, error) {
	at, err := ask(a.door(session), "")
	if err != nil {
		return "", err
	}
	pane, _ := split(session, at.Tile)
	if at.Tile == "" || a.tile[pane] != at.Tile {
		return "", nil
	}
	return pane, nil
}

// split takes the generation off an app's name for a tile. The app counts it
// up each time it starts the tool in that tile: 2.claude.3 is the third one.
func split(session, tile string) (pane string, gen uint64) {
	if i := strings.LastIndexByte(tile, '.'); i > 0 {
		if n, err := strconv.ParseUint(tile[i+1:], 10, 64); err == nil {
			return session + "/" + tile[:i], n
		}
	}
	return session + "/" + tile, 1
}

// read is what one window says about its tiles now. Nobody knows yet where the
// window is, so they count as detached.
func (a *Adapter) read(session string) ([]queue.HerdrPane, error) {
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	var now *ipc.QueueSnapshotFrame
	err := ipc.Watch(ctx, a.source(session), func(f ipc.QueueSnapshotFrame) {
		if now == nil {
			now = &f
			cancel()
		}
	})
	switch {
	case now != nil:
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ECONNREFUSED):
		return nil, queue.ErrNotFound
	default:
		return nil, err
	}
	if now.Stale {
		return nil, errors.New("the app says that this is out of date")
	}
	panes := make([]queue.HerdrPane, 0, len(now.Items))
	for _, it := range now.Items {
		id, gen := split(session, it.ID)
		a.tile[id] = it.ID
		panes = append(panes, queue.HerdrPane{
			Target: queue.TargetIdentity{
				ProjectID: it.ProjectID, SessionID: session, PaneID: id,
				ProcessGen: gen, EventRev: now.Epoch, AgentName: it.AgentName,
			},
			State:   queue.AgentState(it.State),
			Summary: it.Summary,
			Source:  ipc.ProtocolVersion,
			// Blocked never implies approval, and an approval always blocks.
			TrustedStructuredApproval: it.TrustedStructuredApproval && it.State == string(queue.StateBlocked),
			Detached:                  true,
		})
	}
	return panes, nil
}
