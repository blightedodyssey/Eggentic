package maker

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/blightedodyssey/Eggentic/internal/cmdexec"
	"github.com/blightedodyssey/Eggentic/internal/preview"
)

// hyprctl is asked by its full path, so that no other program of that name can
// answer. It is a variable for the tests.
var hyprctl = "/usr/bin/hyprctl"

// session asks Hyprland whether the screen is locked. If it can't say, the
// session counts as locked, and then nothing can be approved.
func session(run cmdexec.Runner) preview.SessionState {
	id := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
	if id == "" {
		return preview.SessionState{}
	}
	out, err := cmdexec.RunWithTimeout(run, 0, hyprctl, "-j", "locked")
	var got struct {
		Locked *bool `json:"locked"`
	}
	if err != nil || json.Unmarshal(out, &got) != nil || got.Locked == nil {
		return preview.SessionState{SessionID: id}
	}
	return preview.SessionState{SessionID: id, Unlocked: !*got.Locked}
}

// surface says who is at the other end of the pipe. Only a panel can show a
// draft and take a yes for it, so the program that started this one has to be
// the desktop's shell. Another program that starts this one gets everything but
// a yes.
//
// This is no wall against a program that runs as the person and wants to do
// harm: it could write the files itself, or put itself behind a shell of its
// own. It keeps an agent from publishing a tool by just running the command.
func surface(parent int) preview.ReviewSurface {
	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", parent))
	if err != nil {
		return preview.SurfaceLocalSocket
	}
	return surfaceOf(exe)
}

func surfaceOf(exe string) preview.ReviewSurface {
	exe = strings.TrimSuffix(exe, " (deleted)") // The shell was updated while it ran.
	if name := filepath.Base(exe); name != "quickshell" && name != "qs" {
		return preview.SurfaceLocalSocket
	}
	// Not one that somebody put into the person's own folders.
	if !within(exe, []string{"/usr/bin", "/usr/local/bin", "/usr/lib"}) {
		return preview.SurfaceLocalSocket
	}
	return preview.SurfaceTrustedReview
}
