package main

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

	"github.com/blightedodyssey/Eggentic/internal/live"
)

func TestServeWithoutAgentSourceListsNothing(t *testing.T) {
	provider, _, err := agentSource(t.Context(), filepath.Join(t.TempDir(), "sources"), "", live.Config{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(provider())
	if err != nil {
		t.Fatal(err)
	}
	// The plugin's strict parser rejects "items":null, so it must be [].
	want := `{"protocol":"borderline.ipc.v1","kind":"queue_snapshot","epoch":0,"stale":false,"items":[]}`
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

// The agents on the bar don't depend on arranging windows.
func TestServeWithoutArranging(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", dir)
	path := filepath.Join(dir, "borderline.sock")
	if err := os.WriteFile(filepath.Join(dir, "borderline-arrange.sock"), nil, 0o600); err != nil { // Not a socket.
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, []string{"-socket", path}) }()
	var conn net.Conn
	for conn == nil {
		select {
		case err := <-done:
			t.Fatalf("the service ended: %v", err)
		case <-time.After(10 * time.Millisecond):
			conn, _ = net.Dial("unix", path)
		}
	}
	defer conn.Close()
	r := bufio.NewReader(conn)
	for _, step := range [][2]string{{"hello", "hello_ack"}, {"get_snapshot", "queue_snapshot"}} {
		if _, err := conn.Write([]byte(`{"protocol":"borderline.ipc.v1","kind":"` + step[0] + "\"}\n")); err != nil {
			t.Fatal(err)
		}
		if line, err := r.ReadString('\n'); err != nil || !strings.Contains(line, step[1]) {
			t.Fatalf("%s: %q, %v", step[0], line, err)
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
