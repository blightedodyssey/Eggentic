package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/queue"
)

func TestServerHandshakeAndSanitizedSnapshot(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "runtime", "borderline.sock")

	items := []queue.ReviewItem{
		{
			ID: "item-1",
			Target: queue.TargetIdentity{
				ProjectID: "proj-forge",
				AgentName: "<b>claude</b>",
				PaneID:    "w1:p1",
			},
			State:                     queue.StateBlocked,
			Summary:                   "\x1b[31m<script>approve()</script>Waiting\nfor input",
			TrustedStructuredApproval: false,
		},
	}
	stats := queue.Stats{Epoch: 3, Stale: false, ItemCount: 1}

	srv, err := NewServer(ServerConfig{
		SocketPath: sockPath,
		Provider: func() QueueSnapshotFrame {
			return BuildQueueSnapshotFrame(items, stats)
		},
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	// Verify private directory (0700) and socket (0600) permissions.
	if fi, err := os.Stat(filepath.Dir(sockPath)); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("expected runtime dir mode 0700, got %v (err=%v)", fi.Mode().Perm(), err)
	}
	if fi, err := os.Stat(sockPath); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("expected socket mode 0600, got %v (err=%v)", fi.Mode().Perm(), err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()

	snap, err := QuerySnapshot(ctx, sockPath)
	if err != nil {
		t.Fatalf("QuerySnapshot failed: %v", err)
	}
	if snap.Protocol != ProtocolVersion || snap.Kind != KindQueueSnapshot || snap.Epoch != 3 || snap.Stale {
		t.Fatalf("unexpected snapshot header: %+v", snap)
	}
	if len(snap.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(snap.Items))
	}
	it := snap.Items[0]
	if it.TrustedStructuredApproval {
		t.Fatal("blocked state must never become trusted_structured_approval=true")
	}
	if strings.Contains(it.Summary, "<script>") || strings.Contains(it.Summary, "\x1b") || strings.Contains(it.AgentName, "<b>") {
		t.Fatalf("expected sanitized plain text, got agent=%q summary=%q", it.AgentName, it.Summary)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Serve returned error on clean shutdown: %v", err)
	}
	if _, err := os.Stat(sockPath); !os.IsNotExist(err) {
		t.Fatalf("expected socket file removed on Close, stat err=%v", err)
	}
}

func TestServerRejectsMismatchedPeerUID(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "runtime", "borderline.sock")

	srv, err := NewServer(ServerConfig{
		SocketPath: sockPath,
		Provider:   func() QueueSnapshotFrame { return QueueSnapshotFrame{Protocol: ProtocolVersion, Kind: KindQueueSnapshot} },
		PeerUIDCheck: func(*net.UnixConn) (uint32, error) {
			return uint32(os.Getuid()) + 1, nil
		},
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Serve(ctx) }()

	if _, err := QuerySnapshot(ctx, sockPath); err == nil {
		t.Fatal("expected peer UID mismatch to fail")
	}
	if srv.RejectedPeers() != 1 {
		t.Fatalf("expected RejectedPeers=1, got %d", srv.RejectedPeers())
	}
}

func TestServerRejectsConsentActionWrongProtocolAndOversizedFrame(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "runtime", "borderline.sock")

	srv, err := NewServer(ServerConfig{
		SocketPath: sockPath,
		Provider:   func() QueueSnapshotFrame { return QueueSnapshotFrame{Protocol: ProtocolVersion, Kind: KindQueueSnapshot} },
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Serve(ctx) }()

	sendRaw := func(payload string) ErrorFrame {
		t.Helper()
		conn, err := net.DialTimeout("unix", sockPath, time.Second)
		if err != nil {
			t.Fatalf("dial failed: %v", err)
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = conn.Write([]byte(payload + "\n"))
		raw, err := ReadBoundedFrame(bufio.NewReader(conn))
		if err != nil {
			t.Fatalf("read error frame failed: %v", err)
		}
		var ef ErrorFrame
		if err := json.Unmarshal(raw, &ef); err != nil {
			t.Fatalf("unmarshal error frame failed: %v", err)
		}
		return ef
	}

	// 1. Forged consent/approve message over local socket is rejected.
	ef1 := sendRaw(`{"protocol":"borderline.ipc.v1","kind":"approve"}`)
	if ef1.Kind != KindError || !strings.Contains(ef1.Error, "read-only") {
		t.Fatalf("expected read-only rejection for approve, got %+v", ef1)
	}

	// 2. Wrong protocol version rejected.
	ef2 := sendRaw(`{"protocol":"borderline.ipc.v999","kind":"hello"}`)
	if ef2.Kind != KindError || !strings.Contains(ef2.Error, "protocol") {
		t.Fatalf("expected protocol mismatch error, got %+v", ef2)
	}

	// 3. Oversized frame (> 64 KiB) rejected.
	oversized := `{"protocol":"borderline.ipc.v1","kind":"` + strings.Repeat("a", MaxFrameBytes+10) + `"}`
	ef3 := sendRaw(oversized)
	if ef3.Kind != KindError || !strings.Contains(ef3.Error, "64 KiB") {
		t.Fatalf("expected oversized frame error, got %+v", ef3)
	}
}
