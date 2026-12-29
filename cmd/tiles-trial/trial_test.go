package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The test's own program takes the parts that the trial's does.
func TestMain(m *testing.M) {
	if os.Getenv("TILES_TRIAL_PART") != "" {
		grace, patience = 200*time.Millisecond, time.Second
		main()
		return
	}
	os.Exit(m.Run())
}

func short(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "tt") // The path to a socket has to be short.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// inRelay starts a program in a relay. ended closes when the relay has ended.
func inRelay(t *testing.T, home string, argv ...string) (relay *exec.Cmd, ended <-chan struct{}) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, append([]string{"relay", filepath.Join(home, "keys.sock")}, argv...)...)
	cmd.Env = append(os.Environ(), "TILES_TRIAL_PART=1", "HOME="+home)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	t.Cleanup(func() { _ = cmd.Process.Kill(); <-done })
	return cmd, done
}

func connect(t *testing.T, path string) net.Conn {
	t.Helper()
	var c net.Conn
	if err := until("somebody listens", func() (_ bool, err error) { c, err = net.Dial("unix", path); return err == nil, err }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func write(t *testing.T, c net.Conn, text string) {
	t.Helper()
	if _, err := c.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
}

// has waits until a file has this in it, and returns the file.
func has(t *testing.T, path, want string) string {
	t.Helper()
	var b []byte
	if err := until("it writes "+want, func() (_ bool, err error) { b, err = os.ReadFile(path); return strings.Contains(string(b), want), err }); err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wait(t *testing.T, ended <-chan struct{}) {
	t.Helper()
	select {
	case <-ended:
	case <-time.After(patience):
		t.Fatal("the relay does not end")
	}
}

// A stand-in in a relay hears what comes through the socket, writes it down,
// and says how it is doing when it is told to. Both end when the trial hangs up,
// as it does when it is killed.
func TestStandInInARelay(t *testing.T) {
	home := short(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	tool := filepath.Join(home, "agy")
	if err := os.Symlink(self, tool); err != nil {
		t.Fatal(err)
	}
	_, ended := inRelay(t, home, tool)
	line := connect(t, filepath.Join(home, "keys.sock"))
	orders := connect(t, toolSocket(home, 1))
	write(t, orders, "blocked question\n")
	has(t, filepath.Join(home, "keys.sock.log"), "\x1b]7501;state=blocked:kind=question\x1b\\")
	write(t, line, "\x1by\r")
	has(t, toolLog(home, 1), "\x1by\r")
	_ = line.Close()
	wait(t, ended)
}

func TestRelayEndsAProgramThatHangs(t *testing.T) {
	for how, stop := range map[string]func(*exec.Cmd, net.Conn){
		"the trial is gone":  func(_ *exec.Cmd, line net.Conn) { _ = line.Close() },
		"the window is gone": func(relay *exec.Cmd, _ net.Conn) { _ = relay.Process.Signal(syscall.SIGHUP) },
	} {
		t.Run(how, func(t *testing.T) {
			home := short(t)
			relay, ended := inRelay(t, home, "sh", "-c", `trap "" TERM HUP INT; echo "I am $$."; while :; do sleep 1; done`)
			line := connect(t, filepath.Join(home, "keys.sock"))
			said := has(t, filepath.Join(home, "keys.sock.log"), ".")
			pid, err := strconv.Atoi(strings.Trim(said, "I am.\r\n"))
			if err != nil {
				t.Fatal(err)
			}
			stop(relay, line)
			wait(t, ended)
			if err := syscall.Kill(pid, 0); err != syscall.ESRCH {
				t.Errorf("the program is still there: %v", err)
			}
		})
	}
}

// The trial may be gone before a window that it asked for opens.
func TestRelayWithoutATrial(t *testing.T) {
	home := short(t)
	_, ended := inRelay(t, home, "touch", filepath.Join(home, "started"))
	wait(t, ended)
	if _, err := os.Stat(filepath.Join(home, "started")); err == nil {
		t.Error("the program was started all the same")
	}
}

func TestFind(t *testing.T) {
	dir := short(t)
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	app := func(name, says string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\necho '"+says+"'\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if _, _, err := find(""); err == nil {
		t.Error("it found an app where there is none")
	}
	potluck := app("potluck", "potluck v1")
	if path, name, err := find(""); path != potluck || name != "potluck" || err != nil {
		t.Errorf("only potluck: %s, %s, %v", path, name, err)
	}
	built := app("my-build", "borderline v2 (dev)")
	if path, name, err := find(built); path != built || name != "borderline" || err != nil {
		t.Errorf("a file with another name: %s, %s, %v", path, name, err)
	}
	if _, _, err := find(app("other", "../x v1")); err == nil {
		t.Error("it took a program that is not the app")
	}
	app("borderline", "borderline v2")
	if _, name, err := find(""); name != "borderline" || err != nil {
		t.Errorf("both: %s, %v", name, err)
	}
}

func TestReady(t *testing.T) {
	dir := short(t)
	t.Setenv("PATH", dir) // Without the programs of this computer, which can have a terminal.
	program := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	says := func(active, clients string) {
		program("hyprctl", "[ $1 = clients ] && echo '"+clients+"' || echo '"+active+"'\n")
	}
	says(`{}`, `[]`)
	if err := ready(9); err == nil || !strings.Contains(err.Error(), "alacritty") {
		t.Error("without a terminal:", err)
	}
	program("alacritty", "")
	const alone, grouped = `{"address":"0x1","grouped":[],"workspace":{"id":1}}`, `{"address":"0x2","grouped":["0x2","0x3"],"workspace":{"id":2}}`
	for _, x := range []struct{ active, clients, want string }{
		{`{}`, `[]`, ""},
		{alone, `[` + alone + `,` + grouped + `]`, ""},
		{`{}`, `[` + grouped + `]`, ""},
		{grouped, `[` + alone + `,` + grouped + `]`, "in a group"},
		{alone, `[` + alone + `,{"address":"0x4","workspace":{"id":9}}]`, "on workspace 9"},
		{alone, `no`, "hyprctl clients"},
	} {
		says(x.active, x.clients)
		if err := ready(9); (err == nil) != (x.want == "") || err != nil && !strings.Contains(err.Error(), x.want) {
			t.Errorf("%s of %s: %v", x.active, x.clients, err)
		}
	}
}
