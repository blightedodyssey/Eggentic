package ipc

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func startTestServer(t *testing.T, sockPath string, epoch uint64) *Server {
	t.Helper()
	srv, err := NewServer(ServerConfig{
		SocketPath: sockPath,
		Provider: func() QueueSnapshotFrame {
			return QueueSnapshotFrame{Protocol: ProtocolVersion, Kind: KindQueueSnapshot, Epoch: epoch}
		},
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	go func() { _ = srv.Serve(context.Background()) }()
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

func requireEpoch(t *testing.T, sockPath string, want uint64) {
	t.Helper()
	snap, err := QuerySnapshot(context.Background(), sockPath)
	if err != nil {
		t.Fatalf("QuerySnapshot failed: %v", err)
	}
	if snap.Epoch != want {
		t.Fatalf("answered by the wrong service: epoch %d, want %d", snap.Epoch, want)
	}
}

func requireSocketInUse(t *testing.T, sockPath string) {
	t.Helper()
	_, err := NewServer(ServerConfig{
		SocketPath: sockPath,
		Provider:   func() QueueSnapshotFrame { return QueueSnapshotFrame{} },
	})
	if !errors.Is(err, ErrSocketInUse) {
		t.Fatalf("expected ErrSocketInUse, got %v", err)
	}
}

func TestSecondServerLeavesTheRunningOneAlone(t *testing.T) {
	sockPath := filepath.Join(t.TempDir(), "runtime", "borderline.sock")
	first := startTestServer(t, sockPath, 1)

	requireSocketInUse(t, sockPath)
	requireEpoch(t, sockPath, 1)

	// Once the first service ends, the path is free again.
	if err := first.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	startTestServer(t, sockPath, 2)
	requireEpoch(t, sockPath, 2)
}

// A service that ends must never delete the socket of the one that follows it.
func TestSuccessorKeepsItsSocketWhilePredecessorCloses(t *testing.T) {
	sockPath := filepath.Join(t.TempDir(), "runtime", "borderline.sock")
	cfg := ServerConfig{SocketPath: sockPath, Provider: func() QueueSnapshotFrame { return QueueSnapshotFrame{} }}
	current, err := NewServer(cfg)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	for round := 0; time.Since(start) < 500*time.Millisecond; round++ {
		closed := make(chan struct{})
		go func(s *Server) {
			_ = s.Close()
			close(closed)
		}(current)
		for {
			current, err = NewServer(cfg)
			if err == nil {
				break
			}
			if !errors.Is(err, ErrSocketInUse) {
				t.Fatalf("round %d: %v", round, err)
			}
		}
		<-closed
		if _, err := os.Lstat(sockPath); err != nil {
			t.Fatalf("round %d: successor lost its socket: %v", round, err)
		}
	}
	_ = current.Close()
}

func TestServerRefusesSocketOfServiceWithoutLockFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "runtime")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	sockPath := filepath.Join(dir, "borderline.sock")
	older, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer older.Close()

	requireSocketInUse(t, sockPath)
	if _, err := os.Lstat(sockPath); err != nil {
		t.Fatalf("running service lost its socket file: %v", err)
	}
}

// leaveCrashedSocket returns a path with a socket file that nothing answers on.
func leaveCrashedSocket(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "runtime")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	sockPath := filepath.Join(dir, "borderline.sock")
	crashed, err := net.ListenUnix("unix", &net.UnixAddr{Name: sockPath, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	crashed.SetUnlinkOnClose(false)
	_ = crashed.Close()
	return sockPath
}

func TestServerReplacesSocketLeftByCrash(t *testing.T) {
	sockPath := leaveCrashedSocket(t)
	startTestServer(t, sockPath, 3)
	requireEpoch(t, sockPath, 3)
}

// Without the lock, two starters can both find the crashed socket dead, and the
// slower one then deletes the socket the faster one has just opened.
func TestOnlyOneOfManyStartersClaimsCrashedSocket(t *testing.T) {
	const starters = 8
	for round := 0; round < 50; round++ {
		sockPath := leaveCrashedSocket(t)
		claims := make(chan *os.File, starters)
		errs := make(chan error, starters)
		for i := 0; i < starters; i++ {
			go func() {
				claim, err := claimSocketPath(sockPath)
				claims <- claim
				errs <- err
			}()
		}
		won := 0
		for i := 0; i < starters; i++ {
			if claim := <-claims; claim != nil {
				won++
				defer claim.Close()
			}
			if err := <-errs; err != nil && !errors.Is(err, ErrSocketInUse) {
				t.Fatalf("round %d: %v", round, err)
			}
		}
		if won != 1 {
			t.Fatalf("round %d: %d starters claimed the socket, want 1", round, won)
		}
	}
}

func TestServerNeverOverwritesOrdinaryFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "runtime")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "borderline.sock")
	if err := os.WriteFile(path, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := NewServer(ServerConfig{
		SocketPath: path,
		Provider:   func() QueueSnapshotFrame { return QueueSnapshotFrame{} },
	})
	if err == nil {
		t.Fatal("expected a refusal for an ordinary file")
	}
	if got, _ := os.ReadFile(path); string(got) != "keep me" {
		t.Fatalf("ordinary file was changed: %q", got)
	}
}
