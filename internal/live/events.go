package live

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
	"github.com/blightedodyssey/Eggentic/internal/queue"
)

const maxHerdrEventLineBytes = 64 * 1024

// SnapshotSource provides live inventory snapshots for startup and reconnect reconciliation.
type SnapshotSource interface {
	Snapshot(epoch uint64) (queue.Snapshot, error)
}

// EventStream abstracts a Herdr events.subscribe line stream (real socket or test double).
type EventStream interface {
	Next(ctx context.Context) (queue.Event, error)
	Close() error
}

// StreamOpener opens a fresh Herdr events.subscribe stream.
type StreamOpener func(ctx context.Context) (EventStream, error)

// herdrSubscriptionEnvelope mirrors Herdr protocol 22 subscription_event wire JSON.
type herdrSubscriptionEnvelope struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

type herdrPaneStatusData struct {
	PaneID      string `json:"pane_id"`
	WorkspaceID string `json:"workspace_id"`
	AgentStatus string `json:"agent_status"`
}

// ParseHerdrEventLine decodes one newline-delimited Herdr subscription_event
// into a thin queue.Event so the reducer re-reads the target pane before labelling.
func ParseHerdrEventLine(raw []byte, epoch uint64) (queue.Event, bool, error) {
	if len(raw) > maxHerdrEventLineBytes {
		return queue.Event{}, false, errors.New("herdr event line exceeds 64 KiB limit")
	}
	var env herdrSubscriptionEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return queue.Event{}, false, fmt.Errorf("decode herdr event envelope: %w", err)
	}
	if env.Event != string(queue.EventStatusChanged) {
		// Ignore unrelated subscription events cleanly without mutating state.
		return queue.Event{}, false, nil
	}
	var data herdrPaneStatusData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return queue.Event{}, false, fmt.Errorf("decode pane.agent_status_changed: %w", err)
	}
	paneID := strings.TrimSpace(data.PaneID)
	if paneID == "" {
		return queue.Event{}, false, errors.New("pane.agent_status_changed missing pane_id")
	}
	return queue.Event{
		Kind:   queue.EventStatusChanged,
		Epoch:  epoch,
		PaneID: paneID,
		Thin:   true,
	}, true, nil
}

// SocketEventStream connects to a Herdr Unix socket and subscribes to
// pane.agent_status_changed events via Herdr's events.subscribe method.
type SocketEventStream struct {
	conn   net.Conn
	reader *bufio.Reader
	epoch  uint64
}

// DialHerdrEvents opens a Unix-socket connection to herdrSocketPath and sends
// the protocol-22 events.subscribe request.
func DialHerdrEvents(ctx context.Context, herdrSocketPath string, epoch uint64) (*SocketEventStream, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", herdrSocketPath)
	if err != nil {
		return nil, fmt.Errorf("dial herdr socket %s: %w", herdrSocketPath, err)
	}
	req := map[string]any{
		"method": "events.subscribe",
		"params": map[string]any{
			"events": []string{string(queue.EventStatusChanged)},
		},
	}
	raw, err := json.Marshal(req)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	raw = append(raw, '\n')
	if _, err := conn.Write(raw); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("write events.subscribe request: %w", err)
	}
	return &SocketEventStream{
		conn:   conn,
		reader: bufio.NewReaderSize(conn, 4096),
		epoch:  epoch,
	}, nil
}

// Next blocks until the next pane.agent_status_changed event arrives or ctx cancels.
func (s *SocketEventStream) Next(ctx context.Context) (queue.Event, error) {
	for {
		if err := ctx.Err(); err != nil {
			return queue.Event{}, err
		}
		_ = s.conn.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
		line, err := ipc.ReadBoundedFrame(s.reader)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			return queue.Event{}, err
		}
		ev, ok, err := ParseHerdrEventLine(line, s.epoch)
		if err != nil {
			return queue.Event{}, err
		}
		if !ok {
			continue
		}
		return ev, nil
	}
}

// Close closes the underlying Herdr socket stream.
func (s *SocketEventStream) Close() error {
	return s.conn.Close()
}

// EventSync coordinates inventory -> events.subscribe -> reconcile and thread-safe
// read-only queue snapshot export for the local IPC server.
type EventSync struct {
	mu       sync.RWMutex
	reducer  *queue.Reducer
	source   SnapshotSource
	openFn   StreamOpener
	epoch    uint64
	reconcil int
}

// NewEventSync constructs a thread-safe coordinator event reconciler.
func NewEventSync(reducer *queue.Reducer, source SnapshotSource, openFn StreamOpener) *EventSync {
	e := &EventSync{
		reducer: reducer,
		source:  source,
		openFn:  openFn,
	}
	// Until the first inventory arrives the queue is unknown, not empty.
	e.markDisconnected()
	return e
}

// SnapshotFrame returns the current sanitized, bounded read-only IPC snapshot.
func (e *EventSync) SnapshotFrame() ipc.QueueSnapshotFrame {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return ipc.BuildQueueSnapshotFrame(e.reducer.Items(), e.reducer.Stats())
}

// Stats returns the current reducer stats safely under read lock.
func (e *EventSync) Stats() queue.Stats {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.reducer.Stats()
}

// RunOnce executes one full lifecycle:
//  1. Initial filtered inventory snapshot (epoch N)
//  2. Open events.subscribe stream
//  3. Post-subscribe reconciliation snapshot (epoch N+1) to close startup race
//  4. Process inbound thin events until EOF/error/ctx cancel
//  5. On stream disconnect (non-cancel), mark queue stale immediately
func (e *EventSync) RunOnce(ctx context.Context) error {
	if err := e.reconcileSnapshot(); err != nil {
		return fmt.Errorf("initial inventory snapshot: %w", err)
	}

	stream, err := e.openFn(ctx)
	if err != nil {
		e.markDisconnected()
		return fmt.Errorf("open events.subscribe stream: %w", err)
	}
	defer stream.Close()

	// Close the startup race window between initial inventory and subscribe activation.
	if err := e.reconcileSnapshot(); err != nil {
		e.markDisconnected()
		return fmt.Errorf("post-subscribe reconcile snapshot: %w", err)
	}

	for {
		ev, err := stream.Next(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			e.markDisconnected()
			if errors.Is(err, io.EOF) {
				return io.EOF
			}
			return err
		}
		e.mu.Lock()
		ev.Epoch = e.epoch
		ev.Thin = true
		_, _ = e.reducer.ApplyEvent(ev)
		e.mu.Unlock()
	}
}

func (e *EventSync) reconcileSnapshot() error {
	e.mu.Lock()
	nextEpoch := e.epoch + 1
	e.mu.Unlock()

	snap, err := e.source.Snapshot(nextEpoch)
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.reducer.ApplySnapshot(snap); err != nil {
		return err
	}
	e.epoch = nextEpoch
	e.reconcil++
	return nil
}

func (e *EventSync) markDisconnected() {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, _ = e.reducer.ApplyEvent(queue.Event{
		Kind:  queue.EventDisconnect,
		Epoch: e.epoch,
	})
}
