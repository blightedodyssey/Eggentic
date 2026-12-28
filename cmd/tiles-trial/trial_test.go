package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The test's own program takes the parts that the trial's does.
func TestMain(m *testing.M) {
	if os.Getenv("TILES_TRIAL_PART") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// A stand-in in a relay hears what comes through the socket, writes it down,
// and says how it is doing when it is told to. Both end when the relay is asked
// to.
func TestStandInInARelay(t *testing.T) {
	home, err := os.MkdirTemp("", "tt") // The path to a socket has to be short.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	tool, keys := filepath.Join(home, "agy"), filepath.Join(home, "keys.sock")
	if err := os.Symlink(self, tool); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "relay", keys, tool)
	cmd.Env = append(os.Environ(), "TILES_TRIAL_PART=1", "HOME="+home)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { _ = cmd.Wait(); close(ended) }()
	t.Cleanup(func() { _ = cmd.Process.Kill(); <-ended })

	send := func(path, text string) {
		t.Helper()
		var c net.Conn
		if err := until("somebody listens", func() (_ bool, err error) { c, err = net.Dial("unix", path); return err == nil, err }); err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if _, err := c.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	has := func(path, want string) {
		t.Helper()
		if err := until("it writes "+want, func() (bool, error) { b, err := os.ReadFile(path); return strings.Contains(string(b), want), err }); err != nil {
			t.Fatal(err)
		}
	}
	send(toolSocket(home, 1), "blocked question\n")
	has(keys+".log", "\x1b]7501;state=blocked:kind=question\x1b\\")
	send(keys, "\x1by\r")
	has(toolLog(home, 1), "\x1by\r")

	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(patience):
		t.Fatal("the relay does not end")
	}
	if _, err := os.Stat(keys); err == nil {
		t.Error("its socket is still there")
	}
}
