package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/queue"
)

// board is a queue that a test can change.
type board struct {
	mu      sync.Mutex
	frame   QueueSnapshotFrame
	changed chan struct{}
}

func newBoard() *board {
	return &board{frame: BuildQueueSnapshotFrame(nil, queue.Stats{}), changed: make(chan struct{})}
}

func (b *board) set(epoch uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.frame.Epoch = epoch
	close(b.changed)
	b.changed = make(chan struct{})
}

func (b *board) snapshot() QueueSnapshotFrame {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.frame
}

func (b *board) next() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.changed
}

// serve runs a server for the test and returns how it ended.
func serve(t *testing.T, cfg ServerConfig) (srv *Server, done chan error) {
	t.Helper()
	cfg.SocketPath = filepath.Join(t.TempDir(), "run", "a.sock")
	srv, err := NewServer(cfg)
	if err != nil {
		t.Fatal(err)
	}
	done = make(chan error, 1)
	go func() { done <- srv.Serve(context.Background()) }()
	t.Cleanup(func() { _ = srv.Close() })
	return srv, done
}

func take[T any](t *testing.T, from <-chan T) T {
	t.Helper()
	select {
	case v := <-from:
		return v
	case <-time.After(20 * time.Second):
		t.Fatal("nothing came")
		panic("unreachable")
	}
}

func TestWatchTellsEveryChange(t *testing.T) {
	b := newBoard()
	srv, done := serve(t, ServerConfig{Provider: b.snapshot, Changed: b.next})
	got, ended := make(chan uint64), make(chan error, 1)
	go func() {
		ended <- Watch(context.Background(), srv.SocketPath(), func(f QueueSnapshotFrame) { got <- f.Epoch })
	}()
	for want := range uint64(4) {
		if epoch := take(t, got); epoch != want {
			t.Fatalf("got epoch %d, want %d", epoch, want)
		}
		b.set(want + 1)
	}
	if take(t, got) != 4 {
		t.Fatal("the last change is missing")
	}
	// The server ends although somebody still watches.
	_ = srv.Close()
	if err := take(t, done); err != nil {
		t.Fatal(err)
	}
	if err := take(t, ended); !errors.Is(err, io.EOF) {
		t.Fatalf("the watch ended with %v", err)
	}
}

// Many changes at once become a few snapshots, and the last one always comes.
func TestWatchLeavesOutWhatIsOld(t *testing.T) {
	b := newBoard()
	srv, _ := serve(t, ServerConfig{Provider: b.snapshot, Changed: b.next})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const last = 10000
	seen, started, ended := 0, make(chan struct{}), make(chan error, 1)
	go func() {
		ended <- Watch(ctx, srv.SocketPath(), func(f QueueSnapshotFrame) {
			if seen++; seen == 1 {
				close(started)
			}
			if f.Epoch == last {
				cancel()
			}
		})
	}()
	take(t, started)
	for i := range uint64(last) {
		b.set(i + 1)
	}
	_ = take(t, ended)
	if ctx.Err() == nil || seen > 200 {
		t.Fatalf("got %d snapshots, last one there: %v", seen, ctx.Err() != nil)
	}
}

