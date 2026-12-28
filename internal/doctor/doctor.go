package doctor

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/blightedodyssey/Eggentic/internal/cmdexec"
)

// Check records one read-only capability observation without leaking private paths.
type Check struct {
	Name    string `json:"name"`
	Status  string `json:"status"` // ok, unavailable, unverified
	Details string `json:"details"`
}

// Report is the read-only output of `borderline-panel doctor`.
type Report struct {
	CoordinatorVersion string  `json:"coordinator_version"`
	GoRuntime          string  `json:"go_runtime"`
	PilotScope         string  `json:"pilot_scope"`
	Checks             []Check `json:"checks"`
}

// Run probes local capabilities without mutating state or reading secrets.
func Run() Report {
	return RunWithSession("")
}

// RunWithSession probes local capabilities and optionally checks the read-only
// server status of a named Herdr session without starting any daemon.
func RunWithSession(session string) Report {
	return RunWithRunner(session, cmdexec.ExecRunner{})
}

// RunWithRunner probes local capabilities using runner with bounded timeouts.
func RunWithRunner(session string, runner cmdexec.Runner) Report {
	if runner == nil {
		runner = cmdexec.ExecRunner{}
	}
	rep := Report{
		CoordinatorVersion: "0.1.0-pilot",
		GoRuntime:          runtime.Version(),
		PilotScope:         "A+B isolated + opt-in live focus/C1 playback (C2 capture off)",
	}
	rep.Checks = append(rep.Checks,
		checkOmarchy(),
		checkHerdr(runner),
		checkHerdrSession(runner, session),
		checkHyprland(runner),
		checkPluginValidator(),
	)
	return rep
}

func checkOmarchy() Check {
	raw, err := os.ReadFile("/usr/share/omarchy/version")
	if err != nil {
		return Check{Name: "omarchy_shell", Status: "unavailable", Details: "system omarchy version file not readable"}
	}
	return Check{Name: "omarchy_shell", Status: "ok", Details: "installed version " + strings.TrimSpace(string(raw))}
}

func checkHerdr(runner cmdexec.Runner) Check {
	verOut, err := cmdexec.RunWithTimeout(runner, cmdexec.DefaultTimeout, "herdr", "--version")
	if err != nil {
		return Check{Name: "herdr_schema", Status: "unavailable", Details: "herdr binary not found"}
	}
	ver := strings.TrimSpace(string(verOut))
	schemaOut, err := cmdexec.RunWithTimeout(runner, cmdexec.DefaultTimeout, "herdr", "api", "schema", "--json")
	if err != nil {
		return Check{Name: "herdr_schema", Status: "unverified", Details: ver + " (bundled schema command failed)"}
	}
	required := []string{"events.subscribe", "pane.agent_status_changed", "agent.focus", "agent.list", "pane.list", "client"}
	var missing []string
	for _, token := range required {
		if !bytes.Contains(schemaOut, []byte(token)) {
			missing = append(missing, token)
		}
	}
	if len(missing) > 0 {
		return Check{Name: "herdr_schema", Status: "unverified", Details: ver + "; missing tokens: " + strings.Join(missing, ", ")}
	}
	return Check{Name: "herdr_schema", Status: "ok", Details: ver + "; verified required contract symbols in bundled schema"}
}

func checkHerdrSession(runner cmdexec.Runner, session string) Check {
	args := []string{}
	label := "default"
	if s := strings.TrimSpace(session); s != "" {
		args = append(args, "--session", s)
		label = s
	}
	args = append(args, "status", "--json")
	out, err := cmdexec.RunWithTimeout(runner, cmdexec.DefaultTimeout, "herdr", args...)
	if err != nil {
		return Check{Name: "herdr_session", Status: "unverified", Details: "herdr status unavailable for session " + label}
	}
	var st struct {
		Server struct {
			Status   string `json:"status"`
			Running  bool   `json:"running"`
			Version  string `json:"version"`
			Protocol int    `json:"protocol"`
		} `json:"server"`
	}
	if err := json.Unmarshal(out, &st); err != nil {
		return Check{Name: "herdr_session", Status: "unverified", Details: "unparseable herdr status output"}
	}
	if !st.Server.Running {
		return Check{Name: "herdr_session", Status: "unverified", Details: "session " + label + " server not running (read-only check; no daemon started)"}
	}
	return Check{
		Name:    "herdr_session",
		Status:  "ok",
		Details: "session " + label + " server running (" + st.Server.Version + ")",
	}
}

func checkHyprland(runner cmdexec.Runner) Check {
	out, err := cmdexec.RunWithTimeout(runner, cmdexec.DefaultTimeout, "hyprctl", "monitors", "-j")
	if err != nil {
		return Check{Name: "hyprland_compositor", Status: "unverified", Details: "compositor socket unreachable from current environment; live window checks pending"}
	}
	var monitors []struct {
		Width  int     `json:"width"`
		Height int     `json:"height"`
		Scale  float64 `json:"scale"`
	}
	if err := json.Unmarshal(out, &monitors); err != nil {
		return Check{Name: "hyprland_compositor", Status: "unverified", Details: "hyprctl returned unparseable monitor data"}
	}
	return Check{Name: "hyprland_compositor", Status: "ok", Details: "compositor reachable; monitor geometry observed (redacted)"}
}

func checkPluginValidator() Check {
	if _, err := exec.LookPath("omarchy-plugin-validate"); err != nil {
		return Check{Name: "omarchy_plugin_validator", Status: "unavailable", Details: "omarchy-plugin-validate not on PATH"}
	}
	return Check{Name: "omarchy_plugin_validator", Status: "ok", Details: "omarchy-plugin-validate available"}
}
