package maker

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
)

// browsers can show a view. The first one that is installed is used.
var browsers = []string{
	"/usr/bin/google-chrome-stable", "/usr/bin/chromium", "/usr/bin/brave", "/usr/bin/brave-origin", "/usr/bin/microsoft-edge-stable",
}

var errNoBrowser = errors.New("opening a view needs Chrome, Chromium, Brave or Edge, and bubblewrap")

// viewArgs are the options for the browser. It gets a profile that is thrown
// away, so no page of the person's is signed in there.
func viewArgs(page string) []string {
	return []string{
		"--user-data-dir=/box/profile", "--no-first-run", "--no-default-browser-check", "--disable-extensions", "--disable-sync",
		"--disable-background-networking", "--disable-gpu", "--password-store=basic", "--ozone-platform-hint=auto", "--app=file://" + page,
	}
}

// viewBox is the command that shows a page in a browser without a network, and
// without any of the person's files. It sees the page, the screen and what is
// named in more.
func viewBox(browser string, args []string, page string, more ...string) (*exec.Cmd, error) {
	if _, err := os.Stat(bwrapPath); err != nil {
		return nil, errNoBrowser
	}
	a := []string{
		"--unshare-all", "--new-session", "--clearenv",
		"--setenv", "PATH", "/usr/bin", "--setenv", "HOME", "/box", "--setenv", "LANG", "C.UTF-8", "--setenv", "XDG_RUNTIME_DIR", "/run/view",
		"--ro-bind", "/usr", "/usr",
	}
	for _, at := range append([]string{"/bin", "/sbin", "/lib", "/lib64", "/opt", "/etc/ld.so.cache", "/etc/fonts", "/etc/alternatives"}, more...) {
		a = append(a, "--ro-bind-try", at, at)
	}
	a = append(a, "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--tmpfs", "/dev/shm", "--tmpfs", "/box", "--dir", "/run/view", "--ro-bind", page, "/run/view/page.html")
	if d := os.Getenv("WAYLAND_DISPLAY"); d != "" {
		if !filepath.IsAbs(d) {
			d = filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), d)
		}
		a = append(a, "--ro-bind-try", d, "/run/view/wayland-0", "--setenv", "WAYLAND_DISPLAY", "wayland-0")
	}
	cmd := exec.Command(bwrapPath, append(append(a, "--", browser), args...)...)
	cmd.Env = []string{}
	return cmd, nil
}

// OpenView renders a published view as things are now and shows it. The browser
// stays open when the panel closes.
func (m *Maker) OpenView(name string) error {
	v, err := m.store.current(KindView, name)
	if err != nil {
		return err
	}
	view, rows, stale := v.Draft.View, v.Draft.View.Rows, ""
	if view.Source == "queue" {
		rows, stale = queueRows(agents())
	}
	page, err := view.render(rows, stale)
	if err != nil {
		return err
	}
	dir := filepath.Join(m.store.dir, "views")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	at := filepath.Join(dir, name+".html")
	if err := writeFile(at, page, 0o600); err != nil {
		return err
	}
	for _, b := range browsers {
		if _, err := os.Stat(b); err != nil {
			continue
		}
		cmd, err := viewBox(b, viewArgs("/run/view/page.html"), at)
		if err != nil {
			return err
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	return errNoBrowser
}

// agents asks the service what the agents do.
func agents() (ipc.QueueSnapshotFrame, error) {
	sock, err := ipc.DefaultSocketPath()
	if err != nil {
		return ipc.QueueSnapshotFrame{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return ipc.QuerySnapshot(ctx, sock)
}
