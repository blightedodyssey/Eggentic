package cmdexec

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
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

// Omarchy's helpers are scripts that run hyprctl, and that one can hang.
func TestAHelperThatLeavesAChildBehind(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	_, err := RunWithTimeout(nil, 300*time.Millisecond, "bash", "-c", `(echo $BASHPID >"$0"; exec sleep 60) | cat; echo late`, pidFile)
	if err == nil {
		t.Fatal("it ended well, although it had to be stopped")
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	// Nobody may have collected a child that has ended, and that one still takes signals.
	stat, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil || strings.Contains(string(stat), ") Z ") {
		t.Fatalf("it waited until the child had ended: %q, %v", stat, err)
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
}
