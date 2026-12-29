package cmdexec

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// DefaultTimeout bounds local CLI probes and compositor dispatches so a hung
// helper binary can never wedge the coordinator.
const DefaultTimeout = 5 * time.Second

var hyprHexPattern = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)

// Runner abstracts external command execution for deterministic unit tests.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// ExecRunner invokes local binaries directly without shell interpolation.
type ExecRunner struct {
	Env []string // Added to the environment of this process.
}

// Run executes name with args under ctx and returns stdout or a concise error.
func (r ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if len(r.Env) > 0 {
		cmd.Env = append(os.Environ(), r.Env...)
	}
	// A helper script that is stopped can leave a child behind that still holds
	// the output open. Without this, Run would wait for that one too.
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg != "" {
			return stdout.Bytes(), fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, msg)
		}
		return stdout.Bytes(), fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return stdout.Bytes(), nil
}

// RunWithTimeout runs a command via runner under a bounded context timeout.
func RunWithTimeout(runner Runner, timeout time.Duration, name string, args ...string) ([]byte, error) {
	if runner == nil {
		runner = ExecRunner{}
	}
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return runner.Run(ctx, name, args...)
}

// IsHyprAddress validates a Hyprland compositor hex window address (0x...).
func IsHyprAddress(addr string) bool {
	return hyprHexPattern.MatchString(addr)
}
