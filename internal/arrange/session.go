package arrange

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/blightedodyssey/Eggentic/internal/cmdexec"
)

// Hyprland finds the running compositor. The service can start before it, and
// outlive it, so its own environment is no guide.
type Hyprland struct {
	mu        sync.Mutex
	signature string
}

var errNoHyprland = errors.New("no running Hyprland found")

func hyprDir() string { return filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "hypr") }

// Signature names the running compositor, and is "" when there is none.
func (h *Hyprland) Signature() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.signature != "" && alive(h.signature) {
		return h.signature
	}
	h.signature = ""
	out, err := cmdexec.RunWithTimeout(nil, 0, "hyprctl", "-j", "instances")
	if err != nil {
		return ""
	}
	var instances []struct {
		Instance string `json:"instance"`
		Time     int64  `json:"time"`
	}
	if json.Unmarshal(out, &instances) != nil {
		return ""
	}
	newest := int64(-1)
	for _, i := range instances {
		if i.Time > newest && i.Instance != "" && filepath.Base(i.Instance) == i.Instance {
			h.signature, newest = i.Instance, i.Time
		}
	}
	return h.signature
}

// alive goes by the lock file, whose first line is the process. A folder can
// be left behind by a crash.
func alive(signature string) bool {
	raw, err := os.ReadFile(filepath.Join(hyprDir(), signature, "hyprland.lock"))
	if err != nil {
		return false
	}
	line, _, _ := strings.Cut(string(raw), "\n")
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	return err == nil && pid > 0 && !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}

// Run runs a command inside the session of the compositor, as cmdexec.Runner.
func (h *Hyprland) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	signature := h.Signature()
	if signature == "" {
		return nil, errNoHyprland
	}
	env := []string{"HYPRLAND_INSTANCE_SIGNATURE=" + signature}
	if os.Getenv("OMARCHY_PATH") == "" {
		env = append(env, "OMARCHY_PATH=/usr/share/omarchy") // Its helpers need it.
	}
	return cmdexec.ExecRunner{Env: env}.Run(ctx, name, args...)
}

// Events after which the windows or screens may look different. Hyprland tells
// no one about a resize by hand, so before a change they are read again anyway.
var telling = map[string]bool{
	"openwindow": true, "closewindow": true, "movewindowv2": true, "changefloatingmode": true, "pin": true,
	"fullscreen": true, "monitoraddedv2": true, "monitorremovedv2": true, "workspacev2": true, "focusedmonv2": true,
	"moveworkspacev2": true, "togglegroup": true, "moveintogroup": true, "moveoutofgroup": true, "configreloaded": true,
}

// Changed follows the compositor's own events, without polling, until ctx ends.
// Many events close together come out as one. The channel closes with ctx or
// with the compositor.
func (h *Hyprland) Changed(ctx context.Context) <-chan struct{} {
	out := make(chan struct{}, 1)
	go func() {
		defer close(out)
		conn, err := (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(hyprDir(), h.Signature(), ".socket2.sock"))
		if err != nil {
			return
		}
		defer conn.Close()
		stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer stop()
		lines := bufio.NewScanner(conn)
		lines.Buffer(nil, 64*1024)
		for lines.Scan() {
			name, _, _ := strings.Cut(lines.Text(), ">>")
			if !telling[name] {
				continue
			}
			select {
			case out <- struct{}{}:
			default: // One is waiting already.
			}
		}
	}()
	return out
}
