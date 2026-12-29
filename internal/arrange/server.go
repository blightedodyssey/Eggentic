package arrange

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

const (
	peerTimeout = 2 * time.Second        // To say hello, and to take an answer.
	scenePause  = 150 * time.Millisecond // Shortest time between two scenes.
	maxPeers    = 8
	maxUsed     = 32
)

// SocketPath returns the arrange socket that belongs to the main one. Whoever
// holds the claim on the main one is the only user of this one too.
func SocketPath(mainSocket string) string {
	return strings.TrimSuffix(mainSocket, ".sock") + "-arrange.sock"
}

// Serve answers on socketPath until ctx ends. The caller has to hold the claim
// on the main socket, so a file that is there already is from a crash.
func (s *Service) Serve(ctx context.Context, socketPath string) error {
	if err := ipc.EnsurePrivateDir(filepath.Dir(socketPath)); err != nil {
		return err
	}
	if fi, err := os.Lstat(socketPath); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return fmt.Errorf("refusing to overwrite non-socket path %s", socketPath)
		}
		if err := os.Remove(socketPath); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: socketPath, Net: "unix"})
	if err != nil {
		return err
	}
	if err := os.Chmod(socketPath, 0o600); err != nil {
		_ = ln.Close()
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	defer ln.Close()

	var wg sync.WaitGroup
	defer func() {
		wg.Wait() // Then nobody can start another wait.
		s.finish()
	}()
	peers := make(chan struct{}, maxPeers)
	for {
		conn, err := ln.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		select {
		case peers <- struct{}{}:
		default:
			_ = conn.Close()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-peers }()
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			defer stop()
			(&peer{service: s, conn: conn}).run(ctx)
		}()
	}
}

// peer is one connection. A preview belongs to it, and is gone with it.
type peer struct {
	service *Service
	conn    *net.UnixConn
	pid     int

	mu      sync.Mutex // Guards all below, and writing.
	space   int
	looking bool
	seen    map[string]string // Window ID to ref, as last shown.
	pending *proposal
	used    []string
}

func (p *peer) run(ctx context.Context) {
	defer p.conn.Close()
	uid, pid, err := peerOf(p.conn)
	if err != nil || uid != p.service.uid {
		p.fail(errors.New("peer credential check failed"))
		return
	}
	p.pid = pid

	r := bufio.NewReaderSize(p.conn, 4096)
	_ = p.conn.SetReadDeadline(time.Now().Add(p.service.patience))
	first, err := p.next(r)
	if err != nil || first.Kind != kindHello {
		p.fail(errors.New("handshake required: send hello first"))
		return
	}
	_ = p.conn.SetReadDeadline(time.Time{})
	p.send(helloFrame{ProtocolVersion, kindHelloAck})

	if p.service.cfg.Changed != nil {
		changed := p.service.cfg.Changed(ctx)
		go func() {
			for range changed {
				p.changed()
				select {
				case <-time.After(scenePause):
				case <-ctx.Done():
				}
			}
		}()
	}
	for {
		req, err := p.next(r)
		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				p.fail(err)
			}
			return
		}
		p.answer(req)
	}
}

func (p *peer) next(r *bufio.Reader) (request, error) {
	raw, err := ipc.ReadBoundedFrame(r)
	if err != nil {
		return request{}, err
	}
	return parseRequest(raw)
}

func (p *peer) send(frame any) {
	_ = p.conn.SetWriteDeadline(time.Now().Add(p.service.patience))
	if err := ipc.WriteBoundedFrame(p.conn, frame); err != nil {
		_ = p.conn.Close()
	}
}

func (p *peer) fail(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.send(errorFrame{ProtocolVersion, kindError, err.Error()})
}

func (p *peer) answer(req request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch req.Kind {
	case kindLook:
		if req.Space < 0 || req.Space > 99 {
			req.Space = 0
		}
		p.space, p.looking = req.Space, true
		p.show()
	case kindPropose:
		p.pending = nil // One at a time, so an older preview is over.
		got, err := p.service.propose(req, p.seen)
		if err != nil {
			p.refused(got, err, outcomeRefused)
			return
		}
		p.pending = &got
		p.send(got.frame)
	case kindDrop:
		p.pending = nil
	case kindApply:
		p.apply(req.Proposal)
	case kindSave:
		res := resultFrame{Protocol: ProtocolVersion, Kind: kindResult, Outcome: outcomeDone, Change: changeSave, Space: req.Space, Missing: []string{}}
		if err := p.service.save(req.Space, p.pid); err != nil {
			p.refused(proposal{req: request{Change: changeSave}}, err, outcomeRefused)
			return
		}
		p.send(res)
		p.show()
	}
}

func (p *peer) apply(id string) {
	if p.pending == nil || p.pending.id != id {
		reason := reasonUnknown
		if slices.Contains(p.used, id) {
			reason = reasonUsed
		}
		p.refused(proposal{}, refuse(reason), outcomeRefused)
		return
	}
	todo := *p.pending
	p.pending = nil // Used up, whatever comes of it.
	p.used = append(p.used, id)[max(0, len(p.used)+1-maxUsed):]
	res, err := p.service.apply(todo, p.pid, func(window string) {
		go func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.send(resultFrame{
				Protocol: ProtocolVersion, Kind: kindResult, Outcome: outcomeLate, Change: changeRestore, Window: window, Missing: []string{},
			})
			p.show()
		}()
	})
	if err != nil {
		p.refused(todo, err, outcomeFailed)
	} else {
		p.send(res)
	}
	p.show()
}

// refused tells why something wasn't done. Any error that isn't a refusal
// happened on the way, and then outcome says how far it came.
func (p *peer) refused(what proposal, err error, outcome string) {
	res := resultFrame{
		Protocol: ProtocolVersion, Kind: kindResult, Outcome: outcome, Change: what.req.Change,
		Window: what.frame.Window, Space: what.frame.Space, Missing: []string{},
	}
	var r refusal
	switch {
	case errors.As(err, &r):
		res.Reason = r.reason
		if !errors.As(err, &halfway{}) {
			res.Outcome = outcomeRefused
		}
	case errors.Is(err, workspace.ErrWindowNotFound):
		res.Reason = reasonClosed
	case outcome == outcomeRefused:
		res.Reason = reasonNoDesktop
	}
	if res.Outcome == outcomeFailed || r.reason == "" || r.reason == reasonNoDesktop || r.reason == reasonDisk || r.reason == reasonLayout {
		p.service.cfg.Log("arrange: %s: %v", what.req.Change, err)
	}
	p.send(res)
}

// show sends the space as it is now.
func (p *peer) show() {
	if !p.looking {
		return
	}
	f, seen, err := p.service.scene(p.space)
	if err != nil {
		p.refused(proposal{req: request{Change: changeLook}}, err, outcomeRefused)
		return
	}
	p.seen = seen
	p.send(f)
}

// changed is called when something on the desktop has changed.
func (p *peer) changed() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pending != nil {
		if _, err := p.service.recheck(*p.pending); err != nil {
			old := *p.pending
			p.pending = nil
			p.refused(old, err, outcomeRefused)
		}
	}
	p.show()
}

func peerOf(conn *net.UnixConn) (uid, pid int, err error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, 0, err
	}
	var cred *syscall.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return 0, 0, err
	}
	if credErr != nil {
		return 0, 0, credErr
	}
	return int(cred.Uid), int(cred.Pid), nil
}
