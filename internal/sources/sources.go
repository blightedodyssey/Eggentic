// Package sources collects the agents of every app that offers them. Such an
// app puts a read-only socket that speaks borderline.ipc.v1 into one private
// folder, and takes it away when it closes. The service only listens: it finds
// the sockets by itself, reads them, and never sends anything but the request
// to be told of changes.
package sources

import (
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
	"github.com/blightedodyssey/Eggentic/internal/queue"
)

const suffix = ".sock"

// pauses are the waits before an app that is there, but can't be read, is tried
// again. The last one repeats, because an app that hangs can come back without
// a change in the folder.
var pauses = []time.Duration{time.Second, 5 * time.Second, 30 * time.Second}

// steady is how long a connection has to last for the pauses to begin anew.
const steady = time.Minute

// Set is what the apps say about their agents.
type Set struct {
	dir  string
	logf func(format string, args ...any)

	mu      sync.Mutex
	apps    map[string]*app
	epoch   uint64
	changed chan struct{}
}

type app struct {
	wake  chan struct{} // Something happened to its socket.
	items []ipc.SnapshotItem
	stale bool // Its cards may be out of date.
}

// Follow collects the agents of the apps in dir until ctx ends.
func Follow(ctx context.Context, dir string, logf func(format string, args ...any)) (*Set, error) {
	s := &Set{dir: dir, logf: logf, apps: map[string]*app{}, changed: make(chan struct{})}
	events, err := s.look()
	if err != nil {
		return nil, err
	}
	s.scan(ctx)
	go s.run(ctx, events)
	return s, nil
}

// look makes the folder and asks the kernel to report what happens in it.
func (s *Set) look() (*os.File, error) {
	// Only this one. The folder above it can be anybody's.
	if err := ipc.EnsurePrivateDir(s.dir); err != nil {
		return nil, err
	}
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, os.NewSyscallError("inotify_init1", err)
	}
	const mask = syscall.IN_CREATE | syscall.IN_MOVED_TO | syscall.IN_DELETE | syscall.IN_MOVED_FROM | syscall.IN_ONLYDIR | syscall.IN_DELETE_SELF | syscall.IN_MOVE_SELF
	if _, err := syscall.InotifyAddWatch(fd, s.dir, mask); err != nil {
		_ = syscall.Close(fd)
		return nil, os.NewSyscallError("inotify_add_watch", err)
	}
	return os.NewFile(uintptr(fd), "inotify"), nil
}

func (s *Set) run(ctx context.Context, events *os.File) {
	buf := make([]byte, 64<<10)
	for {
		stop := context.AfterFunc(ctx, func() { _ = events.Close() })
		for {
			n, err := events.Read(buf)
			if err != nil || gone(buf[:n]) {
				break
			}
			// What else happened does not matter: the folder says how things
			// are now.
			s.scan(ctx)
		}
		stop()
		_ = events.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			var err error
			if events, err = s.look(); err == nil {
				break
			}
			s.logf("can't look for agent apps in %s: %v", s.dir, err)
		}
		s.scan(ctx)
	}
}

// gone reports whether the folder itself was removed or moved, and the watch
// with it. There can be a new one with the same name already.
func gone(events []byte) bool {
	for len(events) >= syscall.SizeofInotifyEvent {
		// An event is wd, mask, cookie and the length of the name after it.
		if binary.NativeEndian.Uint32(events[4:])&(syscall.IN_DELETE_SELF|syscall.IN_MOVE_SELF|syscall.IN_IGNORED) != 0 {
			return true
		}
		events = events[syscall.SizeofInotifyEvent+int(binary.NativeEndian.Uint32(events[12:])):]
	}
	return false
}

// scan starts to follow the sockets that are new, and wakes those that follow
// one already. A name that starts with a dot is not ready yet.
func (s *Set) scan(ctx context.Context) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		s.logf("can't look for agent apps in %s: %v", s.dir, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.apps {
		select {
		case a.wake <- struct{}{}:
		default:
		}
	}
	for _, e := range entries {
		name := e.Name()
		if s.apps[name] != nil || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, suffix) || e.Type() != fs.ModeSocket {
			continue
		}
		a := &app{wake: make(chan struct{}, 1)}
		s.apps[name] = a
		go s.follow(ctx, name, a)
	}
}

// follow reads one app until its socket is gone or nobody listens on it.
func (s *Set) follow(ctx context.Context, name string, a *app) {
	path := filepath.Join(s.dir, name)
	for try := 0; ; {
		began := time.Now()
		err := ipc.Watch(ctx, path, func(f ipc.QueueSnapshotFrame) { s.set(a, f.Items, f.Stale) })
		if ctx.Err() != nil {
			return
		}
		if closed(path) {
			if s.drop(name, a) {
				return
			}
			continue
		}
		if time.Since(began) > steady {
			try = 0
		}
		if !a.stale { // Only this goroutine changes it.
			s.set(a, a.items, true)
		}
		pause := pauses[min(try, len(pauses)-1)]
		if try < len(pauses) { // After that it is no news any more.
			try++
			s.logf("%s can't be read, next try in %v: %v", name, pause, err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		case <-a.wake:
		}
	}
}

// closed reports whether an app has ended. A window that closes takes its
// socket away. One that was killed leaves it, but nobody listens on it.
func closed(path string) bool {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err == nil {
		_ = conn.Close()
	}
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)
}

// drop forgets an app, unless something happened to its socket meanwhile.
func (s *Set) drop(name string, a *app) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-a.wake:
		return false
	default:
	}
	delete(s.apps, name)
	if len(a.items) > 0 || a.stale {
		s.tell()
	}
	return true
}

func (s *Set) set(a *app, items []ipc.SnapshotItem, stale bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a.stale == stale && slices.Equal(a.items, items) {
		return
	}
	a.items, a.stale = items, stale
	s.tell()
}

// tell lets everybody know that something changed. The lock is held.
func (s *Set) tell() {
	s.epoch++
	close(s.changed)
	s.changed = make(chan struct{})
}

// Changed returns a channel that is closed at the next change.
func (s *Set) Changed() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changed
}

// first is the order in which agents are listed: those that wait for the
// person come before the others.
var first = map[queue.AgentState]int{queue.StateBlocked: 0, queue.StateWorking: 1, queue.StateDone: 2, queue.StateIdle: 3, queue.StateUnknown: 4}

// Snapshot is what all apps say now. It is stale while one of them can't be
// read.
func (s *Set) Snapshot() ipc.QueueSnapshotFrame {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(s.apps))
	for name := range s.apps {
		names = append(names, name)
	}
	sort.Strings(names)
	stats := queue.Stats{Epoch: s.epoch}
	var all []queue.ReviewItem
	for _, name := range names {
		a := s.apps[name]
		stats.Stale = stats.Stale || a.stale
		session := strings.TrimSuffix(name, suffix)
		for _, it := range a.items {
			state := queue.AgentState(it.State)
			if _, ok := first[state]; !ok {
				state = queue.StateUnknown
			}
			all = append(all, queue.ReviewItem{
				ID:      session + "/" + it.ID, // Two apps can use the same one.
				Target:  queue.TargetIdentity{ProjectID: it.ProjectID, AgentName: it.AgentName, SessionID: session, PaneID: it.ID},
				State:   state,
				Summary: it.Summary,
				// Blocked never implies approval, and an approval always blocks.
				TrustedStructuredApproval: it.TrustedStructuredApproval && state == queue.StateBlocked,
			})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return first[all[i].State] < first[all[j].State] })
	return ipc.BuildQueueSnapshotFrame(all, stats)
}
