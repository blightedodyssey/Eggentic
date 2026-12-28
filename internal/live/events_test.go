package live

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
	"github.com/blightedodyssey/Eggentic/internal/queue"
)

type fakeSnapshotSource struct {
	mu      sync.Mutex
	calls   []string
	adapter *queue.FakeAdapter
	panesFn func(epoch uint64) []queue.HerdrPane
}

func (f *fakeSnapshotSource) Snapshot(epoch uint64) (queue.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "snapshot")
	panes := f.panesFn(epoch)
	for _, p := range panes {
		f.adapter.Panes[p.Target.PaneID] = p
	}
	return queue.Snapshot{Epoch: epoch, Panes: panes}, nil
}

type chanEventStream struct {
	ch     chan queue.Event
	closed chan struct{}
	once   sync.Once
}

func (s *chanEventStream) Next(ctx context.Context) (queue.Event, error) {
	select {
	case <-ctx.Done():
		return queue.Event{}, ctx.Err()
	case ev, ok := <-s.ch:
		if !ok {
			return queue.Event{}, io.EOF
		}
		return ev, nil
	}
}

func (s *chanEventStream) Close() error {
	s.once.Do(func() { close(s.closed) })
	return nil
}

func TestEventSyncInventorySubscribeReconcileAndDisconnect(t *testing.T) {
	adapter := queue.NewFakeAdapter("win-prior")
	reducer := queue.NewReducer(adapter)

	pane := queue.HerdrPane{
		Target: queue.TargetIdentity{
			MachineID: "node-test", ProjectID: "proj-forge", SessionID: "sess-1",
			PaneID: "w1:p1", ProcessGen: 1, EventRev: 1, AgentName: "claude", AppID: "borderline-forge",
		},
		State:   queue.StateWorking,
		Summary: "Running tests",
		Source:  "herdr.snapshot",
	}

	src := &fakeSnapshotSource{
		adapter: adapter,
		panesFn: func(epoch uint64) []queue.HerdrPane {
			p := pane
			p.Target.EventRev = epoch
			return []queue.HerdrPane{p}
		},
	}

	stream := &chanEventStream{
		ch:     make(chan queue.Event, 4),
		closed: make(chan struct{}),
	}

	openFn := func(ctx context.Context) (EventStream, error) {
		src.mu.Lock()
		src.calls = append(src.calls, "subscribe")
		src.mu.Unlock()
		return stream, nil
	}

	syncer := NewEventSync(reducer, src, openFn)

	// Start IPC server backed by syncer to test concurrent read-only snapshots under -race.
	sockPath := filepath.Join(t.TempDir(), "rt", "borderline.sock")
	srv, err := ipc.NewServer(ipc.ServerConfig{
		SocketPath: sockPath,
		Provider:   syncer.SnapshotFrame,
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Serve(ctx) }()

	runDone := make(chan error, 1)
	go func() { runDone <- syncer.RunOnce(ctx) }()

	// Wait until inventory -> subscribe -> reconcile (epoch=2) completes.
	deadline := time.Now().Add(2 * time.Second)
	for syncer.Stats().Epoch < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	src.mu.Lock()
	calls := append([]string(nil), src.calls...)
	src.mu.Unlock()
	if len(calls) != 3 || calls[0] != "snapshot" || calls[1] != "subscribe" || calls[2] != "snapshot" {
		t.Fatalf("expected [snapshot subscribe snapshot] startup order, got %v", calls)
	}

	// Update live pane to blocked (rev=3) and send a thin pane_id-only event.
	updated := pane
	updated.State = queue.StateBlocked
	updated.Summary = "Waiting on user question"
	updated.Target.EventRev = 3
	adapter.Panes["w1:p1"] = updated
	stream.ch <- queue.Event{Kind: queue.EventStatusChanged, PaneID: "w1:p1", Thin: true}

	// Query over Unix-socket IPC until updated blocked state appears.
	var snap ipc.QueueSnapshotFrame
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snap, err = ipc.QuerySnapshot(ctx, sockPath)
		if err == nil && len(snap.Items) == 1 && snap.Items[0].State == string(queue.StateBlocked) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(snap.Items) != 1 || snap.Items[0].State != string(queue.StateBlocked) || snap.Stale {
		t.Fatalf("expected live blocked non-stale snapshot over IPC, got %+v", snap)
	}
	if snap.Items[0].TrustedStructuredApproval {
		t.Fatal("blocked state must never become trusted_structured_approval=true")
	}

	// Simulate Herdr stream disconnect (EOF) -> queue must become stale.
	close(stream.ch)
	if err := <-runDone; err != io.EOF {
		t.Fatalf("expected io.EOF on disconnect, got %v", err)
	}
	afterDisconnect, err := ipc.QuerySnapshot(ctx, sockPath)
	if err != nil {
		t.Fatalf("QuerySnapshot after disconnect failed: %v", err)
	}
	if !afterDisconnect.Stale {
		t.Fatalf("expected stale=true after disconnect, got %+v", afterDisconnect)
	}
}

type failingSnapshotSource struct{}

func (failingSnapshotSource) Snapshot(uint64) (queue.Snapshot, error) {
	return queue.Snapshot{}, errors.New("herdr is not running")
}

func TestEventSyncIsStaleUntilTheFirstInventory(t *testing.T) {
	syncer := NewEventSync(queue.NewReducer(queue.NewFakeAdapter("")), failingSnapshotSource{}, nil)
	if !syncer.SnapshotFrame().Stale {
		t.Fatal("before the first inventory an empty queue must not read as an answer")
	}
	if err := syncer.RunOnce(context.Background()); err == nil {
		t.Fatal("expected the inventory error")
	}
	if !syncer.SnapshotFrame().Stale {
		t.Fatal("after a failed first inventory an empty queue must not read as an answer")
	}
}

func TestDialHerdrEventsWireProtocolAndParsing(t *testing.T) {
	sockPath := filepath.Join(t.TempDir(), "herdr.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen mock herdr socket: %v", err)
	}
	defer ln.Close()

	receivedMethod := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		line, err := bufio.NewReader(conn).ReadBytes('\n')
		if err != nil {
			return
		}
		var req map[string]any
		_ = json.Unmarshal(line, &req)
		if m, ok := req["method"].(string); ok {
			receivedMethod <- m
		}
		// Send one unrelated event (ignored) and one pane.agent_status_changed event.
		_, _ = conn.Write([]byte(`{"event":"workspace.updated","data":{"workspace_id":"ws-1"}}` + "\n"))
		_, _ = conn.Write([]byte(`{"event":"pane.agent_status_changed","data":{"pane_id":"w1:p2","workspace_id":"ws-1","agent_status":"blocked"}}` + "\n"))
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	stream, err := DialHerdrEvents(ctx, sockPath, 7)
	if err != nil {
		t.Fatalf("DialHerdrEvents failed: %v", err)
	}
	defer stream.Close()

	if got := <-receivedMethod; got != "events.subscribe" {
		t.Fatalf("expected events.subscribe method, got %q", got)
	}
	ev, err := stream.Next(ctx)
	if err != nil {
		t.Fatalf("stream.Next failed: %v", err)
	}
	if ev.Kind != queue.EventStatusChanged || ev.PaneID != "w1:p2" || !ev.Thin || ev.Epoch != 7 {
		t.Fatalf("unexpected parsed thin event: %+v", ev)
	}
}
