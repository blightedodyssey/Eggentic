package main

import (
	"encoding/json"
	"path/filepath"
	"testing"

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
