package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	defaultReadTimeout  = 2 * time.Second
	defaultWriteTimeout = 2 * time.Second
)

// SnapshotProvider supplies the current read-only sanitized queue snapshot.
type SnapshotProvider func() QueueSnapshotFrame

// ChangeNotifier returns a channel that is closed at the next change of the
// queue. It has to be called before the snapshot it belongs to is taken.
type ChangeNotifier func() <-chan struct{}

// PeerCredentialCheck returns the peer UID for a Unix domain socket connection.
// Nil defaults to Linux SO_PEERCRED verification.
type PeerCredentialCheck func(*net.UnixConn) (uint32, error)

// ServerConfig configures the private per-user Unix-socket IPC server.
type ServerConfig struct {
	SocketPath   string
	Provider     SnapshotProvider
	Changed      ChangeNotifier // Optional. Without it a watch gets the first snapshot only.
	ExpectedUID  *uint32
	PeerUIDCheck PeerCredentialCheck
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

// Server serves read-only sanitized queue snapshots over a private per-user
// Unix domain socket with peer-credential and version-handshake enforcement.
type Server struct {
	cfg           ServerConfig
	expectedUID   uint32
	listener      *net.UnixListener
	claim         *os.File
	mu            sync.Mutex
	closed        bool
	done          chan struct{} // Closed by Close.
	wg            sync.WaitGroup
	rejectedPeers atomic.Int64
}

// DefaultSocketPath returns $XDG_RUNTIME_DIR/borderline/borderline.sock.
// It refuses to fall back to a shared directory like /tmp.
func DefaultSocketPath() (string, error) {
	rt := os.Getenv("XDG_RUNTIME_DIR")
	if rt == "" {
		return "", errors.New("XDG_RUNTIME_DIR is unset; refusing to place private socket in shared temp dir")
	}
	return filepath.Join(rt, "borderline", "borderline.sock"), nil
}

// NewServer prepares the private 0700 runtime directory, binds the 0600 Unix
// socket, and returns a ready-to-serve Server. It returns ErrSocketInUse when
// another service already answers on the socket path.
func NewServer(cfg ServerConfig) (*Server, error) {
	if cfg.Provider == nil {
		return nil, errors.New("ipc server requires a non-nil SnapshotProvider")
	}
	if cfg.SocketPath == "" {
		p, err := DefaultSocketPath()
		if err != nil {
			return nil, err
		}
		cfg.SocketPath = p
	}
	if cfg.ReadTimeout <= 0 {
		cfg.ReadTimeout = defaultReadTimeout
	}
	if cfg.WriteTimeout <= 0 {
		cfg.WriteTimeout = defaultWriteTimeout
	}
	if cfg.PeerUIDCheck == nil {
		cfg.PeerUIDCheck = peerUIDFromUnixConn
	}
	expectedUID := uint32(os.Getuid())
	if cfg.ExpectedUID != nil {
		expectedUID = *cfg.ExpectedUID
	}

	dir := filepath.Dir(cfg.SocketPath)
	if err := EnsurePrivateDir(dir); err != nil {
		return nil, err
	}
	claim, err := claimSocketPath(cfg.SocketPath)
	if err != nil {
		return nil, err
	}

	addr := &net.UnixAddr{Name: cfg.SocketPath, Net: "unix"}
	ln, err := net.ListenUnix("unix", addr)
	if err != nil {
		_ = claim.Close()
		return nil, fmt.Errorf("listen unix %s: %w", cfg.SocketPath, err)
	}
	if err := os.Chmod(cfg.SocketPath, 0o600); err != nil {
		_ = ln.Close()
		_ = claim.Close()
		return nil, fmt.Errorf("chmod socket 0600: %w", err)
	}

	return &Server{
		cfg:         cfg,
		expectedUID: expectedUID,
		listener:    ln,
		claim:       claim,
		done:        make(chan struct{}),
	}, nil
}

// SocketPath returns the active Unix socket path.
func (s *Server) SocketPath() string {
	return s.cfg.SocketPath
}

// RejectedPeers returns the number of connections rejected by peer UID checks.
func (s *Server) RejectedPeers() int64 {
	return s.rejectedPeers.Load()
}

// Serve accepts connections until ctx is cancelled or Close is called.
func (s *Server) Serve(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = s.Close()
		case <-done:
		}
	}()
	defer close(done)

	for {
		conn, err := s.listener.AcceptUnix()
		if err != nil {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed || errors.Is(err, net.ErrClosed) {
				s.wg.Wait()
				return nil
			}
			return err
		}
		s.wg.Add(1)
		go func(c *net.UnixConn) {
			defer s.wg.Done()
			s.handleConn(c)
		}(conn)
	}
}

// Close stops accepting new connections, removes the Unix socket file, and only
// then gives up the claim on its path. A successor needs that claim to start, so
// its socket is never the one removed.
func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	close(s.done)
	ln := s.listener
	s.mu.Unlock()

	err := ln.Close() // Also unlinks the socket file.
	_ = s.claim.Close()
	return err
}