// An app that never stops talking is read slowly, so it has to wait.
func TestWatchReadsSlowly(t *testing.T) {
	ln, err := net.Listen("unix", filepath.Join(t.TempDir(), "a"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = WriteBoundedFrame(conn, HelloAckFrame{Protocol: ProtocolVersion, Kind: KindHelloAck, ReadOnly: true})
		for WriteBoundedFrame(conn, BuildQueueSnapshotFrame(nil, queue.Stats{})) == nil {
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var seen int
	began := time.Now()
	_ = Watch(ctx, ln.Addr().String(), func(QueueSnapshotFrame) {
		if seen++; seen == 4 {
			cancel()
		}
	})
	if took := time.Since(began); seen != 4 || took < 3*watchPause/2 {
		t.Fatalf("%d snapshots in %v", seen, took)
	}
}

// Somebody who asks all the time does not keep the server from ending.
func TestServerEndsWhileSomebodyAsks(t *testing.T) {
	srv, done := serve(t, ServerConfig{Provider: newBoard().snapshot})
	conn, err := net.Dial("unix", srv.SocketPath())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	answered := make(chan struct{}, 1)
	go func() {
		r := bufio.NewScanner(conn)
		for kind := KindHello; ; kind = KindGetSnapshot {
			if WriteBoundedFrame(conn, ClientFrame{Protocol: ProtocolVersion, Kind: kind}) != nil || !r.Scan() {
				return
			}
			select {
			case answered <- struct{}{}:
			default:
			}
		}
	}()
	take(t, answered)
	_ = srv.Close()
	if err := take(t, done); err != nil {
		t.Fatal(err)
	}
}

func TestWatchAnswersAndStaysReadOnly(t *testing.T) {
	b := newBoard()
	srv, _ := serve(t, ServerConfig{Provider: b.snapshot, Changed: b.next})
	conn, err := net.Dial("unix", srv.SocketPath())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	r := bufio.NewScanner(conn)
	ask := func(kind string) { fmt.Fprintf(conn, `{"protocol":"borderline.ipc.v1","kind":%q}`+"\n", kind) }
	says := func(want string) {
		t.Helper()
		if !r.Scan() || !strings.Contains(r.Text(), want) {
			t.Fatalf("got %q (%v), want %q", r.Text(), r.Err(), want)
		}
	}
	ask("hello")
	says(`"kind":"hello_ack"`)
	ask("watch")
	says(`"epoch":0`)
	ask("get_snapshot") // Whether anybody is still there.
	says(`"epoch":0`)
	b.set(1)
	says(`"epoch":1`)
	ask("approve")
	if r.Scan() || r.Err() != nil {
		t.Fatalf("the connection goes on with %q (%v)", r.Text(), r.Err())
	}
}

func TestWatchRefusesWhatItDoesNotKnow(t *testing.T) {
	const ack = `{"protocol":"borderline.ipc.v1","kind":"hello_ack","read_only":true}` + "\n"
	for name, x := range map[string]struct{ answer, want string }{
		"an old service":    {ack + `{"protocol":"borderline.ipc.v1","kind":"error","error":"rejected kind"}`, `refused: "rejected kind"`},
		"not read-only":     {strings.Replace(ack, "true", "false", 1), "read_only=false"},
		"another version":   {strings.Replace(ack, "v1", "v2", 1), `protocol="borderline.ipc.v2"`},
		"an unknown field":  {ack + `{"protocol":"borderline.ipc.v1","kind":"queue_snapshot","approve":true}`, "unknown field"},
		"no snapshot":       {ack + ack, "unknown field"},
		"it hangs up early": {ack, "EOF"},
	} {
		t.Run(name, func(t *testing.T) {
			ln, err := net.Listen("unix", filepath.Join(t.TempDir(), "a"))
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			go func() {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				r := bufio.NewReader(conn)
				_, _ = r.ReadString('\n')
				_, _ = r.ReadString('\n')
				fmt.Fprintln(conn, strings.TrimSpace(x.answer))
			}()
			err = Watch(context.Background(), ln.Addr().String(), func(QueueSnapshotFrame) { t.Error("this was taken for a snapshot") })
			if err == nil || !strings.Contains(err.Error(), x.want) {
				t.Fatalf("got %v, want %s", err, x.want)
			}
		})
	}
}

// The longest texts of the most items still make a frame that can be sent.
func TestSnapshotFitsInAFrame(t *testing.T) {
	var items []queue.ReviewItem
	long := strings.Repeat("\U0001f9ea", 200)
	for range 2 * MaxSnapshotItems {
		items = append(items, queue.ReviewItem{ID: long, Target: queue.TargetIdentity{ProjectID: long, AgentName: long}, State: queue.StateWorking, Summary: long})
	}
	frame := BuildQueueSnapshotFrame(items, queue.Stats{})
	if err := WriteBoundedFrame(io.Discard, frame); err != nil {
		t.Fatal(err)
	}
	if n := len(frame.Items); n < 30 {
		t.Fatalf("only %d items are left", n)
	}
	if raw, _ := json.Marshal(BuildQueueSnapshotFrame(items[:1], queue.Stats{})); len(raw) > MaxFrameBytes/30 {
		t.Fatalf("one item has %d bytes", len(raw))
	}
}
