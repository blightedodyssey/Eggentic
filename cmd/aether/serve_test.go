package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/blightedodyssey/Eggentic/internal/live"
)

func TestServeWithoutAgentSourceListsNothing(t *testing.T) {
	provider, err := snapshotProvider(context.Background(), "", live.Config{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(provider())
	if err != nil {
		t.Fatal(err)
	}
	// The plugin's strict parser rejects "items":null, so it must be [].
	want := `{"protocol":"aether.ipc.v1","kind":"queue_snapshot","epoch":0,"stale":false,"items":[]}`
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