func (s *Server) handleConn(conn *net.UnixConn) {
	defer conn.Close()

	uid, err := s.cfg.PeerUIDCheck(conn)
	if err != nil || uid != s.expectedUID {
		s.rejectedPeers.Add(1)
		_ = conn.SetWriteDeadline(time.Now().Add(s.cfg.WriteTimeout))
		_ = WriteBoundedFrame(conn, ErrorFrame{
			Protocol: ProtocolVersion,
			Kind:     KindError,
			Error:    "peer credential check failed",
		})
		return
	}

	reader := bufio.NewReaderSize(conn, 4096)
	handshaked := false

	for {
		select {
		case <-s.done:
			return // A peer that keeps asking must not hold up the end.
		default:
		}
		_ = conn.SetReadDeadline(time.Now().Add(s.cfg.ReadTimeout))
		raw, err := ReadBoundedFrame(reader)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				_ = conn.SetWriteDeadline(time.Now().Add(s.cfg.WriteTimeout))
				_ = WriteBoundedFrame(conn, ErrorFrame{
					Protocol: ProtocolVersion,
					Kind:     KindError,
					Error:    err.Error(),
				})
			}
			return
		}

		frame, err := ParseClientFrame(raw)
		if err != nil {
			_ = conn.SetWriteDeadline(time.Now().Add(s.cfg.WriteTimeout))
			_ = WriteBoundedFrame(conn, ErrorFrame{
				Protocol: ProtocolVersion,
				Kind:     KindError,
				Error:    err.Error(),
			})
			return
		}

		_ = conn.SetWriteDeadline(time.Now().Add(s.cfg.WriteTimeout))
		if !handshaked {
			if frame.Kind != KindHello {
				_ = WriteBoundedFrame(conn, ErrorFrame{
					Protocol: ProtocolVersion,
					Kind:     KindError,
					Error:    "handshake required: send hello first",
				})
				return
			}
			handshaked = true
			if err := WriteBoundedFrame(conn, HelloAckFrame{
				Protocol: ProtocolVersion,
				Kind:     KindHelloAck,
				ReadOnly: true,
			}); err != nil {
				return
			}
			continue
		}

		switch frame.Kind {
		case KindHello:
			if err := WriteBoundedFrame(conn, HelloAckFrame{
				Protocol: ProtocolVersion,
				Kind:     KindHelloAck,
				ReadOnly: true,
			}); err != nil {
				return
			}
		case KindGetSnapshot:
			snap := s.cfg.Provider()
			if err := WriteBoundedFrame(conn, snap); err != nil {
				return
			}
		case KindWatch:
			s.watch(conn, reader)
			return
		}
	}
}

// QuerySnapshot connects to sockPath, completes the borderline.ipc.v1 handshake,
// and fetches one bounded read-only QueueSnapshotFrame.
func QuerySnapshot(ctx context.Context, sockPath string) (QueueSnapshotFrame, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", sockPath)
	if err != nil {
		return QueueSnapshotFrame{}, err
	}
	defer conn.Close()

	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	}

	r := bufio.NewReaderSize(conn, 4096)
	if err := WriteBoundedFrame(conn, ClientFrame{Protocol: ProtocolVersion, Kind: KindHello}); err != nil {
		return QueueSnapshotFrame{}, err
	}
	ackRaw, err := ReadBoundedFrame(r)
	if err != nil {
		return QueueSnapshotFrame{}, err
	}
	var ack HelloAckFrame
	if err := json.Unmarshal(ackRaw, &ack); err != nil || ack.Protocol != ProtocolVersion || ack.Kind != KindHelloAck {
		return QueueSnapshotFrame{}, fmt.Errorf("unexpected handshake ack: %s", string(ackRaw))
	}

	if err := WriteBoundedFrame(conn, ClientFrame{Protocol: ProtocolVersion, Kind: KindGetSnapshot}); err != nil {
		return QueueSnapshotFrame{}, err
	}
	snapRaw, err := ReadBoundedFrame(r)
	if err != nil {
		return QueueSnapshotFrame{}, err
	}
	var snap QueueSnapshotFrame
	if err := json.Unmarshal(snapRaw, &snap); err != nil {
		return QueueSnapshotFrame{}, fmt.Errorf("decode queue snapshot: %w", err)
	}
	if snap.Protocol != ProtocolVersion || snap.Kind != KindQueueSnapshot {
		return QueueSnapshotFrame{}, fmt.Errorf("unexpected snapshot frame: protocol=%q kind=%q", snap.Protocol, snap.Kind)
	}
	return snap, nil
}

// EnsurePrivateDir makes dir and lets nobody but its owner use it.
func EnsurePrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create runtime dir %s: %w", dir, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("chmod runtime dir %s: %w", dir, err)
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("runtime dir %s has insecure permissions %04o", dir, fi.Mode().Perm())
	}
	return nil
}

func peerUIDFromUnixConn(conn *net.UnixConn) (uint32, error) {
	rawConn, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var (
		ucred   *syscall.Ucred
		sockErr error
	)
	err = rawConn.Control(func(fd uintptr) {
		ucred, sockErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	})
	if err != nil {
		return 0, err
	}
	if sockErr != nil {
		return 0, sockErr
	}
	return ucred.Uid, nil
}
