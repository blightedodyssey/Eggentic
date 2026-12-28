package doctor

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

type fakeDoctorRunner struct {
	deadlines int
	calls     int
}

func (f *fakeDoctorRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	f.calls++
	if _, ok := ctx.Deadline(); ok {
		f.deadlines++
	}
	switch name {
	case "herdr":
		if len(args) == 1 && args[0] == "--version" {
			return []byte("herdr 0.9.5\n"), nil
		}
		if len(args) >= 3 && args[0] == "api" && args[1] == "schema" {
			return []byte(`{"events.subscribe":1,"pane.agent_status_changed":1,"agent.focus":1,"agent.list":1,"pane.list":1,"client":1}`), nil
		}
		if len(args) >= 2 && args[len(args)-2] == "status" && args[len(args)-1] == "--json" {
			return []byte(`{"server":{"status":"running","running":true,"version":"0.9.5","protocol":22}}`), nil
		}
	case "hyprctl":
		if len(args) == 2 && args[0] == "monitors" && args[1] == "-j" {
			return []byte(`[{"width":3840,"height":2160,"scale":2.0}]`), nil
		}
	}
	return nil, fmt.Errorf("unexpected command: %s %s", name, strings.Join(args, " "))
}

func TestRunWithRunnerUsesBoundedTimeouts(t *testing.T) {
	runner := &fakeDoctorRunner{}
	rep := RunWithRunner("pilot-test", runner)
	if runner.calls == 0 || runner.deadlines != runner.calls {
		t.Fatalf("expected every doctor command to carry a context deadline, got %d/%d", runner.deadlines, runner.calls)
	}
	statuses := make(map[string]string, len(rep.Checks))
	for _, c := range rep.Checks {
		statuses[c.Name] = c.Status
	}
	for _, name := range []string{"herdr_schema", "herdr_session", "hyprland_compositor"} {
		if statuses[name] != "ok" {
			t.Errorf("expected check %s=ok, got %q", name, statuses[name])
		}
	}
}
