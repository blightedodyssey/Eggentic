package cmdexec

import (
	"context"
	"testing"
	"time"
)

type captureRunner struct {
	sawDeadline bool
	name        string
	args        []string
}

func (c *captureRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	_, c.sawDeadline = ctx.Deadline()
	c.name = name
	c.args = append([]string(nil), args...)
	return []byte("ok\n"), nil
}

func TestRunWithTimeoutSetsDeadline(t *testing.T) {
	r := &captureRunner{}
	out, err := RunWithTimeout(r, 2*time.Second, "hyprctl", "monitors", "-j")
	if err != nil {
		t.Fatalf("RunWithTimeout: %v", err)
	}
	if !r.sawDeadline {
		t.Fatal("expected bounded context deadline")
	}
	if string(out) != "ok\n" || r.name != "hyprctl" || len(r.args) != 2 {
		t.Fatalf("unexpected invocation: name=%q args=%v out=%q", r.name, r.args, string(out))
	}
}

func TestIsHyprAddress(t *testing.T) {
	valid := []string{"0x1", "0x55a10002", "0xDEADBEEF"}
	for _, v := range valid {
		if !IsHyprAddress(v) {
			t.Errorf("expected valid Hyprland address %q", v)
		}
	}
	invalid := []string{"", "55a10002", "0x", "0x55a1;rm", "address:0x55a1", "0xgg"}
	for _, v := range invalid {
		if IsHyprAddress(v) {
			t.Errorf("expected invalid Hyprland address %q to be rejected", v)
		}
	}
}
