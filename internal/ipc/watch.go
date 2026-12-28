package ipc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"time"
)

// watchPause is the shortest time between two snapshots for one peer, so that
// an agent that changes its state all the time can't keep the bar busy.
const watchPause = 100 * time.Millisecond

// watch sends the snapshot now and after every change, until the peer hangs up
// or the server closes. Meanwhile the peer can send get_snapshot, which shows
// that the service still answers. Anything else ends the connection.
func (s *Server) watch(conn net.Conn, reader *bufio.Reader) {
	_ = conn.SetReadDeadline(time.Time{})
	asked, gone, over := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer close(over)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer close(gone)
		for {
			raw, err := ReadBoundedFrame(reader)
			if err != nil {
				return
			}
			if frame, err := ParseClientFrame(raw); err != nil || frame.Kind != KindGetSnapshot {
				return
			}
			select {
			case asked <- struct{}{}:
			case <-over:
				return
			}
		}
	}()
	// The goroutine above only ends once nothing more can be read.
	defer conn.Close()

	for {
		var changed <-chan struct{}
		if s.cfg.Changed != nil {
			changed = s.cfg.Changed()
		}
		_ = conn.SetWriteDeadline(time.Now().Add(s.cfg.WriteTimeout))
		if err := WriteBoundedFrame(conn, s.cfg.Provider()); err != nil {
			return
		}
		select {
		case <-time.After(watchPause):
		case <-s.done:
			return
		}
		select {
		case <-changed:
		case <-asked:
		case <-gone:
			return
		case <-s.done:
			return
		}
	}
}

// Watch connects to sockPath and calls show with its snapshot now and after
// every change. It returns when ctx ends or the connection breaks.
func Watch(ctx context.Context, sockPath string, show func(QueueSnapshotFrame)) error {
	d := net.Dialer{Timeout: defaultReadTimeout}
	conn, err := d.DialContext(ctx, "unix", sockPath)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	// The first answers are due at once. After them, silence means no change.
	_ = conn.SetDeadline(time.Now().Add(defaultReadTimeout))
	for _, kind := range []string{KindHello, KindWatch} {
		if err := WriteBoundedFrame(conn, ClientFrame{Protocol: ProtocolVersion, Kind: kind}); err != nil {
			return err
		}
	}
	r := bufio.NewReaderSize(conn, 4096)
	var ack HelloAckFrame
	if err := readFrame(r, &ack); err != nil {
		return err
	}
	if ack.Protocol != ProtocolVersion || ack.Kind != KindHelloAck || !ack.ReadOnly {
		return fmt.Errorf("unexpected handshake: protocol=%q kind=%q read_only=%v", ack.Protocol, ack.Kind, ack.ReadOnly)
	}
	for {
		var snap QueueSnapshotFrame
		if err := readFrame(r, &snap); err != nil {
			return err
		}
		if snap.Protocol != ProtocolVersion || snap.Kind != KindQueueSnapshot {
			return fmt.Errorf("unexpected snapshot: protocol=%q kind=%q", snap.Protocol, snap.Kind)
		}
		_ = conn.SetDeadline(time.Time{})
		show(snap)
		// The other side can be a program with a fault that never stops
		// talking. A sound one waits twice as long, so this never falls behind.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(watchPause / 2):
		}
	}
}

// readFrame strictly decodes the next frame into v.
func readFrame(r *bufio.Reader, v any) error {
	raw, err := ReadBoundedFrame(r)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var refused ErrorFrame
		if json.Unmarshal(raw, &refused) == nil && refused.Kind == KindError {
			return fmt.Errorf("refused: %.200q", refused.Error)
		}
		return fmt.Errorf("invalid ipc frame: %w", err)
	}
	return nil
}
