package maker

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// asker is an agent that can say whether its own settings have a server with a
// name. The same name twice would mix both, and Codex may not even start then,
// so Border-line asks the same before it shares one.
type asker struct {
	name, command string
	args          func(server string) []string
}

var askers = []asker{
	{"Claude Code", "claude", func(s string) []string { return []string{"mcp", "get", s} }},
	{"Codex", "codex", func(s string) []string { return []string{"mcp", "get", s, "--json"} }},
}

// askTimeout is as long as Border-line waits. Both are asked at once. Claude
// Code can start its server of that name to say how it is.
var askTimeout = 30 * time.Second

var errSlow = errors.New("no answer in time")

// has reports whether an agent has a server of its own with this name. One that
// isn't installed has none.
func (a asker) has(server, dir string, wait time.Duration) (bool, error) {
	// The one that Border-line would start, which can lead to one of several
	// accounts. The panel's PATH can be shorter than a terminal's.
	at, err := exec.LookPath(a.command)
	if err != nil {
		if at, err = find(a.command); err != nil {
			return false, nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	cmd := exec.CommandContext(ctx, at, a.args(server)...)
	cmd.Dir = dir
	cmd.Env = passed([]string{"CLAUDE_CONFIG_DIR", "CODEX_HOME"}, os.LookupEnv)
	// What it starts ends with it, also if it hangs.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	if ctx.Err() != nil {
		return false, errSlow
	}
	return err == nil, nil
}

// answered is a name that no agent has, for as long as a preview lasts. So the
// yes to it doesn't take the same seconds again.
type answered struct {
	what string
	at   time.Time
}

// clashes asks the agents whether one of them has a server with this name in
// its own settings.
func (m *Maker) clashes(d Draft) []Finding {
	if !m.places.hasApp() || len(m.places.askers) == 0 {
		return nil
	}
	what := digest([]string{d.Name, d.Project})
	if now := m.store.now(); m.said.what == what && now.Sub(m.said.at) < reviewTTL {
		return nil
	}
	dir := d.Project
	if dir == "" {
		dir = m.store.dir
	}
	type reply struct {
		has bool
		err error
	}
	replies := make([]chan reply, len(m.places.askers))
	for i, a := range m.places.askers {
		replies[i] = make(chan reply, 1)
		go func() {
			has, err := a.has(d.Name, dir, askTimeout)
			replies[i] <- reply{has, err}
		}()
	}
	var f findings
	for i, a := range m.places.askers {
		switch r := <-replies[i]; {
		case r.err != nil:
			f.stop("name", "%s did not say in time whether it already has a server %s. Try again.", a.name, d.Name)
		case r.has:
			f.stop("name", "%s already has a server %s in its own settings, so choose another name.", a.name, d.Name)
		}
	}
	if len(f) == 0 {
		m.said = answered{what, m.store.now()}
	}
	return f
}

// projectRoot is the folder that stands for a project in Border-line: the git
// project around a folder, or the folder itself, without links on the way. An
// entry for another spelling of it would never match.
func projectRoot(dir string) string {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return dir
	}
	for d := real; ; d = filepath.Dir(d) {
		// A file in a worktree, a folder with a HEAD elsewhere.
		at := filepath.Join(d, ".git")
		fi, err := os.Stat(at)
		if err == nil && fi.IsDir() {
			_, err = os.Lstat(filepath.Join(at, "HEAD"))
		}
		if err == nil {
			return d
		}
		if d == filepath.Dir(d) {
			return real
		}
	}
}

// isHome reports whether a project would be the whole home folder or the whole
// computer. Border-line takes neither. Home counts too if it is in git itself.
func isHome(root string) bool {
	home, err := os.UserHomeDir()
	return root == "/" || err == nil && root == projectRoot(home)
}

// whoGets says which agents a shared server reaches. Border-line tells Claude
// Code and Codex when it starts them. Antigravity has only its own settings,
// which Border-line changes after a question of its own.
func (d Draft) whoGets() string {
	who := "Claude Code and Codex, each time Border-line starts them"
	if d.Project != "" {
		who += " in " + d.Project
	}
	switch {
	case d.Project != "":
		return who + ". Antigravity doesn't get it, because its settings know no projects."
	case len(d.passes()) > 0:
		return who + ". Antigravity doesn't get it, because its settings would have to hold the key."
	}
	return who + ". Antigravity gets it after a yes to: borderline mcp update"
}
