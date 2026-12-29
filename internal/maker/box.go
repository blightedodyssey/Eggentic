package maker

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// bwrapPath is a variable for the tests.
var bwrapPath = "/usr/bin/bwrap"

// lookLimit is the most that a look takes, with all of its calls.
var lookLimit = 40 * time.Second

var errNoBox = errors.New("the closed box needs bubblewrap, which is not installed, so nothing was started")

// boxed is the command that runs a program where it can do no harm: no
// network, none of the person's files, no variables, nothing that stays. It
// sees the system's programs and the files that are named, both only to read.
func boxed(program string, args, reads []string) (*exec.Cmd, error) {
	if _, err := os.Stat(bwrapPath); err != nil {
		return nil, errNoBox
	}
	a := []string{
		"--unshare-all", "--die-with-parent", "--new-session", "--cap-drop", "ALL", "--clearenv",
		"--setenv", "PATH", "/usr/local/bin:/usr/bin:/bin", "--setenv", "HOME", "/box", "--setenv", "LANG", "C.UTF-8",
		"--ro-bind", "/usr", "/usr",
	}
	for _, dir := range []string{"/bin", "/sbin", "/lib", "/lib64", "/etc/ld.so.cache", "/etc/alternatives"} {
		a = append(a, "--ro-bind-try", dir, dir)
	}
	a = append(a, "--proc", "/proc", "--dev", "/dev", "--size", "67108864", "--tmpfs", "/tmp", "--size", "67108864", "--tmpfs", "/box")
	for _, at := range append([]string{program}, reads...) {
		if !within(at, []string{"/usr"}) {
			a = append(a, "--ro-bind", at, at)
		}
	}
	a = append(a, "--chdir", "/box", "--", program)
	cmd := exec.Command(bwrapPath, append(a, args...)...)
	cmd.Env = []string{} // Not even bubblewrap itself needs any.
	return cmd, nil
}

// look starts a server once in the box, asks what it offers, and calls the
// tools that only read with made-up data. A remote one is only asked for its
// list, because a call would send something to somebody else's computer.
func (m *MCP) look(now time.Time) (*Offer, error) {
	o := &Offer{From: m.from(), Looked: now.UTC()}
	if m.URL != "" {
		r := newRemote(m.URL, remoteTransport)
		r.until = time.Now().Add(lookLimit)
		c, err := greet(r, lookTimeout)
		if err != nil {
			return nil, err
		}
		defer c.Close()
		if o.Tools, err = c.Tools(); err != nil {
			return nil, err
		}
		for _, t := range o.Tools {
			o.Tried = append(o.Tried, TriedTool{t.Name, notCalled})
		}
		return o, nil
	}
	real, err := resolve(m.Program)
	if err != nil {
		return nil, err
	}
	var f findings
	files := checkArgs(&f, real, m.Args)
	if stopped(f) {
		return nil, errors.New(f[0].Text)
	}
	if o.Pins, err = pin(append([]string{real}, files...)...); err != nil {
		return nil, err
	}
	cmd, err := boxed(real, m.Args, foldersOf(real, files, m.Args))
	if err != nil {
		return nil, err
	}
	p, err := startPipe(cmd)
	if err != nil {
		return nil, err
	}
	limit := time.AfterFunc(lookLimit, p.kill)
	defer limit.Stop()
	c, err := greet(p, lookTimeout)
	if err != nil {
		return nil, fmt.Errorf("in the closed box, without network and files, %w", err)
	}
	defer c.Close()
	if o.Tools, err = c.Tools(); err != nil {
		return nil, err
	}
	for _, t := range o.Tools {
		if !t.OnlyReads() {
			continue
		}
		got := "an answer"
		if _, err := c.Call(t.Name, madeUp(t.InputSchema)); err != nil {
			got = oneLine(err.Error(), 200)
		}
		o.Tried = append(o.Tried, TriedTool{t.Name, got})
	}
	if changed(o.Pins) != "" {
		return nil, errors.New("the program was changed while it was looked at. Look again")
	}
	return o, nil
}

// foldersOf are the folders that a program and its files load the rest of
// themselves from. A folder that holds more than the program is left out, and
// then only the file itself can be read.
// A folder among the arguments is one that a server works with.
func foldersOf(program string, files, args []string) []string {
	var out []string
	home, _ := os.UserHomeDir()
	for _, f := range append([]string{program}, files...) {
		dir := filepath.Dir(f)
		inHome, err := filepath.Rel(dir, home)
		if dir == "/" || err == nil && filepath.IsLocal(inHome) || dir == filepath.Join(home, ".local", "bin") {
			dir = f
		}
		if !slices.Contains(out, dir) {
			out = append(out, dir)
		}
	}
	for _, a := range args {
		if _, value, ok := strings.Cut(a, "="); ok && strings.HasPrefix(a, "-") {
			a = value
		}
		inHome, err := filepath.Rel(a, home)
		if fi, e := os.Stat(a); e == nil && fi.IsDir() && filepath.IsAbs(a) && a != "/" && (err != nil || !filepath.IsLocal(inHome)) && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}
