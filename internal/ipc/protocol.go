package ipc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/blightedodyssey/Eggentic/internal/preview"
	"github.com/blightedodyssey/Eggentic/internal/queue"
)

const (
	// ProtocolVersion is the pinned local IPC protocol version shared with the
	// Quickshell plugin (shell/plugins/borderline.panel/Model.js).
	ProtocolVersion = "borderline.ipc.v1"

	// MaxFrameBytes bounds every inbound and outbound newline-delimited JSON frame.
	MaxFrameBytes = 64 * 1024

	// MaxSnapshotItems bounds the number of queue items emitted in one frame.
	MaxSnapshotItems = 64

	KindHello         = "hello"
	KindHelloAck      = "hello_ack"
	KindGetSnapshot   = "get_snapshot"
	KindWatch         = "watch"
	KindQueueSnapshot = "queue_snapshot"
	KindError         = "error"
)

var (
	ErrFrameTooLarge     = errors.New("ipc frame exceeds 64 KiB limit")
	ErrProtocolMismatch  = errors.New("ipc protocol version mismatch")
	ErrConsentNotAllowed = errors.New("local IPC socket is read-only and never accepts consent or actions")
)

// ClientFrame is a bounded inbound request from a local peer.
// Unknown fields are strictly rejected.
type ClientFrame struct {
	Protocol string `json:"protocol"`
	Kind     string `json:"kind"`
}

// HelloAckFrame acknowledges a valid version handshake.
type HelloAckFrame struct {
	Protocol string `json:"protocol"`
	Kind     string `json:"kind"`
	ReadOnly bool   `json:"read_only"`
}

// ErrorFrame reports a protocol or policy rejection to a local peer.
type ErrorFrame struct {
	Protocol string `json:"protocol"`
	Kind     string `json:"kind"`
	Error    string `json:"error"`
}

// SnapshotItem matches the pinned read-only item schema expected by Model.js.
type SnapshotItem struct {
	ID                        string `json:"id"`
	ProjectID                 string `json:"project_id"`
	AgentName                 string `json:"agent_name"`
	State                     string `json:"state"`
	Summary                   string `json:"summary"`
	TrustedStructuredApproval bool   `json:"trusted_structured_approval"`
}

// QueueSnapshotFrame is the pinned read-only queue state frame emitted to peers.
type QueueSnapshotFrame struct {
	Protocol string         `json:"protocol"`
	Kind     string         `json:"kind"`
	Epoch    uint64         `json:"epoch"`
	Stale    bool           `json:"stale"`
	Items    []SnapshotItem `json:"items"`
}

// BuildQueueSnapshotFrame converts live reducer state into a bounded,
// plain-text-sanitized, read-only QueueSnapshotFrame.
func BuildQueueSnapshotFrame(items []queue.ReviewItem, stats queue.Stats) QueueSnapshotFrame {
	limit := len(items)
	if limit > MaxSnapshotItems {
		limit = MaxSnapshotItems
	}
	out := make([]SnapshotItem, 0, limit)
	size := 256 // Everything around the items.
	for i := 0; i < limit; i++ {
		it := items[i]
		item := SnapshotItem{
			ID:                        preview.SanitizePlainText(it.ID, 120),
			ProjectID:                 preview.SanitizePlainText(it.Target.ProjectID, 80),
			AgentName:                 preview.SanitizePlainText(it.Target.AgentName, 80),
			State:                     string(it.State),
			Summary:                   preview.SanitizePlainText(it.Summary, 160),
			TrustedStructuredApproval: it.TrustedStructuredApproval,
		}
		// A frame over the limit is never sent, so the last items go instead.
		raw, err := json.Marshal(item)
		if err != nil || size+len(raw)+1 > MaxFrameBytes {
			break
		}
		size += len(raw) + 1
		out = append(out, item)
	}
	return QueueSnapshotFrame{
		Protocol: ProtocolVersion,
		Kind:     KindQueueSnapshot,
		Epoch:    stats.Epoch,
		Stale:    stats.Stale,
		Items:    out,
	}
}

// ParseClientFrame strictly decodes a bounded inbound client frame.
func ParseClientFrame(raw []byte) (ClientFrame, error) {
	if len(raw) > MaxFrameBytes {
		return ClientFrame{}, ErrFrameTooLarge
	}
	var f ClientFrame
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return ClientFrame{}, fmt.Errorf("invalid ipc frame: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return ClientFrame{}, errors.New("invalid ipc frame: trailing data")
	}
	if f.Protocol != ProtocolVersion {
		return ClientFrame{}, fmt.Errorf("%w: got %q, want %q", ErrProtocolMismatch, f.Protocol, ProtocolVersion)
	}
	switch strings.TrimSpace(f.Kind) {
	case KindHello, KindGetSnapshot, KindWatch:
		return f, nil
	default:
		return ClientFrame{}, fmt.Errorf("%w: rejected kind %q", ErrConsentNotAllowed, f.Kind)
	}
}

// ReadBoundedFrame reads one newline-delimited JSON frame capped at MaxFrameBytes.
func ReadBoundedFrame(r *bufio.Reader) ([]byte, error) {
	var buf []byte
	for {
		chunk, isPrefix, err := r.ReadLine()
		if err != nil {
			return nil, err
		}
		if len(buf)+len(chunk) > MaxFrameBytes {
			return nil, ErrFrameTooLarge
		}
		buf = append(buf, chunk...)
		if !isPrefix {
			return buf, nil
		}
	}
}

// WriteBoundedFrame marshals v as a single-line JSON frame <= MaxFrameBytes.
func WriteBoundedFrame(w io.Writer, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshal ipc frame: %w", err)
	}
	if len(raw)+1 > MaxFrameBytes {
		return ErrFrameTooLarge
	}
	raw = append(raw, '\n')
	_, err = w.Write(raw)
	return err
}
