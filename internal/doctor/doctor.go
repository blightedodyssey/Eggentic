package doctor

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Check records one read-only capability observation without leaking private paths.
type Check struct {
	Name    string `json:"name"`
	Status  string `json:"status"` // ok, unavailable, unverified
	Details string `json:"details"`
}

// Report is the read-only output of `aether doctor`.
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
	rep := Report{
		CoordinatorVersion: "0.1.0-pilot",
		GoRuntime:          runtime.Version(),
		PilotScope:         "A+B isolated + opt-in live focus/C1 playback (C2 capture off)",
	}
	rep.Checks = append(rep.Checks,
		checkOmarchy(),
		checkHerdr(),
		checkHerdrSession(session),
		checkHyprland(),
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

func checkHerdr() Check {
	verOut, err := exec.Command("herdr", "--version").CombinedOutput()
	if err != nil {
		return Check{Name: "herdr_schema", Status: "unavailable", Details: "herdr binary not found"}
	}
	ver := strings.TrimSpace(string(verOut))
	schemaOut, err := exec.Command("herdr", "api", "schema", "--json").Output()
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

func checkHerdrSession(session string) Check {
	args := []string{}
	label := "default"
	if s := strings.TrimSpace(session); s != "" {
		args = append(args, "--session", s)
		label = s
	}
	args = append(args, "status", "--json")
	out, err := exec.Command("herdr", args...).Output()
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

func checkHyprland() Check {
	out, err := exec.Command("hyprctl", "monitors", "-j").Output()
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
